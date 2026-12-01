package repository

import (
        "encoding/json"
        "errors"
        "fmt"
        "github.com/google/uuid"
        "gorm.io/gorm"
        "gorm.io/gorm/clause"
        "mountstore/internal/domain"
        "time"
)

var (
        ErrWebhookConflict    = errors.New("webhook event conflict")
        ErrPaymentNotFound    = errors.New("payment not found")
        ErrPaymentCorrelation = errors.New("payment correlation mismatch")
        ErrStaleOrder         = errors.New("stale order state")
)

func (r *Repository) CreateOrder(order *domain.Order, payment *domain.Payment) error {
        return r.DB.Transaction(func(tx *gorm.DB) error {
                result := tx.Model(&domain.Product{}).Where("id = ? AND status = ? AND (unlimited_stock = ? OR stock >= ?) AND (visible = ? OR product_type = ?)", order.ProductID, "active", true, order.Quantity, true, "reseller_plan").
                        Updates(map[string]interface{}{"stock": gorm.Expr("CASE WHEN unlimited_stock = ? THEN stock ELSE stock - ? END", true, order.Quantity)})
                if result.Error != nil {
                        return result.Error
                }
                if result.RowsAffected == 0 {
                        return gorm.ErrRecordNotFound
                }
                if err := tx.Create(order).Error; err != nil {
                        return err
                }
                return tx.Create(payment).Error
        })
}
func (r *Repository) FindOrder(id, userID string) (*domain.Order, error) {
        var order domain.Order
        query := r.DB.Where("id = ?", id)
        if userID != "" {
                query = query.Where("user_id = ?", userID)
        }
        err := query.First(&order).Error
        return &order, err
}
func (r *Repository) FindOrderByNumber(number string) (*domain.Order, error) {
        var order domain.Order
        err := r.DB.Where("order_number = ?", number).First(&order).Error
        return &order, err
}
func (r *Repository) FindOrderByIdempotency(key string) (*domain.Order, error) {
        var order domain.Order
        err := r.DB.Where("idempotency_key = ?", key).First(&order).Error
        return &order, err
}
func (r *Repository) ListOrders(userID, status string, limit, offset int) ([]domain.Order, int64, error) {
        query := r.DB.Model(&domain.Order{})
        if userID != "" {
                query = query.Where("user_id = ?", userID)
        }
        if status != "" {
                query = query.Where("status = ?", status)
        }
        var total int64
        if err := query.Count(&total).Error; err != nil {
                return nil, 0, err
        }
        var orders []domain.Order
        err := query.Order("created_at DESC").Limit(limit).Offset(offset).Find(&orders).Error
        return orders, total, err
}
func (r *Repository) FindPaymentByOrder(orderID string) (*domain.Payment, error) {
        var payment domain.Payment
        err := r.DB.Where("order_id = ?", orderID).First(&payment).Error
        return &payment, err
}
func (r *Repository) FindPendingPaymentByProviderRef(reference string) (*domain.Payment, error) {
        var payment domain.Payment
        err := r.DB.Where("provider_ref = ? AND status = ?", reference, domain.PaymentPending).Order("created_at ASC").First(&payment).Error
        return &payment, err
}
func (r *Repository) SaveCreatedPayment(payment *domain.Payment) error {

        result := r.DB.Model(&domain.Payment{}).Where("order_id = ? AND (invoice_id = '' OR status IN ?)", payment.OrderID, []string{domain.PaymentExpired, domain.PaymentFailed, domain.PaymentCancelled}).
                Updates(map[string]interface{}{
                        "provider": payment.Provider, "invoice_id": payment.InvoiceID, "invoice_url": payment.InvoiceURL, "instructions": payment.Instructions,
                        "amount": payment.Amount, "provider_ref": payment.ProviderRef, "expires_at": payment.ExpiresAt, "status": domain.PaymentPending,
                        "response_redacted": "invoice_created", "currency": payment.Currency, "live_mode": payment.LiveMode, "updated_at": payment.UpdatedAt,
                        "method_code": payment.MethodCode, "channel_type": payment.ChannelType, "qr_string": payment.QRString,
                        "channel_code": payment.ChannelCode, "channel_name": payment.ChannelName,
                })
        if result.Error != nil {
                return result.Error
        }
        if result.RowsAffected == 0 {
                return ErrStaleOrder
        }
        return nil
}
func (r *Repository) DisablePayment(orderID string) error {
        return r.DB.Model(&domain.Payment{}).Where("order_id = ? AND status = ?", orderID, domain.PaymentPending).
                Updates(map[string]interface{}{"status": domain.PaymentDisabled, "instructions": "QRIS belum dikonfigurasi admin. Admin perlu menempel string QRIS di halaman Metode Pembayaran.", "updated_at": time.Now().UTC()}).Error
}
func (r *Repository) FindPaymentByInvoice(invoiceID string) (*domain.Payment, error) {
        var payment domain.Payment
        err := r.DB.Where("invoice_id = ?", invoiceID).First(&payment).Error
        return &payment, err
}
func (r *Repository) PendingPayments(limit int) ([]domain.Payment, error) {
        var payments []domain.Payment
        err := r.DB.Where("status = ?", domain.PaymentPending).Order("updated_at ASC").Limit(limit).Find(&payments).Error
        return payments, err
}

