package repository

import (
        "errors"
        "fmt"
        "time"

        "github.com/google/uuid"
        "gorm.io/gorm"

        "mountstore/internal/domain"
)

var ErrInsufficientBalance = errors.New("saldo tidak cukup")

func (r *Repository) WalletBalance(userID string) (int64, error) {
        var user domain.User
        if err := r.DB.Select("balance").Where("id = ?", userID).First(&user).Error; err != nil {
                return 0, err
        }
        return user.Balance, nil
}

func (r *Repository) CreditWallet(db *gorm.DB, userID string, amount int64, kind, reference, note string) (int64, error) {
        if amount <= 0 {
                return 0, fmt.Errorf("nominal saldo tidak valid")
        }
        if db == nil {
                db = r.DB
        }
        result := db.Model(&domain.User{}).Where("id = ?", userID).Update("balance", gorm.Expr("balance + ?", amount))
        if result.Error != nil {
                return 0, result.Error
        }
        if result.RowsAffected == 0 {
                return 0, gorm.ErrRecordNotFound
        }
        var user domain.User
        if err := db.Select("balance").Where("id = ?", userID).First(&user).Error; err != nil {
                return 0, err
        }
        transaction := &domain.WalletTransaction{
                ID: uuid.NewString(), UserID: userID, Kind: kind, Amount: amount,
                BalanceAfter: user.Balance, Reference: truncateStr(reference, 80), Note: truncateStr(note, 300),
                CreatedAt: time.Now().UTC(),
        }
        if err := db.Create(transaction).Error; err != nil {
                return 0, err
        }
        return user.Balance, nil
}

func (r *Repository) DebitWallet(db *gorm.DB, userID string, amount int64, kind, reference, note string) (int64, error) {
        if amount <= 0 {
                return 0, fmt.Errorf("nominal saldo tidak valid")
        }
        if db == nil {
                db = r.DB
        }
        result := db.Model(&domain.User{}).
                Where("id = ? AND balance >= ?", userID, amount).
                Update("balance", gorm.Expr("balance - ?", amount))
        if result.Error != nil {
                return 0, result.Error
        }
        if result.RowsAffected == 0 {
                return 0, ErrInsufficientBalance
        }
        var user domain.User
        if err := db.Select("balance").Where("id = ?", userID).First(&user).Error; err != nil {
                return 0, err
        }
        transaction := &domain.WalletTransaction{
                ID: uuid.NewString(), UserID: userID, Kind: kind, Amount: -amount,
                BalanceAfter: user.Balance, Reference: truncateStr(reference, 80), Note: truncateStr(note, 300),
                CreatedAt: time.Now().UTC(),
        }
        if err := db.Create(transaction).Error; err != nil {
                return 0, err
        }
        return user.Balance, nil
}

func (r *Repository) ListWalletTransactions(userID string, limit int) ([]domain.WalletTransaction, error) {
        var transactions []domain.WalletTransaction
        err := r.DB.Where("user_id = ?", userID).Order("created_at DESC").Limit(limit).Find(&transactions).Error
        return transactions, err
}

func (r *Repository) ListAllWalletTransactions(limit int) ([]domain.WalletTransaction, error) {
        var transactions []domain.WalletTransaction
        err := r.DB.Order("created_at DESC").Limit(limit).Find(&transactions).Error
        return transactions, err
}

func (r *Repository) UserNamesForIDs(ids []string) map[string]domain.User {
        result := map[string]domain.User{}
        if len(ids) == 0 {
                return result
        }
        var users []domain.User
        if err := r.DB.Select("id", "name", "email").Where("id IN ?", ids).Find(&users).Error; err != nil {
                return result
        }
        for _, user := range users {
                result[user.ID] = user
        }
        return result
}

func truncateStr(value string, limit int) string {
        if len(value) <= limit {
                return value
        }
        return value[:limit]
}

func (r *Repository) FindVoucherByCode(code string) (*domain.Voucher, error) {
        var voucher domain.Voucher
        err := r.DB.Where("code = ?", code).First(&voucher).Error
        return &voucher, err
}

