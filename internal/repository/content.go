package repository

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"mountstore/internal/domain"
)

func (r *Repository) AllSettings() ([]domain.Setting, error) {
	var settings []domain.Setting
	err := r.DB.Order("category ASC, key ASC").Find(&settings).Error
	return settings, err
}

func (r *Repository) SaveSetting(setting *domain.Setting) error {
	setting.UpdatedAt = time.Now().UTC()
	return r.DB.Save(setting).Error
}

func (r *Repository) ListNotifications(userID string, limit int) ([]domain.Notification, error) {
	var notifications []domain.Notification
	query := r.DB.Model(&domain.Notification{})
	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	err := query.Order("created_at DESC").Limit(limit).Find(&notifications).Error
	return notifications, err
}

func (r *Repository) UnreadNotificationCount(userID string) (int64, error) {
	var count int64
	err := r.DB.Model(&domain.Notification{}).Where("user_id = ? AND read_at IS NULL", userID).Count(&count).Error
	return count, err
}

func (r *Repository) CreateNotification(notification *domain.Notification) error {
	return r.DB.Create(notification).Error
}

func (r *Repository) CreateNotificationOnce(notification *domain.Notification) (bool, error) {
	result := r.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "broadcast_id"}, {Name: "user_id"}},
		DoNothing: true,
	}).Create(notification)
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) MarkNotificationRead(id, userID string) error {
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var notification domain.Notification
		query := tx.Where("id = ? AND read_at IS NULL", id)
		if userID != "" {
			query = query.Where("user_id = ?", userID)
		}
		if err := query.First(&notification).Error; err != nil {
			if err == gorm.ErrRecordNotFound {
				return nil
			}
			return err
		}
		if err := tx.Model(&domain.Notification{}).Where("id = ?", id).Update("read_at", now).Error; err != nil {
			return err
		}
		if notification.BroadcastID != nil {
			return tx.Model(&domain.BroadcastDelivery{}).
				Where("broadcast_id = ? AND user_id = ? AND channel = ? AND read_at IS NULL", *notification.BroadcastID, notification.UserID, "in_app").
				Update("read_at", now).Error
		}
		return nil
	})
}

func (r *Repository) MarkAllNotificationsRead(userID string) error {
	now := time.Now().UTC()
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var notifications []domain.Notification
		if err := tx.Where("user_id = ? AND read_at IS NULL AND broadcast_id IS NOT NULL", userID).Find(&notifications).Error; err != nil {
			return err
		}
		if err := tx.Model(&domain.Notification{}).Where("user_id = ? AND read_at IS NULL", userID).Update("read_at", now).Error; err != nil {
			return err
		}
		for i := range notifications {
			if err := tx.Model(&domain.BroadcastDelivery{}).
				Where("broadcast_id = ? AND user_id = ? AND channel = ? AND read_at IS NULL", *notifications[i].BroadcastID, userID, "in_app").
				Update("read_at", now).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) SaveBroadcast(broadcast *domain.Broadcast) error {
	return r.DB.Save(broadcast).Error
}

func (r *Repository) SaveBroadcastAndJob(broadcast *domain.Broadcast, job *domain.BackgroundJob) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(broadcast).Error; err != nil {
			return err
		}
		return enqueueJob(tx, job)
	})
}

func (r *Repository) MarkBroadcastSending(id string) (bool, error) {
	now := time.Now().UTC()
	result := r.DB.Model(&domain.Broadcast{}).
		Where("id = ? AND deleted_at IS NULL AND status IN ?", id, []string{"queued", "scheduled", "sending", "failed"}).
		Updates(map[string]interface{}{"status": "sending", "last_error": "", "updated_at": now})
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) CompleteBroadcast(id string, broadcastErr error) error {
	now := time.Now().UTC()
	updates := map[string]interface{}{"updated_at": now, "last_error": ""}
	if broadcastErr != nil {
		updates["status"] = "failed"
		updates["last_error"] = broadcastErr.Error()
	} else {
		updates["status"] = "sent"
		updates["sent_at"] = now
	}
	return r.DB.Model(&domain.Broadcast{}).Where("id = ? AND status = ?", id, "sending").Updates(updates).Error
}

func (r *Repository) CancelBroadcast(id string) (bool, error) {
	now := time.Now().UTC()
	result := r.DB.Model(&domain.Broadcast{}).
		Where("id = ? AND deleted_at IS NULL AND status IN ?", id, []string{"queued", "scheduled"}).
		Updates(map[string]interface{}{"status": "cancelled", "updated_at": now})
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) DeleteBroadcast(id string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.Broadcast{}).Where("id = ? AND deleted_at IS NULL AND status IN ?", id,
		[]string{"draft", "scheduled", "queued", "sent", "cancelled", "failed"}).Update("deleted_at", now).Error
}

