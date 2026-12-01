#!/usr/bin/env python3
import re, sys

path = '/home/z/my-project/mount-store/internal/service/commerce.go'
src = open(path).read()

# 1. Update order creation block with voucher fields + wallet payment branch
old_block = '''        order := &domain.Order{
                ID: uuid.NewString(), OrderNumber: orderNumber, UserID: userID, ProductID: product.ID,
                Quantity: 1, UnitPrice: product.SellingPrice, Total: total,
                Status: domain.OrderPendingPayment, PaymentStatus: domain.PaymentPending,
                CustomerData: string(encodedData), Destination: destination, IdempotencyKey: input.IdempotencyKey,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        liveMode := s.cfg.PaymentMode == "live"
        paymentRecord := &domain.Payment{
                ID: uuid.NewString(), OrderID: order.ID, Provider: "kasera", Amount: total,
                Status: domain.PaymentPending, Currency: "IDR", LiveMode: &liveMode,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if err := s.repo.CreateOrder(order, paymentRecord); err != nil {
                existing, findErr := s.repo.FindOrderByIdempotency(input.IdempotencyKey)
                if findErr == nil && existing.UserID == userID && existing.ProductID == input.ProductID {
                        paymentRecord, findErr = s.repo.FindPaymentByOrder(existing.ID)
                        return existing, paymentRecord, findErr
                }
                if errors.Is(err, gorm.ErrRecordNotFound) {
                        return nil, nil, fmt.Errorf("stok produk habis")
                }
                return nil, nil, err
        }
        if userID != "" {
                _ = s.notify.Notify(userID, "order_created", "Pesanan dibuat", "Pesanan "+order.OrderNumber+" menunggu pembayaran.")
        }'''

new_block = '''        order := &domain.Order{
                ID: uuid.NewString(), OrderNumber: orderNumber, UserID: userID, ProductID: product.ID,
                Quantity: 1, UnitPrice: product.SellingPrice, DiscountAmount: discount, VoucherCode: strings.ToUpper(strings.TrimSpace(input.VoucherCode)),
                Total: total,
                Status: domain.OrderPendingPayment, PaymentStatus: domain.PaymentPending,
                CustomerData: string(encodedData), Destination: destination, IdempotencyKey: input.IdempotencyKey,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if input.PaymentMethod == PaymentMethodWallet && userID != "" {
                if err := s.payOrderWithWallet(user, order, input.PIN); err != nil {
                        return nil, nil, err
                }
                if voucher != nil {
                        _ = s.repo.CreateVoucherRedemption(nil, &domain.VoucherRedemption{
                                VoucherID: voucher.ID, UserID: userID, OrderID: order.ID, Code: voucher.Code, Discount: discount,
                        })
                }
                return order, nil, nil
        }
        liveMode := s.cfg.PaymentMode == "live"
        paymentRecord := &domain.Payment{
                ID: uuid.NewString(), OrderID: order.ID, Provider: "kasera", Amount: total,
                Status: domain.PaymentPending, Currency: "IDR", LiveMode: &liveMode,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if err := s.repo.CreateOrder(order, paymentRecord); err != nil {
                existing, findErr := s.repo.FindOrderByIdempotency(input.IdempotencyKey)
                if findErr == nil && existing.UserID == userID && existing.ProductID == input.ProductID {
                        paymentRecord, findErr = s.repo.FindPaymentByOrder(existing.ID)
                        return existing, paymentRecord, findErr
                }
                if errors.Is(err, gorm.ErrRecordNotFound) {
                        return nil, nil, fmt.Errorf("stok produk habis")
                }
                return nil, nil, err
        }
        if voucher != nil {
                if err := s.repo.CreateVoucherRedemption(nil, &domain.VoucherRedemption{
                        VoucherID: voucher.ID, UserID: userID, OrderID: order.ID, Code: voucher.Code, Discount: discount,
                }); err != nil {
                        return nil, nil, fmt.Errorf("gagal menyimpan penggunaan voucher")
                }
        }
        if userID != "" {
                _ = s.notify.Notify(userID, "order_created", "Pesanan dibuat", "Pesanan "+order.OrderNumber+" menunggu pembayaran.")
        }'''

assert old_block in src, 'order block not found'
src = src.replace(old_block, new_block, 1)

