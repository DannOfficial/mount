package repository

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"mountstore/internal/domain"
)

func (r *Repository) ListPaymentMethods(activeOnly bool) ([]domain.PaymentMethod, error) {
	query := r.DB.Model(&domain.PaymentMethod{})
	if activeOnly {
		query = query.Where("active = ?", true)
	}
	var methods []domain.PaymentMethod
	if err := query.Order("sort_order ASC, name ASC").Find(&methods).Error; err != nil {
		return nil, err
	}
	return methods, nil
}

func (r *Repository) FindPaymentMethod(idOrCode string) (*domain.PaymentMethod, error) {
	var method domain.PaymentMethod
	err := r.DB.Where("id = ? OR code = ?", idOrCode, idOrCode).First(&method).Error
	return &method, err
}

func (r *Repository) HasActivePaymentMethods() bool {
	var count int64
	_ = r.DB.Model(&domain.PaymentMethod{}).Where("active = ?", true).Count(&count).Error
	return count > 0
}

func (r *Repository) SavePaymentMethod(method *domain.PaymentMethod) error {
	if method.ID == "" {
		method.ID = uuid.NewString()
		method.CreatedAt = time.Now().UTC()
	}
	method.UpdatedAt = time.Now().UTC()
	if method.Code == "" {
		method.Code = fmt.Sprintf("pm-%s", uuid.NewString()[:8])
	}
	return r.DB.Save(method).Error
}

func (r *Repository) DeletePaymentMethod(id string) error {
	return r.DB.Where("id = ?", id).Delete(&domain.PaymentMethod{}).Error
}

// AttachPaymentMethod binds a chosen local payment method (with its fee) to an
// order's payment record. The amount the buyer must transfer becomes
// order.Total + fee and is written to the payment record.
func (r *Repository) AttachPaymentMethod(orderID string, method *domain.PaymentMethod, amountWithFee int64, instructions string) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var order domain.Order
		if err := tx.Where("id = ?", orderID).First(&order).Error; err != nil {
			return err
		}
		if order.PaymentStatus == domain.PaymentPaid || order.PaymentStatus == domain.PaymentCancelled || order.PaymentStatus == domain.PaymentRefunded {
			return fmt.Errorf("pembayaran pesanan ini sudah final")
		}
		updates := map[string]interface{}{
			"provider":     method.Code,
			"amount":       amountWithFee,
			"instructions": instructions,
			"status":       domain.PaymentPending,
			"updated_at":   time.Now().UTC(),
		}
		if err := tx.Model(&domain.Payment{}).Where("order_id = ?", orderID).Updates(updates).Error; err != nil {
			return err
		}
		return nil
	})
}

// ApplyManualPayment transitions an order payment to a final state exactly the
// way the Kasera webhook does, but keyed on the order itself. Used by the
// admin "konfirmasi pembayaran" action for bank/e-wallet/QRIS transfers.
func (r *Repository) ApplyManualPayment(orderID, status string) (string, bool, error) {
	if status != domain.PaymentPaid && status != domain.PaymentExpired && status != domain.PaymentFailed && status != domain.PaymentCancelled {
		return "", false, fmt.Errorf("status pembayaran tidak didukung")
	}
	var orderIDOut string
	var changed bool
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var paymentRecord domain.Payment
		if err := tx.Where("order_id = ?", orderID).First(&paymentRecord).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrPaymentNotFound
			}
			return err
		}
		var order domain.Order
		if err := tx.Where("id = ?", paymentRecord.OrderID).First(&order).Error; err != nil {
			return err
		}
		if paymentRecord.Status == domain.PaymentPaid || paymentRecord.Status == domain.PaymentRefunded {
			return nil
		}
		updates := map[string]interface{}{"status": status, "updated_at": time.Now().UTC()}
		if status == domain.PaymentPaid {
			paidAt := time.Now().UTC()
			updates["paid_at"] = paidAt
			updates["provider_ref"] = "manual-confirm"
			result := tx.Model(&domain.Payment{}).Where("id = ? AND status NOT IN ?", paymentRecord.ID, []string{domain.PaymentPaid, domain.PaymentRefunded}).Updates(updates)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				return nil
			}
			orderIDOut, changed = order.ID, true
			result = tx.Model(&domain.Order{}).Where("id = ? AND payment_status <> ? AND status NOT IN ?", order.ID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
				Updates(map[string]interface{}{"payment_status": domain.PaymentPaid, "paid_at": paidAt, "status": domain.OrderPaid, "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC()})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				result = tx.Model(&domain.Order{}).Where("id = ? AND payment_status <> ? AND status IN ?", order.ID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
					Updates(map[string]interface{}{"payment_status": domain.PaymentPaid, "paid_at": paidAt, "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC()})
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected == 0 {
					return ErrStaleOrder
				}
				return nil
			}
			now := time.Now().UTC()
			payload := orderJobPayload(order.ID)
			return enqueueJob(tx, &domain.BackgroundJob{ID: uuid.NewString(), Type: "order.process", Payload: payload, DedupeKey: "payment:" + paymentRecord.ID, Status: "pending", MaxAttempts: 8, AvailableAt: now, CreatedAt: now, UpdatedAt: now})
		}
		orderStatus := domain.OrderExpired
		if status == domain.PaymentFailed || status == domain.PaymentCancelled {
			orderStatus = domain.OrderFailed
		}
		if err := tx.Model(&domain.Payment{}).Where("id = ? AND status NOT IN ?", paymentRecord.ID, []string{domain.PaymentPaid, domain.PaymentRefunded}).Updates(updates).Error; err != nil {
			return err
		}
		if err := tx.Model(&domain.Order{}).Where("id = ? AND payment_status <> ? AND status NOT IN ?", order.ID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
			Updates(map[string]interface{}{"payment_status": status, "status": orderStatus, "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC()}).Error; err != nil {
			return err
		}
		return nil
	})
	return orderIDOut, changed, err
}

// CompleteResellerPlan activates the reseller membership once the plan order
// has been paid, then completes the order.
func (r *Repository) CompleteResellerPlan(order *domain.Order, days int) (bool, error) {
	if order.UserID == "" || days <= 0 {
		return false, fmt.Errorf("pesanan reseller tidak valid")
	}
	activated := false
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		var current domain.User
		if err := tx.Where("id = ?", order.UserID).First(&current).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		base := now
		if current.ResellerUntil != nil && current.ResellerUntil.After(now) {
			base = *current.ResellerUntil
		}
		until := base.AddDate(0, 0, days)
		if err := tx.Model(&domain.User{}).Where("id = ?", order.UserID).Updates(map[string]interface{}{"reseller_until": until, "updated_at": now}).Error; err != nil {
			return err
		}
		result := tx.Model(&domain.Order{}).Where("id = ? AND payment_status = ? AND status NOT IN ?", order.ID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
			Updates(map[string]interface{}{"status": domain.OrderCompleted, "supplier_transaction_id": order.OrderNumber, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		activated = result.RowsAffected > 0
		return nil
	})
	return activated, err
}

func (r *Repository) ListResellers() ([]domain.User, error) {
	var users []domain.User
	err := r.DB.Where("reseller_until > ?", time.Now().UTC()).Order("reseller_until DESC").Find(&users).Error
	return users, err
}