func (r *Repository) ListBroadcasts(limit int) ([]domain.Broadcast, error) {
	var broadcasts []domain.Broadcast
	err := r.DB.Where("deleted_at IS NULL").Order("created_at DESC").Limit(limit).Find(&broadcasts).Error
	return broadcasts, err
}

func (r *Repository) FindBroadcast(id string) (*domain.Broadcast, error) {
	var broadcast domain.Broadcast
	err := r.DB.Where("id = ? AND deleted_at IS NULL", id).First(&broadcast).Error
	return &broadcast, err
}

func broadcastRecipientsQuery(db *gorm.DB, broadcast *domain.Broadcast, emailOnly bool) *gorm.DB {
	query := db.Model(&domain.User{})
	switch broadcast.Audience {
	case "active":
		query = query.Where("users.status = ?", domain.UserActive)
	case "new":
		query = query.Where("users.status = ? AND users.created_at >= ?", domain.UserActive, time.Now().UTC().AddDate(0, 0, -30))
	case "role":
		query = query.Where("users.status = ? AND users.role = ?", domain.UserActive, broadcast.Role)
	case "registered":
		query = query.Where("users.status = ?", domain.UserActive)
		if broadcast.RegisteredAfter != nil {
			query = query.Where("users.created_at >= ?", *broadcast.RegisteredAfter)
		}
		if broadcast.RegisteredBefore != nil {
			query = query.Where("users.created_at <= ?", *broadcast.RegisteredBefore)
		}
	case "buyers":
		query = query.Where("users.status = ? AND EXISTS (SELECT 1 FROM orders WHERE orders.user_id = users.id AND orders.payment_status = ?)", domain.UserActive, domain.PaymentPaid)
	case "specific":
		var ids []string
		if json.Unmarshal([]byte(broadcast.UserIDs), &ids) == nil && len(ids) > 0 {
			query = query.Where("users.id IN ?", ids)
		} else {
			query = query.Where("1 = 0")
		}
	}
	if emailOnly && broadcast.Category == "promotional" {
		query = query.Where("NOT EXISTS (SELECT 1 FROM notification_preferences WHERE notification_preferences.user_id = users.id AND notification_preferences.promotional_email_disabled = 1)")
	}
	return query
}

func (r *Repository) BroadcastRecipients(broadcast *domain.Broadcast, emailOnly bool, limit, offset int) ([]domain.User, int64, error) {
	query := broadcastRecipientsQuery(r.DB, broadcast, emailOnly)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var users []domain.User
	err := query.Order("created_at DESC, id ASC").Limit(limit).Offset(offset).Find(&users).Error
	return users, total, err
}

func (r *Repository) NotificationPreference(userID string) (*domain.NotificationPreference, error) {
	var preference domain.NotificationPreference
	err := r.DB.FirstOrCreate(&preference, domain.NotificationPreference{UserID: userID}).Error
	return &preference, err
}

func (r *Repository) SaveNotificationPreference(preference *domain.NotificationPreference) error {
	preference.UpdatedAt = time.Now().UTC()
	return r.DB.Save(preference).Error
}

func (r *Repository) CreateBroadcastDeliveryOnce(delivery *domain.BroadcastDelivery) (bool, error) {
	result := r.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(delivery)
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) FindBroadcastDelivery(broadcastID, userID, channel string) (*domain.BroadcastDelivery, error) {
	var delivery domain.BroadcastDelivery
	err := r.DB.Where("broadcast_id = ? AND user_id = ? AND channel = ?", broadcastID, userID, channel).First(&delivery).Error
	return &delivery, err
}

func (r *Repository) RetryBroadcastDeliveryJob(deliveryID string) error {
	now := time.Now().UTC()
	return r.DB.Model(&domain.BackgroundJob{}).Where("dedupe_key = ? AND status = ?", "broadcast-delivery:"+deliveryID, "failed").
		Updates(map[string]interface{}{"status": "pending", "available_at": now, "finished_at": nil, "last_error": ""}).Error
}

func (r *Repository) MarkBroadcastDelivery(id, status string, deliveryErr error) error {
	now := time.Now().UTC()
	updates := map[string]interface{}{"status": status, "error": ""}
	if deliveryErr != nil {
		updates["error"] = deliveryErr.Error()
	}
	if status == "delivered" {
		updates["sent_at"] = now
	}
	return r.DB.Model(&domain.BroadcastDelivery{}).Where("id = ?", id).Updates(updates).Error
}

type BroadcastDeliveryStats struct {
	Pending   int64 `json:"pending"`
	Delivered int64 `json:"delivered"`
	Failed    int64 `json:"failed"`
	Read      int64 `json:"read"`
}