func (r *Repository) ListVouchers() ([]domain.Voucher, error) {
        var vouchers []domain.Voucher
        err := r.DB.Order("created_at DESC").Find(&vouchers).Error
        return vouchers, err
}

func (r *Repository) SaveVoucher(voucher *domain.Voucher) error {
        voucher.UpdatedAt = time.Now().UTC()
        if voucher.ID == "" {
                voucher.ID = uuid.NewString()
                voucher.CreatedAt = voucher.UpdatedAt
                return r.DB.Create(voucher).Error
        }
        return r.DB.Save(voucher).Error
}

func (r *Repository) DeleteVoucher(id string) error {
        return r.DB.Where("id = ?", id).Delete(&domain.Voucher{}).Error
}

func (r *Repository) CountVoucherRedemptions(voucherID, userID string) (int64, error) {
        var count int64
        query := r.DB.Model(&domain.VoucherRedemption{}).Where("voucher_id = ?", voucherID)
        if userID != "" {
                query = query.Where("user_id = ?", userID)
        }
        err := query.Count(&count).Error
        return count, err
}

func (r *Repository) CreateVoucherRedemption(db *gorm.DB, redemption *domain.VoucherRedemption) error {
        if db == nil {
                db = r.DB
        }
        if redemption.ID == "" {
                redemption.ID = uuid.NewString()
        }
        redemption.CreatedAt = time.Now().UTC()
        if err := db.Create(redemption).Error; err != nil {
                return err
        }
        return db.Model(&domain.Voucher{}).Where("id = ?", redemption.VoucherID).
                Update("used_count", gorm.Expr("used_count + 1")).Error
}

func (r *Repository) FindUserByReferralCode(code string) (*domain.User, error) {
        var user domain.User
        err := r.DB.Where("referral_code = ?", code).First(&user).Error
        return &user, err
}

func (r *Repository) CountReferrals(userID string) (int64, error) {
        var count int64
        err := r.DB.Model(&domain.User{}).Where("referred_by = ?", userID).Count(&count).Error
        return count, err
}

func (r *Repository) EnsureReferralCode(userID, code string) error {
        return r.DB.Model(&domain.User{}).Where("id = ?", userID).Update("referral_code", code).Error
}

func (r *Repository) ActiveSessionCount(userID string) (int64, error) {
        var count int64
        err := r.DB.Model(&domain.Session{}).
                Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, time.Now().UTC()).
                Count(&count).Error
        return count, err
}

func (r *Repository) RevokeOldestSessions(userID string, keep int) error {
        var sessions []domain.Session
        if err := r.DB.Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", userID, time.Now().UTC()).
                Order("created_at DESC").Find(&sessions).Error; err != nil {
                return err
        }
        if len(sessions) <= keep {
                return nil
        }
        stale := sessions[keep:]
        ids := make([]string, 0, len(stale))
        for _, session := range stale {
                ids = append(ids, session.ID)
        }
        now := time.Now().UTC()
        return r.DB.Model(&domain.Session{}).Where("id IN ?", ids).Update("revoked_at", now).Error
}

func (r *Repository) UpdateUserPIN(userID, pinHash string) error {
        return r.DB.Model(&domain.User{}).Where("id = ?", userID).Update("pin_hash", pinHash).Error
}

func (r *Repository) UpdateUserBalanceMeta(userID string, updates map[string]interface{}) error {
        return r.DB.Model(&domain.User{}).Where("id = ?", userID).Updates(updates).Error
}

