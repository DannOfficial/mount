package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"mountstore/internal/domain"
	"mountstore/internal/repository"
)

type Hub struct {
	mu      sync.RWMutex
	clients map[string]map[chan []byte]struct{}
}

func NewHub() *Hub {
	return &Hub{clients: make(map[string]map[chan []byte]struct{})}
}

func (h *Hub) Subscribe(userID string) (chan []byte, func()) {
	channel := make(chan []byte, 16)
	h.mu.Lock()
	if h.clients[userID] == nil {
		h.clients[userID] = make(map[chan []byte]struct{})
	}
	h.clients[userID][channel] = struct{}{}
	h.mu.Unlock()
	return channel, func() {
		h.mu.Lock()
		delete(h.clients[userID], channel)
		if len(h.clients[userID]) == 0 {
			delete(h.clients, userID)
		}
		h.mu.Unlock()
	}
}

func (h *Hub) Publish(userID string, event interface{}) {
	payload, err := json.Marshal(event)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for channel := range h.clients[userID] {
		select {
		case channel <- payload:
		default:
		}
	}
}

type BroadcastEmailQueue interface {
	QueueBroadcastTemplate(deliveryID, to string, data map[string]string, availableAt time.Time) error
}

type NotificationService struct {
	repo       *repository.Repository
	hub        *Hub
	emailQueue BroadcastEmailQueue
	appURL     string
	appSecret  string
}

func NewNotificationService(repo *repository.Repository, hub *Hub, queues ...BroadcastEmailQueue) *NotificationService {
	service := &NotificationService{repo: repo, hub: hub}
	if len(queues) > 0 {
		service.emailQueue = queues[0]
	}
	return service
}

func (s *NotificationService) Configure(appURL, appSecret string) {
	s.appURL = strings.TrimRight(appURL, "/")
	s.appSecret = appSecret
}

func (s *NotificationService) Notify(userID, kind, title, message string) error {
	notification := &domain.Notification{
		ID: uuid.NewString(), UserID: userID, Type: kind,
		Title: title, Message: message, CreatedAt: time.Now().UTC(),
	}
	if err := s.repo.CreateNotification(notification); err != nil {
		return err
	}
	s.hub.Publish(userID, map[string]interface{}{"type": "notification", "data": notification})
	return nil
}

func (s *NotificationService) Broadcast(broadcast *domain.Broadcast) error {
	claimed, err := s.repo.MarkBroadcastSending(broadcast.ID)
	if err != nil || !claimed {
		return err
	}
	channels := []string{broadcast.Type}
	if broadcast.Type == "both" {
		channels = []string{"in_app", "email"}
	}
	if broadcast.Type != "in_app" && s.emailQueue == nil {
		return fmt.Errorf("SMTP belum dikonfigurasi")
	}
	for _, channel := range channels {
		const pageSize = 200
		emailIndex := 0
		for offset := 0; ; {
			users, total, err := s.repo.BroadcastRecipients(broadcast, channel == "email", pageSize, offset)
			if err != nil {
				return err
			}
			for i := range users {
				now := time.Now().UTC()
				delivery := &domain.BroadcastDelivery{ID: uuid.NewString(), BroadcastID: broadcast.ID, UserID: users[i].ID, Channel: channel, Status: "pending", CreatedAt: now}
				created, err := s.repo.CreateBroadcastDeliveryOnce(delivery)
				if err != nil {
					return err
				}
				if !created {
					delivery, err = s.repo.FindBroadcastDelivery(broadcast.ID, users[i].ID, channel)
					if err != nil {
						return err
					}
					if delivery.Status == "delivered" {
						continue
					}
					if channel == "email" {
						if err := s.repo.RetryBroadcastDeliveryJob(delivery.ID); err != nil {
							return err
						}
					}
				}
				if channel == "in_app" {
					notification := &domain.Notification{
						ID: uuid.NewString(), UserID: users[i].ID, BroadcastID: &broadcast.ID, Type: broadcast.Category,
						Title: broadcast.Title, Message: broadcast.Message, CreatedAt: now,
					}
					notificationCreated, err := s.repo.CreateNotificationOnce(notification)
					if err != nil {
						_ = s.repo.MarkBroadcastDelivery(delivery.ID, "failed", err)
						return err
					}
					if err := s.repo.MarkBroadcastDelivery(delivery.ID, "delivered", nil); err != nil {
						return err
					}
					if notificationCreated {
						s.hub.Publish(users[i].ID, map[string]interface{}{"type": "notification", "data": notification})
					}
					continue
				}
				availableAt := now.Add(time.Duration(emailIndex/60) * time.Minute)
				emailIndex++
				unsubscribeURL := ""
				if broadcast.Category == "promotional" && s.appURL != "" && s.appSecret != "" {
					unsubscribeURL = s.appURL + "/unsubscribe?token=" + s.UnsubscribeToken(users[i].ID)
				}
				if err := s.emailQueue.QueueBroadcastTemplate(delivery.ID, users[i].Email, map[string]string{
					"title": broadcast.Title, "message": broadcast.Message, "unsubscribe_url": unsubscribeURL,
				}, availableAt); err != nil {
					_ = s.repo.MarkBroadcastDelivery(delivery.ID, "failed", err)
					return err
				}
			}
			offset += len(users)
			if len(users) == 0 || int64(offset) >= total {
				break
			}
		}
	}
	return nil
}

func (s *NotificationService) UnsubscribeToken(userID string) string {
	expires := time.Now().UTC().Add(30 * 24 * time.Hour).Unix()
	payload := userID + "." + strconv.FormatInt(expires, 10)
	mac := hmac.New(sha256.New, []byte(s.appSecret))
	_, _ = mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *NotificationService) UnsubscribeUserID(token string, now time.Time) (string, error) {
	if s.appSecret == "" || len(token) > 512 {
		return "", fmt.Errorf("tautan unsubscribe tidak valid")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", fmt.Errorf("tautan unsubscribe tidak valid")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", fmt.Errorf("tautan unsubscribe tidak valid")
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", fmt.Errorf("tautan unsubscribe tidak valid")
	}
	mac := hmac.New(sha256.New, []byte(s.appSecret))
	_, _ = mac.Write(raw)
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return "", fmt.Errorf("tautan unsubscribe tidak valid")
	}
	payload := strings.SplitN(string(raw), ".", 2)
	if len(payload) != 2 || payload[0] == "" {
		return "", fmt.Errorf("tautan unsubscribe tidak valid")
	}
	expires, err := strconv.ParseInt(payload[1], 10, 64)
	if err != nil || now.Unix() > expires {
		return "", fmt.Errorf("tautan unsubscribe sudah kedaluwarsa")
	}
	return payload[0], nil
}
