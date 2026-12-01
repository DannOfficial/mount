import re

path = "/home/z/my-project/mount-repo/internal/repository/commerce.go"
s = open(path).read()

old_start = s.index("type VerifiedKaseraPayment struct {")
old_end = s.index("func orderJobPayload(orderID string) string {")

new_block = '''type VerifiedQRISPayment struct {
	Amount    int64
	Reference string
	Status    string
	PaidAt    *time.Time
}

func (r *Repository) ApplyQRISPayment(db *gorm.DB, verification VerifiedQRISPayment) (string, bool, error) {
	if db == nil {
		db = r.DB
	}
	var orderID string
	var changed bool
	err := db.Transaction(func(tx *gorm.DB) error {
		var paymentRecord domain.Payment
		query := tx.Where("provider = ? AND amount = ? AND status = ?", "qris", verification.Amount, domain.PaymentPending)
		if verification.Reference != "" {
			query = tx.Where("provider = ? AND (amount = ? OR id = ? OR provider_ref = ?) AND status = ?", "qris", verification.Amount, verification.Reference, verification.Reference, domain.PaymentPending)
		}
		if err := query.Order("created_at ASC").First(&paymentRecord).Error; err != nil {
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
		if verification.Status != domain.PaymentPaid && verification.Status != domain.PaymentExpired && verification.Status != domain.PaymentFailed && verification.Status != domain.PaymentCancelled {
			return fmt.Errorf("unsupported payment status")
		}
		updates := map[string]interface{}{"status": verification.Status, "updated_at": time.Now().UTC()}
		if verification.Reference != "" {
			updates["provider_ref"] = verification.Reference
		}
		if verification.Status == domain.PaymentPaid {
			if verification.PaidAt == nil {
				return fmt.Errorf("paid timestamp is required")
			}
			updates["paid_at"] = *verification.PaidAt
		}
		result := tx.Model(&domain.Payment{}).Where("id = ? AND status NOT IN ?", paymentRecord.ID, []string{domain.PaymentPaid, domain.PaymentRefunded}).Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return nil
		}
		orderID = order.ID
		changed = true
		if verification.Status == domain.PaymentPaid {
			result = tx.Model(&domain.Order{}).Where("id = ? AND payment_status <> ? AND status NOT IN ?", order.ID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
				Updates(map[string]interface{}{"payment_status": domain.PaymentPaid, "paid_at": *verification.PaidAt, "status": domain.OrderPaid, "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC()})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 0 {
				result = tx.Model(&domain.Order{}).Where("id = ? AND payment_status <> ? AND status IN ?", order.ID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
					Updates(map[string]interface{}{"payment_status": domain.PaymentPaid, "paid_at": *verification.PaidAt, "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC()})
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
		if verification.Status == domain.PaymentFailed || verification.Status == domain.PaymentCancelled {
			orderStatus = domain.OrderFailed
		}
		return tx.Model(&domain.Order{}).Where("id = ? AND payment_status <> ? AND status NOT IN ?", order.ID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
			Updates(map[string]interface{}{"payment_status": verification.Status, "status": orderStatus, "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC()}).Error
	})
	return orderID, changed, err
}
func (r *Repository) SavePayout(payout *domain.Payout) error {
	return r.DB.Save(payout).Error
}
func (r *Repository) ListPayouts(limit int) ([]domain.Payout, error) {
	var payouts []domain.Payout
	if limit <= 0 {
		limit = 50
	}
	err := r.DB.Order("created_at DESC").Limit(limit).Find(&payouts).Error
	return payouts, err
}
func (r *Repository) FindPendingQRISPaymentByAmount(amount int64) (*domain.Payment, error) {
	var payment domain.Payment
	err := r.DB.Where("provider = ? AND amount = ? AND status = ?", "qris", amount, domain.PaymentPending).Order("created_at ASC").First(&payment).Error
	if err != nil {
		return nil, err
	}
	return &payment, nil
}

'''

s = s[:old_start] + new_block + s[old_end:]
open(path, "w").write(s)
print("repository commerce.go patched")