func (r *Repository) BroadcastDeliveryStats(broadcastID string) (BroadcastDeliveryStats, error) {
	var stats BroadcastDeliveryStats
	err := r.DB.Model(&domain.BroadcastDelivery{}).Where("broadcast_id = ?", broadcastID).
		Select(`COALESCE(SUM(CASE WHEN status = 'pending' THEN 1 ELSE 0 END), 0) AS pending,
			COALESCE(SUM(CASE WHEN status = 'delivered' THEN 1 ELSE 0 END), 0) AS delivered,
			COALESCE(SUM(CASE WHEN status = 'failed' THEN 1 ELSE 0 END), 0) AS failed,
			COALESCE(SUM(CASE WHEN read_at IS NOT NULL THEN 1 ELSE 0 END), 0) AS read`).Scan(&stats).Error
	return stats, err
}

func (r *Repository) ListBroadcastDeliveries(broadcastID string, limit int) ([]domain.BroadcastDelivery, error) {
	var deliveries []domain.BroadcastDelivery
	err := r.DB.Where("broadcast_id = ?", broadcastID).Order("created_at DESC").Limit(limit).Find(&deliveries).Error
	return deliveries, err
}

func NormalizeUserIDs(value string) (string, error) {
	var ids []string
	value = strings.TrimSpace(value)
	if value == "" {
		return "[]", nil
	}
	if strings.HasPrefix(value, "[") {
		if err := json.Unmarshal([]byte(value), &ids); err != nil {
			return "", fmt.Errorf("daftar ID pengguna tidak valid")
		}
	} else {
		for _, entry := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t' }) {
			if id := strings.TrimSpace(entry); id != "" {
				ids = append(ids, id)
			}
		}
	}
	seen := make(map[string]bool, len(ids))
	normalized := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 128 || strings.ContainsAny(id, "\r\n\t") {
			return "", fmt.Errorf("ID pengguna tidak valid")
		}
		if !seen[id] {
			seen[id] = true
			normalized = append(normalized, id)
		}
	}
	if len(normalized) > 1000 {
		return "", fmt.Errorf("maksimum 1000 penerima spesifik")
	}
	encoded, err := json.Marshal(normalized)
	return string(encoded), err
}

func (r *Repository) ListMarquees() ([]domain.Marquee, error) {
	var marquees []domain.Marquee
	err := r.DB.Order("sort_order ASC, created_at ASC").Find(&marquees).Error
	return marquees, err
}

func (r *Repository) ListActiveMarquees() ([]domain.Marquee, error) {
	now := time.Now().UTC()
	var marquees []domain.Marquee
	err := r.DB.Where("active = ? AND (starts_at IS NULL OR starts_at <= ?) AND (ends_at IS NULL OR ends_at > ?)", true, now, now).
		Order("sort_order ASC, created_at ASC").Find(&marquees).Error
	return marquees, err
}

func (r *Repository) SaveMarquee(marquee *domain.Marquee) error {
	return r.DB.Save(marquee).Error
}

func (r *Repository) FindMarquee(id string) (*domain.Marquee, error) {
	var marquee domain.Marquee
	err := r.DB.Where("id = ?", id).First(&marquee).Error
	return &marquee, err
}

func (r *Repository) DeleteMarquee(id string) error {
	return r.DB.Delete(&domain.Marquee{}, "id = ?", id).Error
}

func (r *Repository) ActiveAnnouncements() ([]domain.Announcement, error) {
	var announcements []domain.Announcement
	err := r.DB.Where("active = ?", true).Order("created_at DESC").Find(&announcements).Error
	return announcements, err
}

func (r *Repository) ListBanners() ([]domain.Banner, error) {
	var banners []domain.Banner
	err := r.DB.Order("placement ASC, created_at DESC").Find(&banners).Error
	return banners, err
}

func (r *Repository) ActiveBanners(position string) ([]domain.Banner, error) {
	now := time.Now().UTC()
	var banners []domain.Banner
	query := r.DB.Where("active = ? AND (position = ? OR position = 'all')", true, position).
		Where("starts_at IS NULL OR starts_at <= ?", now).
		Where("ends_at IS NULL OR ends_at >= ?", now).
		Order("placement ASC, created_at DESC")
	err := query.Find(&banners).Error
	return banners, err
}

func (r *Repository) FindBanner(id string) (*domain.Banner, error) {
	var banner domain.Banner
	err := r.DB.Where("id = ?", id).First(&banner).Error
	return &banner, err
}

func (r *Repository) SaveBanner(banner *domain.Banner) error {
	return r.DB.Save(banner).Error
}

func (r *Repository) DeleteBanner(id string) error {
	return r.DB.Delete(&domain.Banner{}, "id = ?", id).Error
}
