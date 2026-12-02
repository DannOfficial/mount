package service

import (
	"testing"
	"time"
)

// TestHubFanIn memastikan Subscribe ke beberapa topic + Publish pada topic
// manapun terlihat oleh konsumen (sebelumnya handler SSE hanya membaca
// topic pertama — bug fan-in).
func TestHubFanIn(t *testing.T) {
	hub := NewHub()
	chAdmin, unsubAdmin := hub.Subscribe(AdminTopic)
	chUser, unsubUser := hub.Subscribe("user-42")
	defer unsubAdmin()
	defer unsubUser()

	hub.Publish(AdminTopic, map[string]string{"type": "order", "n": "1"})
	hub.Publish("user-42", map[string]string{"type": "notification", "n": "2"})

	got := map[string]bool{}
	deadline := time.After(2 * time.Second)
	for len(got) < 2 {
		select {
		case payload := <-chAdmin:
			if !contains(payload, `"order"`) {
				t.Fatalf("payload admin tak terduga: %s", payload)
			}
			got["admin"] = true
		case payload := <-chUser:
			if !contains(payload, `"notification"`) {
				t.Fatalf("payload user tak terduga: %s", payload)
			}
			got["user"] = true
		case <-deadline:
			t.Fatalf("fan-in gagal, hanya menerima: %v", got)
		}
	}
}

func contains(haystack []byte, needle string) bool {
	return len(haystack) >= len(needle) && string(haystack) != "" && indexOf(string(haystack), needle) >= 0
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

func TestHubUnsubscribeStopsDelivery(t *testing.T) {
	hub := NewHub()
	ch, unsub := hub.Subscribe(AdminTopic)
	unsub()
	hub.Publish(AdminTopic, map[string]string{"x": "1"})
	select {
	case payload := <-ch:
		t.Fatalf("setelah unsubscribe tidak boleh menerima pesan: %s", payload)
	case <-time.After(100 * time.Millisecond):
	}
}
