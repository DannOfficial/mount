package handler

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"mountstore/internal/middleware"
	"mountstore/internal/service"
)

// streamSSE runs a Server-Sent Events loop for the given topics: it pushes a
// heartbeat every 25s and forwards every published payload as an "update"
// event. The database gate is released before the long-lived loop so the
// connection never holds one of the scarce SQLite slots.
func (h *Handler) streamSSE(c *gin.Context, topics ...string) {
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "SSE tidak didukung"})
		return
	}
	type subscription struct {
		channel     chan []byte
		unsubscribe func()
	}
	subs := make([]subscription, 0, len(topics))
	for _, topic := range topics {
		channel, unsubscribe := h.hub.Subscribe(topic)
		subs = append(subs, subscription{channel: channel, unsubscribe: unsubscribe})
	}
	for _, sub := range subs {
		defer sub.unsubscribe()
	}
	_, _ = fmt.Fprint(c.Writer, "event: connected\ndata: {\"status\":\"connected\"}\n\n")
	flusher.Flush()
	middleware.ReleaseDatabaseGate(c)
	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case payload := <-subs[0].channel:
			_, _ = fmt.Fprintf(c.Writer, "event: update\ndata: %s\n\n", payload)
			flusher.Flush()
		case <-heartbeat.C:
			_, _ = fmt.Fprint(c.Writer, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

// orderEvents streams live status changes for one order page. Guest-safe by
// design: the order id inside the URL is the same unguessable secret that
// guards /orders/:id itself, and the stream carries no customer PII beyond
// what that page already shows.
func (h *Handler) orderEvents(c *gin.Context) {
	order, ok := h.findAccessibleOrder(c)
	if !ok {
		return
	}
	h.streamSSE(c, service.OrderTopic(order.ID))
}

// adminEvents streams every order/payment event plus the admin's own
// notifications, so dashboard tables and counters update live.
func (h *Handler) adminEvents(c *gin.Context) {
	admin := middleware.CurrentUser(c)
	topics := []string{service.AdminTopic}
	if admin != nil && admin.ID != "" {
		topics = append(topics, admin.ID)
	}
	h.streamSSE(c, topics...)
}
