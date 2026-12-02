package repository

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"mountstore/internal/domain"
)

// Order workflow manual: transisi status pesanan dengan optimistic locking
// (version) + timeline order_events. Semua transisi idempotent — transisi
// dari status yang tidak diizinkan tidak mengubah apa pun.

var (
	ErrOrderNotFound     = errors.New("pesanan tidak ditemukan")
	ErrInvalidTransition = errors.New("perubahan status pesanan tidak diizinkan dari status saat ini")
)

// RecordOrderEvent menambahkan entri timeline pesanan.
func (r *Repository) RecordOrderEvent(tx *gorm.DB, orderID, event, actorID, actorName, note string) error {
	db := r.DB
	if tx != nil {
		db = tx
	}
	return db.Create(&domain.OrderEvent{
		ID: uuid.NewString(), OrderID: orderID, Event: event,
		ActorID: actorID, ActorName: actorName, Note: note,
		CreatedAt: time.Now().UTC(),
	}).Error
}

// ListOrderEvents mengembalikan timeline pesanan terbaru di akhir.
func (r *Repository) ListOrderEvents(orderID string, limit int) ([]domain.OrderEvent, error) {
	var events []domain.OrderEvent
	err := r.DB.Where("order_id = ?", orderID).Order("created_at ASC, id ASC").Limit(limit).Find(&events).Error
	return events, err
}

// transitionOrder menjalankan transisi status atomik: hanya jika status saat
// ini masih ada di allowedFrom. Mengembalikan true bila transisi terjadi.
func transitionOrder(tx *gorm.DB, orderID string, allowedFrom []string, updates map[string]interface{}) (bool, *domain.Order, error) {
	var order domain.Order
	if err := tx.Where("id = ?", orderID).First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil, ErrOrderNotFound
		}
		return false, nil, err
	}
	allowed := false
	for _, from := range allowedFrom {
		if order.Status == from {
			allowed = true
			break
		}
	}
	if !allowed {
		return false, &order, nil
	}
	updates["version"] = gorm.Expr("version + 1")
	updates["updated_at"] = time.Now().UTC()
	result := tx.Model(&domain.Order{}).Where("id = ? AND status = ?", orderID, order.Status).Updates(updates)
	if result.Error != nil {
		return false, &order, result.Error
	}
	if result.RowsAffected == 0 {
		return false, &order, nil
	}
	order.Status = fmt.Sprintf("%v", updates["status"])
	return true, &order, nil
}

// ApproveOrder: pending_review -> approved (menandai reviewer).
func (r *Repository) ApproveOrder(orderID, actorID string) (bool, *domain.Order, error) {
	var changed bool
	var order *domain.Order
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var err error
		changed, order, err = transitionOrder(tx, orderID,
			[]string{domain.OrderPendingReview, domain.OrderPendingPayment, domain.OrderPaid},
			map[string]interface{}{"status": domain.OrderApproved, "reviewed_by": actorID, "reviewed_at": now})
		if err != nil || !changed {
			return err
		}
		return r.RecordOrderEvent(tx, orderID, "approved", actorID, "", "Pesanan disetujui admin")
	})
	return changed, order, err
}

// RejectOrder: pending_review/approved -> rejected dengan alasan.
func (r *Repository) RejectOrder(orderID, actorID, reason string) (bool, *domain.Order, error) {
	var changed bool
	var order *domain.Order
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var err error
		changed, order, err = transitionOrder(tx, orderID,
			[]string{domain.OrderPendingReview, domain.OrderPendingPayment, domain.OrderApproved},
			map[string]interface{}{"status": domain.OrderRejected, "failure_reason": reason, "reviewed_by": actorID, "reviewed_at": now})
		if err != nil || !changed {
			return err
		}
		return r.RecordOrderEvent(tx, orderID, "rejected", actorID, "", reason)
	})
	return changed, order, err
}

// StartOrderProcessing: approved/paid -> processing.
func (r *Repository) StartOrderProcessing(orderID, actorID string) (bool, *domain.Order, error) {
	var changed bool
	var order *domain.Order
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		changed, order, err = transitionOrder(tx, orderID,
			[]string{domain.OrderApproved, domain.OrderPaid, domain.OrderProcessing},
			map[string]interface{}{"status": domain.OrderProcessing})
		if err != nil || !changed {
			return err
		}
		return r.RecordOrderEvent(tx, orderID, "processing", actorID, "", "Admin memulai pengerjaan pesanan")
	})
	return changed, order, err
}

// CompleteOrderWithDelivery: approved/processing/paid -> completed + info
// pengiriman untuk pelanggan.
func (r *Repository) CompleteOrderWithDelivery(orderID, actorID, deliveryInfo string) (bool, *domain.Order, error) {
	var changed bool
	var order *domain.Order
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		updates := map[string]interface{}{"status": domain.OrderCompleted, "supplier_status": "completed-manual"}
		if deliveryInfo != "" {
			updates["delivery_info"] = deliveryInfo
		}
		changed, order, err = transitionOrder(tx, orderID,
			[]string{domain.OrderApproved, domain.OrderProcessing, domain.OrderPaid},
			updates)
		if err != nil || !changed {
			return err
		}
		note := "Pesanan selesai dikerjakan"
		if deliveryInfo != "" {
			note += " — info pengiriman dicatat"
		}
		return r.RecordOrderEvent(tx, orderID, "completed", actorID, "", note)
	})
	return changed, order, err
}

// CancelOrderWithReason: status non-terminal -> cancelled dengan alasan.
func (r *Repository) CancelOrderWithReason(orderID, actorID, reason string) (bool, *domain.Order, error) {
	var changed bool
	var order *domain.Order
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var err error
		changed, order, err = transitionOrder(tx, orderID,
			[]string{domain.OrderPendingReview, domain.OrderPendingPayment, domain.OrderApproved, domain.OrderPaid, domain.OrderProcessing},
			map[string]interface{}{"status": domain.OrderCancelled, "failure_reason": reason})
		if err != nil || !changed {
			return err
		}
		if err := tx.Model(&domain.Payment{}).Where("order_id = ? AND status = ?", orderID, domain.PaymentPending).
			Updates(map[string]interface{}{"status": domain.PaymentCancelled, "updated_at": time.Now().UTC()}).Error; err != nil {
			return err
		}
		return r.RecordOrderEvent(tx, orderID, "cancelled", actorID, "", reason)
	})
	return changed, order, err
}

// SaveOrderNote menyimpan catatan internal admin (tanpa mengubah status).
func (r *Repository) SaveOrderNote(orderID, actorID, note string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&domain.Order{}).Where("id = ?", orderID).
			Updates(map[string]interface{}{"admin_note": note, "updated_at": time.Now().UTC()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrOrderNotFound
		}
		return r.RecordOrderEvent(tx, orderID, "note", actorID, "", "Catatan internal diperbarui")
	})
}

// SaveDeliveryInfo menyimpan info pengiriman (tanpa mengubah status).
func (r *Repository) SaveDeliveryInfo(orderID, actorID, info string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&domain.Order{}).Where("id = ?", orderID).
			Updates(map[string]interface{}{"delivery_info": info, "updated_at": time.Now().UTC()})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return ErrOrderNotFound
		}
		return r.RecordOrderEvent(tx, orderID, "delivery_info", actorID, "", "Info pengiriman diperbarui")
	})
}