func (r *Repository) CreateWalletPaidOrder(order *domain.Order, payment *domain.Payment, userID string, amount int64) error {
        return r.DB.Transaction(func(tx *gorm.DB) error {
                result := tx.Model(&domain.Product{}).Where("id = ? AND visible = ? AND status = ? AND (unlimited_stock = ? OR stock >= ?)", order.ProductID, true, "active", true, order.Quantity).
                        Updates(map[string]interface{}{"stock": gorm.Expr("CASE WHEN unlimited_stock = ? THEN stock ELSE stock - ? END", true, order.Quantity)})
                if result.Error != nil {
                        return result.Error
                }
                if result.RowsAffected == 0 {
                        return gorm.ErrRecordNotFound
                }
                if _, err := r.DebitWallet(tx, userID, amount, domain.WalletKindPurchase, order.OrderNumber, "Pembayaran pesanan "+order.OrderNumber); err != nil {
                        return err
                }
                now := time.Now().UTC()
                order.PaymentStatus = domain.PaymentPaid
                order.Status = domain.OrderPaid
                order.PaidAt = &now
                order.UpdatedAt = now
                payment.PaidAt = &now
                payment.UpdatedAt = now
                if err := tx.Create(order).Error; err != nil {
                        return err
                }
                if err := tx.Create(payment).Error; err != nil {
                        return err
                }
                payload := []byte(`{"order_id":"` + order.ID + `"}`)
                job := &domain.BackgroundJob{
                        ID: uuid.NewString(), Type: "order.process", Payload: string(payload),
                        DedupeKey: "payment:" + payment.ID, Status: "pending",
                        MaxAttempts: 8, AvailableAt: now, CreatedAt: now, UpdatedAt: now,
                }
                return enqueueJob(tx, job)
        })
}

func (r *Repository) CreateTopupOrder(order *domain.Order, payment *domain.Payment) error {
        return r.DB.Transaction(func(tx *gorm.DB) error {
                if err := tx.Create(order).Error; err != nil {
                        return err
                }
                return tx.Create(payment).Error
        })
}

// MarkJokiOrderProcessing moves a paid joki (manual service) order into the
// admin queue: status processing with supplier_status manual-joki, so it is
// never dispatched to an external supplier.
func (r *Repository) MarkJokiOrderProcessing(orderID string) (bool, error) {
        result := r.DB.Model(&domain.Order{}).
                Where("id = ? AND payment_status = ? AND status NOT IN ?", orderID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
                Updates(map[string]interface{}{
                        "status": domain.OrderProcessing, "supplier_status": "manual-joki",
                        "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC(),
                })
        return result.RowsAffected > 0, result.Error
}

// MarkOrderCompleted finishes an order that was fulfilled manually (joki
// services), stamping the supplier status/reference for the audit trail.
func (r *Repository) MarkOrderCompleted(orderID, supplierStatus, reference string) (bool, error) {
        result := r.DB.Model(&domain.Order{}).
                Where("id = ? AND status NOT IN ?", orderID, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
                Updates(map[string]interface{}{
                        "status": domain.OrderCompleted, "supplier_status": supplierStatus, "supplier_reference": reference,
                        "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC(),
                })
        return result.RowsAffected > 0, result.Error
}

func (r *Repository) CompleteWalletTopup(orderID, userID string, amount int64, orderNumber string) (bool, error) {
        credited := false
        err := r.DB.Transaction(func(tx *gorm.DB) error {
                result := tx.Model(&domain.Order{}).
                        Where("id = ? AND payment_status = ? AND status NOT IN ?", orderID, domain.PaymentPaid, []string{domain.OrderCompleted, domain.OrderFailed, domain.OrderCancelled}).
                        Updates(map[string]interface{}{
                                "status": domain.OrderCompleted, "supplier_status": "completed",
                                "supplier_reference": orderNumber, "version": gorm.Expr("version + 1"), "updated_at": time.Now().UTC(),
                        })
                if result.Error != nil {
                        return result.Error
                }
                if result.RowsAffected == 0 {
                        return nil
                }
                if _, err := r.CreditWallet(tx, userID, amount, domain.WalletKindTopup, orderNumber, "Top up saldo via invoice "+orderNumber); err != nil {
                        return err
                }
                credited = true
                return nil
        })
        return credited, err
}

func (r *Repository) RefundWalletForOrder(orderID, userID string, amount int64, orderNumber string) error {
        return r.DB.Transaction(func(tx *gorm.DB) error {
                _, err := r.CreditWallet(tx, userID, amount, domain.WalletKindRefund, orderNumber, "Pengembalian dana pesanan gagal "+orderNumber)
                return err
        })
}