type VerifiedQRISPayment struct {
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

func orderJobPayload(orderID string) string {
        payload, _ := json.Marshal(map[string]string{"order_id": orderID})
        return string(payload)
}
func (r *Repository) ProcessWebhookEvent(event *domain.WebhookEvent, apply func(*gorm.DB) (string, error)) (string, bool, error) {
        var orderID string
        var duplicate bool
        var processErr error
        err := r.DB.Transaction(func(tx *gorm.DB) error {
                result := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(event)
                if result.Error != nil {
                        return result.Error
                }
                if result.RowsAffected == 0 {
                        var existing domain.WebhookEvent
                        if err := tx.Where("provider = ? AND event_id = ?", event.Provider, event.EventID).First(&existing).Error; err != nil {
                                return err
                        }
                        if existing.BodyHash != event.BodyHash || existing.Status == "rejected" {
                                return ErrWebhookConflict
                        }
                        if existing.Status == "processed" {
                                duplicate = true
                                return nil
                        }
                        event.ID = existing.ID
                }
                processErr = tx.Transaction(func(sp *gorm.DB) error {
                        var err error
                        orderID, err = apply(sp)
                        return err
                })
                now := time.Now().UTC()
                updates := map[string]interface{}{"status": "processed", "processed_at": now, "error": ""}
                if processErr != nil {
                        updates["status"] = "failed"
                        updates["processed_at"] = nil
                        updates["error"] = "processing_failed"
                }
                return tx.Model(&domain.WebhookEvent{}).Where("id = ?", event.ID).Updates(updates).Error
        })
        if err != nil {
                return "", false, err
        }
        return orderID, duplicate, processErr
}
func (r *Repository) RecordRejectedWebhook(provider, reason string) error {
        now := time.Now().UTC()
        return r.DB.Create(&domain.WebhookEvent{ID: uuid.NewString(), Provider: provider, SignatureValid: false, Status: "rejected", Error: reason, ReceivedAt: now}).Error
}
func (r *Repository) ClaimSupplierOrder(orderID string, version int, supplierID, attemptID, reference string, now time.Time) (bool, error) {
        result := r.DB.Model(&domain.Order{}).Where("id = ? AND version = ? AND payment_status = ? AND supplier_attempt_id = '' AND status IN ?", orderID, version, domain.PaymentPaid, []string{domain.OrderPaid, domain.OrderProcessing}).
                Updates(map[string]interface{}{
                        "assigned_supplier": supplierID, "supplier_attempt_id": attemptID, "supplier_reference": reference,
                        "supplier_status": "submitting", "status": domain.OrderProcessing, "failure_reason": "",
                        "next_status_check_at": nil, "version": gorm.Expr("version + 1"), "updated_at": now,
                })
        return result.RowsAffected == 1, result.Error
}
func (r *Repository) ApplySupplierResult(orderID, attemptID string, version int, status, transactionID, serial, message string, nextCheck *time.Time, now time.Time) (*domain.Order, bool, error) {
        return r.ApplySupplierResultTx(r.DB, orderID, attemptID, version, status, transactionID, serial, message, nextCheck, now)
}
func (r *Repository) ApplySupplierResultTx(db *gorm.DB, orderID, attemptID string, version int, status, transactionID, serial, message string, nextCheck *time.Time, now time.Time) (*domain.Order, bool, error) {
        var order domain.Order
        changed := false
        err := db.Transaction(func(tx *gorm.DB) error {
                orderStatus := domain.OrderProcessing
                switch status {
                case "success":
                        orderStatus = domain.OrderCompleted
                case "failed", "refunded", "cancelled":
                        orderStatus = domain.OrderFailed
                }
                result := tx.Model(&domain.Order{}).Where("id = ? AND supplier_attempt_id = ? AND version = ? AND status IN ?", orderID, attemptID, version, []string{domain.OrderPaid, domain.OrderProcessing}).
                        Updates(map[string]interface{}{
                                "supplier_status": status, "supplier_transaction_id": gorm.Expr("CASE WHEN ? <> '' THEN ? ELSE supplier_transaction_id END", transactionID, transactionID),
                                "supplier_reference": gorm.Expr("CASE WHEN ? <> '' THEN ? ELSE supplier_reference END", serial, serial),
                                "failure_reason":     message, "next_status_check_at": nextCheck, "status": orderStatus,
                                "version": gorm.Expr("version + 1"), "updated_at": now,
                        })
                if result.Error != nil {
                        return result.Error
                }
                if result.RowsAffected == 0 {
                        return ErrStaleOrder
                }
                changed = true
                if err := tx.Where("id = ?", orderID).First(&order).Error; err != nil {
                        return err
                }
                if status == "success" {
                        if err := tx.Model(&domain.Product{}).Where("id = ?", order.ProductID).Update("sold", gorm.Expr("sold + ?", order.Quantity)).Error; err != nil {
                                return err
                        }
                }
                if status == "failed" || status == "refunded" || status == "cancelled" {
                        refund := &domain.Refund{ID: uuid.NewString(), OrderID: order.ID, Amount: order.Total, Status: "review_required", Reason: message, CreatedAt: now, UpdatedAt: now}
                        if err := tx.Create(refund).Error; err != nil {
                                return err
                        }
                        var paymentRecord domain.Payment
                        if err := tx.Where("order_id = ?", order.ID).First(&paymentRecord).Error; err == nil && paymentRecord.Provider == "wallet" && paymentRecord.Status != domain.PaymentRefunded && order.UserID != "" {
                                if err := tx.Model(&domain.Payment{}).Where("id = ?", paymentRecord.ID).Update("status", domain.PaymentRefunded).Error; err != nil {
                                        return err
                                }
                                if _, err := r.CreditWallet(tx, order.UserID, order.Total, domain.WalletKindRefund, order.OrderNumber, "Refund otomatis pesanan gagal "+order.OrderNumber); err != nil {
                                        return err
                                }
                                if err := tx.Model(&domain.Refund{}).Where("id = ?", refund.ID).Update("status", "processed").Error; err != nil {
                                        return err
                                }
                        }
                }
                return nil
        })
        if errors.Is(err, ErrStaleOrder) {
                return nil, false, nil
        }
        return &order, changed, err
}
func (r *Repository) CreateSupplierLog(log *domain.SupplierTransactionLog) error {
        return r.DB.Create(log).Error
}
func (r *Repository) ListSupplierLogs(orderID string, limit int) ([]domain.SupplierTransactionLog, error) {
        var logs []domain.SupplierTransactionLog
        query := r.DB.Model(&domain.SupplierTransactionLog{})
        if orderID != "" {
                query = query.Where("order_id = ?", orderID)
        }
        err := query.Order("created_at DESC").Limit(limit).Find(&logs).Error
        return logs, err
}
func (r *Repository) CreateRefund(refund *domain.Refund) error {
        return r.DB.Create(refund).Error
}
func (r *Repository) PendingOrders(limit int) ([]domain.Order, error) {
        var orders []domain.Order
        err := r.DB.Where("payment_status = ? AND status IN ?", domain.PaymentPaid, []string{domain.OrderPaid, domain.OrderProcessing}).
                Order("updated_at ASC").Limit(limit).Find(&orders).Error
        return orders, err
}