# 2. Insert payOrderWithWallet, ResolveVoucher, CreateTopup, CompleteWalletTopup helpers after Checkout function end.
anchor = '''func validatedCustomerFields(raw string, values map[string]string) (map[string]string, error) {'''
helpers = '''func (s *CommerceService) payOrderWithWallet(user *domain.User, order *domain.Order, pin string) error {
        if user == nil {
                return fmt.Errorf("pembayaran saldo hanya untuk akun terdaftar")
        }
        if user.PINHash != "" {
                if pin == "" {
                        return fmt.Errorf("PIN transaksi wajib diisi untuk pembayaran saldo")
                }
                if !security.VerifyPassword(pin, user.PINHash) {
                        return fmt.Errorf("PIN transaksi salah")
                }
        }
        now := s.now().UTC()
        expires := now.Add(24 * time.Hour)
        order.ExpiresAt = &expires
        paymentRecord := &domain.Payment{
                ID: uuid.NewString(), OrderID: order.ID, Provider: "wallet", Amount: order.Total,
                Status: domain.PaymentPaid, Currency: "IDR", PaidAt: &now,
                Instructions: "Dibayar dengan saldo MOUNT STORE.", CreatedAt: now, UpdatedAt: now,
        }
        return s.repo.CreateWalletPaidOrder(order, paymentRecord, user.ID, order.Total)
}

func (s *CommerceService) ResolveVoucher(code string, spend int64, userID string) (*domain.Voucher, int64, error) {
        voucher, err := s.repo.FindVoucherByCode(code)
        if err != nil {
                return nil, 0, fmt.Errorf("kode voucher tidak ditemukan")
        }
        now := s.now().UTC()
        if !voucher.Active {
                return nil, 0, fmt.Errorf("voucher tidak aktif")
        }
        if voucher.StartsAt != nil && now.Before(*voucher.StartsAt) {
                return nil, 0, fmt.Errorf("voucher belum berlaku")
        }
        if voucher.ExpiresAt != nil && now.After(*voucher.ExpiresAt) {
                return nil, 0, fmt.Errorf("voucher sudah kedaluwarsa")
        }
        if voucher.UsageLimit > 0 && voucher.UsedCount >= voucher.UsageLimit {
                return nil, 0, fmt.Errorf("kuota voucher sudah habis")
        }
        if voucher.PerUserLimit <= 0 {
                voucher.PerUserLimit = 1
        }
        if userID != "" {
                used, err := s.repo.CountVoucherRedemptions(voucher.ID, userID)
                if err != nil {
                        return nil, 0, err
                }
                if used >= int64(voucher.PerUserLimit) {
                        return nil, 0, fmt.Errorf("voucher ini sudah kamu gunakan")
                }
        }
        if voucher.MinSpend > 0 && spend < voucher.MinSpend {
                return nil, 0, fmt.Errorf("minimal belanja untuk voucher ini belum terpenuhi")
        }
        discount := voucher.Value
        if voucher.Kind != "fixed" {
                discount = spend * voucher.Value / 100
        }
        if voucher.MaxDiscount > 0 && discount > voucher.MaxDiscount {
                discount = voucher.MaxDiscount
        }
        if discount > spend {
                discount = spend
        }
        if discount < 0 {
                discount = 0
        }
        return voucher, discount, nil
}

func (s *CommerceService) CreateTopup(ctx context.Context, user *domain.User, amount int64) (*domain.Order, *domain.Payment, error) {
        if user == nil {
                return nil, nil, fmt.Errorf("top up saldo wajib login")
        }
        if !s.settings.Bool("wallet_topup_enabled", true) {
                return nil, nil, fmt.Errorf("top up saldo sedang dinonaktifkan")
        }
        min := int64(s.settings.Int("wallet_topup_min", 10000))
        max := int64(s.settings.Int("wallet_topup_max", 10000000))
        if amount < min || amount > max {
                return nil, nil, fmt.Errorf("nominal top up harus antara batas yang tersedia")
        }
        product, err := s.repo.FindProduct(WalletTopupProductID)
        if err != nil {
                return nil, nil, fmt.Errorf("fitur saldo belum terpasang")
        }
        now := s.now().UTC()
        expires := now.Add(24 * time.Hour)
        orderNumber := "TP-" + now.Format("20060102") + "-" + strings.ToUpper(uuid.NewString()[:8])
        encodedData, _ := json.Marshal(map[string]string{"kind": "topup", "email": user.Email})
        order := &domain.Order{
                ID: uuid.NewString(), OrderNumber: orderNumber, UserID: user.ID, ProductID: product.ID,
                Quantity: 1, UnitPrice: amount, Total: amount,
                Status: domain.OrderPendingPayment, PaymentStatus: domain.PaymentPending,
                CustomerData: string(encodedData), Destination: user.ID, IdempotencyKey: "topup-" + uuid.NewString(),
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        liveMode := s.cfg.PaymentMode == "live"
        paymentRecord := &domain.Payment{
                ID: uuid.NewString(), OrderID: order.ID, Provider: "kasera", Amount: amount,
                Status: domain.PaymentPending, Currency: "IDR", LiveMode: &liveMode,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if err := s.repo.CreateTopupOrder(order, paymentRecord); err != nil {
                return nil, nil, err
        }
        _ = s.notify.Notify(user.ID, "topup_created", "Top up saldo dibuat", "Top up "+orderNumber+" menunggu pembayaran.")
        if err := s.EnsurePayment(ctx, order, paymentRecord); err != nil && !errors.Is(err, ErrPaymentDisabled) {
                return order, paymentRecord, err
        }
        return order, paymentRecord, nil
}

'''
assert anchor in src, 'anchor not found'
src = src.replace(anchor, helpers + anchor, 1)

# 3. ProcessOrder: wallet_topup special case
old_po = '''        product, err := s.repo.FindProductIncludingDeleted(order.ProductID)
        if err != nil {
                return err
        }
        adapter, supplierRecord, err := s.adapterForOrder(order, product)
        if err != nil {
                return err
        }'''
new_po = '''        product, err := s.repo.FindProductIncludingDeleted(order.ProductID)
        if err != nil {
                return err
        }
        if product.ProductType == "wallet_topup" {
                return s.completeWalletTopup(order)
        }
        adapter, supplierRecord, err := s.adapterForOrder(order, product)
        if err != nil {
                return err
        }'''
assert old_po in src, 'processorder anchor not found'
src = src.replace(old_po, new_po, 1)

# 4. Add completeWalletTopup at end of file
src += '''
func (s *CommerceService) completeWalletTopup(order *domain.Order) error {
        credited, err := s.repo.CompleteWalletTopup(order.ID, order.UserID, order.Total, order.OrderNumber)
        if err != nil {
                return err
        }
        if credited {
                _ = s.notify.Notify(order.UserID, "topup_success", "Saldo bertambah", "Top up "+order.OrderNumber+" berhasil masuk ke saldo akunmu.")
        }
        return nil
}
'''

open(path, 'w').write(src)
print('commerce.go patched OK')
