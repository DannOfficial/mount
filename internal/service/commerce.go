package service

import (
        "context"
        "crypto/sha256"
        "encoding/hex"
        "encoding/json"
        "errors"
        "fmt"
        "github.com/google/uuid"
        "gorm.io/gorm"
        "log"
        "mountstore/internal/config"
        "mountstore/internal/domain"
        "mountstore/internal/payment"
        "mountstore/internal/payment/kasera"
        "mountstore/internal/repository"
        "mountstore/internal/security"
        "mountstore/internal/supplier"
        "mountstore/internal/supplier/digiflazz"
        "net/url"
        "strings"
        "time"
)

var ErrPaymentDisabled = errors.New("payment gateway is not configured")
var ErrSupplierUnavailable = errors.New("no configured supplier is available")
var ErrNotConfiguredForSupplier = errors.New("supplier belum dikonfigurasi")

type OrderEventNotifier interface {
        OrderEvent(event, orderID string)
}
type CommerceService struct {
        repo       *repository.Repository
        cfg        *config.Config
        settings   *SettingsService
        notify     *NotificationService
        hub        *Hub
        suppliers  map[string]supplier.Adapter
        gateway    payment.Gateway
        now        func() time.Time
        waNotifier OrderEventNotifier
}

func NewCommerceService(repo *repository.Repository, cfg *config.Config, settings *SettingsService, notify *NotificationService, suppliers map[string]supplier.Adapter, gateway payment.Gateway) *CommerceService {
        return &CommerceService{repo: repo, cfg: cfg, settings: settings, notify: notify, hub: nil, suppliers: suppliers, gateway: gateway, now: time.Now}
}

// SetRealtimeHub wires the SSE hub so order/payment changes stream live to
// the customer payment page, the customer dashboard, and the admin console.
func (s *CommerceService) SetRealtimeHub(h *Hub) {
        if s == nil || h == nil {
                return
        }
        s.hub = h
}
func (s *CommerceService) SetOrderNotifier(n OrderEventNotifier) {
        if s == nil || n == nil {
                return
        }
        s.waNotifier = n
}
func (s *CommerceService) orderEvent(event, orderID string) {
        if s == nil || orderID == "" {
                return
        }
        if s.waNotifier != nil {
                go s.waNotifier.OrderEvent(event, orderID)
        }
        s.broadcastOrder(event, orderID)
}

// broadcastOrder pushes a lightweight order event over SSE to everyone who
// cares: the order page (guest-safe, keyed by order id), the admin console,
// and the owning customer (when the order belongs to a registered user).
func (s *CommerceService) broadcastOrder(event, orderID string) {
        if s == nil || s.hub == nil || orderID == "" {
                return
        }
        order, err := s.repo.FindOrder(orderID, "")
        if err != nil || order == nil {
                return
        }
        payload := map[string]interface{}{
                "type":            "order",
                "event":           event,
                "order_id":        order.ID,
                "order_number":    order.OrderNumber,
                "status":          order.Status,
                "payment_status":  order.PaymentStatus,
                "total":           order.Total,
                "updated_at":      order.UpdatedAt.Format(time.RFC3339),
                "updated_at_text": order.UpdatedAt.Format("02 Jan 2006 15:04"),
        }
        go func() {
                defer func() { _ = recover() }()
                s.hub.Publish(OrderTopic(order.ID), payload)
                s.hub.Publish(AdminTopic, payload)
                if order.UserID != "" {
                        s.hub.Publish(order.UserID, payload)
                }
        }()
}

// OrderTopic is the SSE topic for a single order page (guest-safe: the UUID
// in the topic is the same secret that protects the order page itself).
func OrderTopic(orderID string) string { return "order:" + orderID }

// AdminTopic is the SSE topic every signed-in admin listens on for live
// updates of orders, payments, and dashboard counters.
const AdminTopic = "admin"

type CheckoutInput struct {
        ProductID      string
        CustomerData   map[string]string
        IdempotencyKey string
        Confirmed      bool
        GuestEmail     string
        GuestPhone     string
        VoucherCode    string
        PaymentMethod  string
        PIN            string
}

const (
        PaymentMethodGateway  = "gateway"
        PaymentMethodWallet   = "wallet"
        WalletTopupProductID  = "wallet-topup-product"
        ResellerPlanProductID = "reseller-plan-product"
)

func (s *CommerceService) localPaymentsEnabled() bool {
        return s.settings.String("payment_provider", "kasera") != "kasera"
}
func (s *CommerceService) ResellerDiscount(selling int64) int64 {
        if !s.settings.Bool("reseller_enabled", true) {
                return 0
        }
        pct := int64(s.settings.Int("reseller_discount_percent", 11))
        if pct <= 0 || pct >= 100 {
                return 0
        }
        return selling * pct / 100
}
func (s *CommerceService) Checkout(ctx context.Context, user *domain.User, input CheckoutInput) (*domain.Order, *domain.Payment, error) {
        userID := ""
        if user != nil {
                userID = user.ID
        }
        if len(input.IdempotencyKey) < 8 || len(input.IdempotencyKey) > 80 {
                return nil, nil, fmt.Errorf("idempotency key tidak valid")
        }
        if existing, err := s.repo.FindOrderByIdempotency(input.IdempotencyKey); err == nil {
                if existing.UserID != userID || existing.ProductID != input.ProductID {
                        return nil, nil, fmt.Errorf("idempotency key sudah digunakan")
                }
                paymentRecord, err := s.repo.FindPaymentByOrder(existing.ID)
                return existing, paymentRecord, err
        } else if !errors.Is(err, gorm.ErrRecordNotFound) {
                return nil, nil, err
        }
        if !input.Confirmed {
                return nil, nil, fmt.Errorf("konfirmasi produk dan data tujuan wajib disetujui")
        }
        product, err := s.repo.FindProduct(input.ProductID)
        if err != nil {
                return nil, nil, fmt.Errorf("produk tidak ditemukan")
        }
        if product.Status != "active" || !product.Visible || (!product.UnlimitedStock && product.Stock < 1) {
                if product.ProductType != "reseller_plan" || product.Status != "active" {
                        return nil, nil, fmt.Errorf("produk tidak tersedia")
                }
        }
        total := product.SellingPrice
        if product.ProductType == "reseller_plan" {
                total = int64(s.settings.Int("reseller_plan_price", 0))
                if total < 0 {
                        return nil, nil, fmt.Errorf("harga paket reseller tidak valid")
                }
                if total == 0 {
                        return nil, nil, fmt.Errorf("harga reseller Rp0 diaktifkan langsung melalui halaman reseller")
                }
                product.SellingPrice = total
        }
        discount := int64(0)
        var voucher *domain.Voucher
        if user != nil && user.IsReseller() && product.ProductType != "reseller_plan" {
                discount += s.ResellerDiscount(product.SellingPrice)
                total -= s.ResellerDiscount(product.SellingPrice)
                if total < 1 {
                        total = 1
                }
        }
        if code := strings.ToUpper(strings.TrimSpace(input.VoucherCode)); code != "" {
                resolved, voucherDiscount, err := s.ResolveVoucher(code, product.SellingPrice, userID)
                if err != nil {
                        return nil, nil, err
                }
                voucher = resolved
                discount += voucherDiscount
                total -= voucherDiscount
                if total < 1 {
                        total = 1
                }
        }
        if (product.ProductType != "reseller_plan" && total < int64(s.settings.Int("minimum_order", 10000))) || total > int64(s.settings.Int("maximum_order", 10000000)) {
                return nil, nil, fmt.Errorf("nominal pesanan di luar batas yang diizinkan")
        }
        customerData, err := validatedCustomerFields(product.RequiredFields, input.CustomerData)
        if err != nil {
                return nil, nil, err
        }
        if userID == "" {
                guestEmail := strings.ToLower(strings.TrimSpace(input.GuestEmail))
                if guestEmail == "" || len(guestEmail) > 120 || !strings.Contains(guestEmail, "@") {
                        return nil, nil, fmt.Errorf("email kontak wajib diisi untuk pesanan tanpa akun")
                }
                customerData["guest_email"] = guestEmail
                if phone := strings.TrimSpace(input.GuestPhone); phone != "" && len(phone) <= 32 {
                        customerData["guest_phone"] = phone
                }
        }
        encodedData, _ := json.Marshal(customerData)
        destination := ""
        for _, key := range []string{"user_id", "account_id", "customer_no", "target", "server", "zone"} {
                if value := customerData[key]; value != "" {
                        if destination != "" {
                                destination += "|"
                        }
                        destination += value
                }
        }
        now := s.now().UTC()
        expires := now.Add(24 * time.Hour)
        orderNumber := "MS-" + now.Format("20060102") + "-" + strings.ToUpper(uuid.NewString()[:8])
        order := &domain.Order{
                ID: uuid.NewString(), OrderNumber: orderNumber, UserID: userID, ProductID: product.ID,
                Quantity: 1, UnitPrice: product.SellingPrice, DiscountAmount: discount, VoucherCode: strings.ToUpper(strings.TrimSpace(input.VoucherCode)),
                Total:  total,
                Status: domain.OrderPendingPayment, PaymentStatus: domain.PaymentPending,
                CustomerData: string(encodedData), Destination: destination, IdempotencyKey: input.IdempotencyKey,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if input.PaymentMethod == PaymentMethodWallet && userID != "" {
                if user.Role != domain.RoleAdmin {
                        return nil, nil, fmt.Errorf("pembayaran saldo hanya untuk admin")
                }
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
        provider := "manual"
        if !s.localPaymentsEnabled() {
                provider = "kasera"
        }
        paymentRecord := &domain.Payment{
                ID: uuid.NewString(), OrderID: order.ID, Provider: provider, Amount: total,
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
        }
        s.orderEvent("order_created", order.ID)
        if s.localPaymentsEnabled() {
                return order, paymentRecord, nil
        }
        if err := s.EnsurePayment(ctx, order, paymentRecord); err != nil {
                log.Printf("[checkout] kasera invoice pending untuk %s: %v", order.OrderNumber, err)
        }
        return order, paymentRecord, nil
}
func (s *CommerceService) payOrderWithWallet(user *domain.User, order *domain.Order, pin string) error {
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
        if user.Role != domain.RoleAdmin {
                return nil, nil, fmt.Errorf("top up saldo hanya untuk admin")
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
        provider := "manual"
        if !s.localPaymentsEnabled() {
                provider = "kasera"
        }
        paymentRecord := &domain.Payment{
                ID: uuid.NewString(), OrderID: order.ID, Provider: provider, Amount: amount,
                Status: domain.PaymentPending, Currency: "IDR", LiveMode: &liveMode,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if err := s.repo.CreateTopupOrder(order, paymentRecord); err != nil {
                return nil, nil, err
        }
        _ = s.notify.Notify(user.ID, "topup_created", "Top up saldo dibuat", "Top up "+orderNumber+" menunggu pembayaran.")
        if s.localPaymentsEnabled() {
                return order, paymentRecord, nil
        }
        if err := s.EnsurePayment(ctx, order, paymentRecord); err != nil && !errors.Is(err, ErrPaymentDisabled) {
                return order, paymentRecord, err
        }
        return order, paymentRecord, nil
}
func validatedCustomerFields(raw string, values map[string]string) (map[string]string, error) {
        var fields []struct {
                Name     string `json:"name"`
                Label    string `json:"label"`
                Required bool   `json:"required"`
        }
        if raw == "" {
                if len(values) != 0 {
                        return nil, fmt.Errorf("field pelanggan tidak diizinkan")
                }
                return map[string]string{}, nil
        }
        if err := json.Unmarshal([]byte(raw), &fields); err != nil || len(fields) > 20 {
                return nil, fmt.Errorf("konfigurasi field produk tidak valid")
        }
        allowed := make(map[string]bool, len(fields))
        filtered := make(map[string]string, len(fields))
        for _, field := range fields {
                name := strings.ToLower(strings.TrimSpace(field.Name))
                lower := strings.ToLower(name)
                if name == "" || allowed[name] || strings.HasPrefix(name, "_") || strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") || strings.Contains(lower, "api_key") || strings.Contains(lower, "apikey") || strings.Contains(lower, "authorization") || strings.Contains(lower, "credential") {
                        return nil, fmt.Errorf("konfigurasi field produk tidak valid")
                }
                allowed[name] = true
                value := strings.TrimSpace(values[field.Name])
                if field.Name != name {
                        value = strings.TrimSpace(values[name])
                }
                if field.Required && value == "" {
                        label := field.Label
                        if label == "" {
                                label = field.Name
                        }
                        return nil, fmt.Errorf("%s wajib diisi", label)
                }
                if len(value) > 200 {
                        return nil, fmt.Errorf("%s terlalu panjang", field.Name)
                }
                if value != "" {
                        filtered[field.Name] = value
                }
        }
        for key := range values {
                if !allowed[strings.ToLower(strings.TrimSpace(key))] {
                        return nil, fmt.Errorf("field pelanggan tidak diizinkan")
                }
        }
        return filtered, nil
}
func validateCustomerFields(raw string, values map[string]string) error {
        _, err := validatedCustomerFields(raw, values)
        return err
}
func (s *CommerceService) EnsurePayment(ctx context.Context, order *domain.Order, paymentRecord *domain.Payment) error {
        if order == nil || paymentRecord == nil {
                return fmt.Errorf("data pesanan atau pembayaran tidak tersedia")
        }
        // Never create a gateway invoice for a free reseller plan. This is a
        // second-line invariant in addition to the direct activation flow.
        if order.ProductID == ResellerPlanProductID {
                currentPrice := int64(s.settings.Int("reseller_plan_price", 0))
                if currentPrice <= 0 || order.Total <= 0 {
                        return fmt.Errorf("paket reseller Rp0 harus diaktifkan langsung; invoice tidak dibuat")
                }
                if order.Total != currentPrice {
                        return fmt.Errorf("harga pesanan reseller berbeda dari konfigurasi terbaru; buat pesanan baru")
                }
        }
        // A terminal-but-unpaid invoice (expired/failed/cancelled) is retriable:
        // clear the stale reference so a fresh Kasera request is created with a
        // new idempotency key. Kasera returns the original request for a reused
        // key, so the retry key must differ from the first attempt.
        retried := false
        if paymentRecord.Status == domain.PaymentPaid || paymentRecord.InvoiceID != "" {
                if paymentRecord.Status == domain.PaymentExpired || paymentRecord.Status == domain.PaymentFailed || paymentRecord.Status == domain.PaymentCancelled {
                        // Retryable as long as the order itself is not final: an expired or
                        // failed payment window can be reopened with a fresh invoice, and a
                        // late payment.paid still wins (Kasera may confirm after expiry).
                        switch order.PaymentStatus {
                        case domain.PaymentPaid, domain.PaymentRefunded:
                                return nil
                        }
                        switch order.Status {
                        case domain.OrderCompleted, domain.OrderCancelled:
                                return nil
                        }
                        paymentRecord.InvoiceID = ""
                        paymentRecord.InvoiceURL = ""
                        paymentRecord.ProviderRef = ""
                        paymentRecord.Instructions = ""
                        paymentRecord.Status = domain.PaymentPending
                        retried = true
                } else {
                        return nil
                }
        }
        if s.localPaymentsEnabled() {
                return nil
        }
        if s.cfg.PaymentMode == "disabled" || s.gateway == nil || !s.gateway.Configured() {
                paymentRecord.Status = domain.PaymentDisabled
                paymentRecord.Instructions = "Payment gateway Kasera belum dikonfigurasi. Admin perlu menambahkan API key resmi."
                if err := s.repo.DisablePayment(order.ID); err != nil {
                        return err
                }
                return ErrPaymentDisabled
        }
        customerName, customerEmail := "Pelanggan", ""
        if order.UserID != "" {
                user, err := s.repo.FindUserByID(order.UserID)
                if err != nil {
                        return err
                }
                customerName, customerEmail = user.Name, user.Email
        } else {
                var guestData map[string]string
                _ = json.Unmarshal([]byte(order.CustomerData), &guestData)
                if email := strings.TrimSpace(guestData["guest_email"]); email != "" {
                        customerEmail = email
                }
                if phone := strings.TrimSpace(guestData["guest_phone"]); phone != "" {
                        customerName = "Pelanggan " + phone
                }
        }
        if customerEmail == "" {
                return fmt.Errorf("email pelanggan tidak tersedia untuk invoice")
        }
        product, err := s.repo.FindProductIncludingDeleted(order.ProductID)
        if err != nil {
                return err
        }
        now := s.now().UTC()
        returnURL := s.cfg.AppURL + "/orders/" + order.ID + "/payment"
        if parsed, parseErr := url.Parse(returnURL); parseErr != nil || parsed.Scheme != "https" {
                returnURL = ""
        }
        // First attempt reuses the order id as the idempotency key; every
        // retry appends a unique suffix so Kasera does not answer with the
        // original (already expired) payment request.
        idempotency := order.ID
        if retried {
                idempotency = fmt.Sprintf("%s-r%d", order.ID, now.Unix())
        }
        result, err := s.gateway.Create(ctx, payment.CreateRequest{
                Amount: order.Total, Description: "MOUNT STORE - " + product.Name,
                ExternalID: order.ID, MerchantRef: order.OrderNumber, CustomerName: customerName,
                CustomerEmail: customerEmail, ReturnURL: returnURL,
                ExpiresInMinutes: 60, DeliveryDate: now.Format("2006-01-02"), DeliveryTermsShown: true,
                IdempotencyKey: idempotency,
        })
        if err != nil {
                if errors.Is(err, kasera.ErrUnverifiedAccount) {
                        fallback := *paymentRecord
                        fallback.Provider = "manual"
                        fallback.Instructions = "Pembayaran memakai metode lokal (QRIS/e-wallet/bank). Pilih metode di halaman pembayaran lalu konfirmasi ke admin/CS."
                        fallback.UpdatedAt = now
                        if saveErr := s.repo.SaveCreatedPayment(&fallback); saveErr != nil {
                                return saveErr
                        }
                        _ = s.repo.CreateSystemLog(&domain.SystemLog{
                                ID: uuid.NewString(), Level: "error", Component: "payment",
                                Message: "kasera_unverified_fallback",
                                Detail: "Akun Kasera belum terverifikasi (429 unverified_count_cap). Pesanan " + order.OrderNumber +
                                        " dialihkan ke metode pembayaran lokal. Selesaikan verifikasi di dashboard Kasera untuk kembali ke checkout hosted.",
                                CreatedAt: now,
                        })
                        return nil
                }
                return err
        }
        if result.ID == "" || result.Amount != order.Total || result.Currency != "IDR" ||
                result.ExternalID != order.ID || result.MerchantRef != order.OrderNumber ||
                result.LiveMode == nil || paymentRecord.LiveMode == nil || *result.LiveMode != *paymentRecord.LiveMode {
                return fmt.Errorf("respons pembayaran tidak sesuai")
        }
        if result.CheckoutURL != "" {
                checkoutURL, parseErr := url.Parse(result.CheckoutURL)
                if parseErr != nil || checkoutURL.Host == "" || checkoutURL.User != nil || (checkoutURL.Scheme != "https" && checkoutURL.Scheme != "http") {
                        return fmt.Errorf("URL pembayaran tidak valid")
                }
        }
        paymentRecord.InvoiceID = result.ID
        paymentRecord.InvoiceURL = result.CheckoutURL
        paymentRecord.Instructions = truncate(result.Instructions, 2000)
        paymentRecord.ProviderRef = result.ID
        paymentRecord.ExpiresAt = kaseraTime(result.ExpiresAt, order.ExpiresAt)
        paymentRecord.ResponseRedacted = "invoice_created"
        paymentRecord.Status = domain.PaymentPending
        paymentRecord.UpdatedAt = now
        return s.repo.SaveCreatedPayment(paymentRecord)
}
func normalizePaymentStatus(status string) string {
        switch strings.ToLower(status) {
        case "succeeded":
                return domain.PaymentPaid
        case "expired":
                return domain.PaymentExpired
        case "failed":
                return domain.PaymentFailed
        case "canceled", "cancelled":
                return domain.PaymentCancelled
        default:
                return domain.PaymentPending
        }
}
func kaseraTime(value string, fallback *time.Time) *time.Time {
        if value == "" {
                return fallback
        }
        parsed, err := time.Parse(time.RFC3339, value)
        if err != nil {
                return fallback
        }
        return &parsed
}
func (s *CommerceService) HandleKaseraWebhook(ctx context.Context, raw []byte, signature string) error {
        if s.gateway == nil || !s.gateway.Configured() || s.cfg.KaseraWebhookSecret == "" {
                return fmt.Errorf("Kasera webhook belum dikonfigurasi")
        }
        event, err := verifyKasera(raw, signature, s.cfg.KaseraWebhookSecret, s.now())
        if err != nil {
                _ = s.repo.RecordRejectedWebhook("kasera", "invalid_signature_or_payload")
                return err
        }
        bodyHash := sha256.Sum256(raw)
        record := &domain.WebhookEvent{
                ID: uuid.NewString(), Provider: "kasera", EventID: event.ID,
                SignatureValid: true, BodyHash: hex.EncodeToString(bodyHash[:]), Status: "received",
                ReceivedAt: s.now().UTC(),
        }
        orderID, _, err := s.repo.ProcessWebhookEvent(record, func(tx *gorm.DB) (string, error) {
                return s.applyKaseraEvent(tx, event)
        })
        if err != nil {
                return err
        }
        if orderID != "" {
                s.notifyPayment(orderID)
                switch event.Type {
                case "payment.expired":
                        s.orderEvent("payment_expired", orderID)
                case "payment.failed":
                        s.orderEvent("payment_failed", orderID)
                }
        }
        return nil
}
func (s *CommerceService) applyKaseraEvent(tx *gorm.DB, event kasera.WebhookEvent) (string, error) {
        verification := repository.VerifiedKaseraPayment{
                InvoiceID: event.Data.PaymentRequestID, ExternalID: event.Data.ExternalID,
                MerchantRef: event.Data.MerchantRef, Amount: event.Data.Amount,
                Currency: event.Data.Currency, LiveMode: event.LiveMode,
        }
        switch event.Type {
        case "payment.paid":
                paid, err := time.Parse(time.RFC3339, event.Data.PaidAt)
                if err != nil || paid.IsZero() {
                        return "", fmt.Errorf("paid timestamp is required")
                }
                verification.Status = domain.PaymentPaid
                verification.PaidAt = &paid
        case "payment.expired":
                // Documented event: the request window closed unpaid. The order
                // stays payable — a later payment.paid still wins (and is
                // applied by ApplyKaseraPayment's paid branch).
                verification.Status = domain.PaymentExpired
        case "payment.failed":
                verification.Status = domain.PaymentFailed
        case "test.ping":
                return "", nil
        default:
                return "", fmt.Errorf("unsupported payment event")
        }
        orderID, _, err := s.repo.ApplyKaseraPayment(tx, verification)
        return orderID, err
}
func (s *CommerceService) notifyPayment(orderID string) {
        order, err := s.repo.FindOrder(orderID, "")
        if err != nil || order.PaymentStatus != domain.PaymentPaid {
                return
        }
        if order.UserID != "" {
                _ = s.notify.Notify(order.UserID, "payment_success", "Pembayaran berhasil", "Pembayaran "+order.OrderNumber+" sudah diverifikasi.")
        }
        s.orderEvent("payment_success", order.ID)
}

type digiflazzWebhook struct {
        Sed    string `json:"sed"`
        HookID string `json:"hook_id"`
        Data   struct {
                RefID        string `json:"ref_id"`
                CustomerNo   string `json:"customer_no"`
                BuyerSKUCode string `json:"buyer_sku_code"`
                Status       string `json:"status"`
                Message      string `json:"message"`
                RC           string `json:"rc"`
                Price        int64  `json:"price"`
                SerialNumber string `json:"sn"`
        } `json:"data"`
}

func (s *CommerceService) HandleDigiflazzWebhook(raw []byte, signature string) error {
        if !digiflazz.VerifyWebhook(raw, signature, s.cfg.DigiflazzWebhookSecret) {
                _ = s.repo.RecordRejectedWebhook("digiflazz", "invalid_signature")
                return ErrWebhookSignature
        }
        var event digiflazzWebhook
        if err := json.Unmarshal(raw, &event); err != nil {
                _ = s.repo.RecordRejectedWebhook("digiflazz", "invalid_payload")
                return ErrWebhookPayload
        }
        if event.Data.RefID == "" && event.Sed != "" && event.HookID != "" {
                return nil
        }
        if event.Data.RefID == "" || event.Data.Status == "" || event.Data.RC == "" {
                _ = s.repo.RecordRejectedWebhook("digiflazz", "invalid_payload")
                return ErrWebhookPayload
        }
        bodyHash := sha256.Sum256(raw)
        record := &domain.WebhookEvent{
                ID: uuid.NewString(), Provider: "digiflazz", EventID: hex.EncodeToString(bodyHash[:]),
                SignatureValid: true, BodyHash: hex.EncodeToString(bodyHash[:]), Status: "received", ReceivedAt: s.now().UTC(),
        }
        orderID, _, err := s.repo.ProcessWebhookEvent(record, func(tx *gorm.DB) (string, error) {
                return s.applyDigiflazzEvent(tx, event)
        })
        if err != nil {
                return err
        }
        if orderID != "" {
                s.notifyOrder(orderID)
        }
        return nil
}
func (s *CommerceService) applyDigiflazzEvent(tx *gorm.DB, event digiflazzWebhook) (string, error) {
        var order domain.Order
        if err := tx.Where("order_number = ?", event.Data.RefID).First(&order).Error; err != nil {
                return "", err
        }
        if order.AssignedSupplier == nil {
                return "", fmt.Errorf("pesanan supplier tidak ditemukan")
        }
        var supplierRecord domain.Supplier
        if err := tx.Where("id = ?", *order.AssignedSupplier).First(&supplierRecord).Error; err != nil || supplierRecord.Code != "digiflazz" {
                return "", fmt.Errorf("pesanan supplier tidak ditemukan")
        }
        if order.PaymentStatus != domain.PaymentPaid || order.SupplierAttemptID == "" {
                return "", fmt.Errorf("pesanan supplier tidak ditemukan")
        }
        var product domain.Product
        if err := tx.Where("id = ?", order.ProductID).First(&product).Error; err != nil {
                return "", err
        }
        if event.Data.BuyerSKUCode != product.SupplierSKU || event.Data.CustomerNo != order.Destination || event.Data.Price != product.CapitalPrice {
                return "", repository.ErrPaymentCorrelation
        }
        status := supplier.NormalizeStatus(event.Data.Status, event.Data.RC)
        next := s.now().Add(time.Minute)
        var nextCheck *time.Time
        if status == "pending" || status == "unknown" {
                nextCheck = &next
        }
        updated, changed, err := s.repo.ApplySupplierResultTx(tx, order.ID, order.SupplierAttemptID, order.Version, status, "", event.Data.SerialNumber, event.Data.Message, nextCheck, s.now().UTC())
        if err != nil || !changed {
                return "", err
        }
        return updated.ID, nil
}
func (s *CommerceService) notifyOrder(orderID string) {
        order, err := s.repo.FindOrder(orderID, "")
        if err != nil || order.UserID == "" {
                return
        }
        switch order.Status {
        case domain.OrderCompleted:
                _ = s.notify.Notify(order.UserID, "order_success", "Pesanan selesai", "Pesanan "+order.OrderNumber+" berhasil diproses.")
                s.orderEvent("order_success", order.ID)
        case domain.OrderFailed:
                _ = s.notify.Notify(order.UserID, "order_failed", "Pesanan gagal", "Pesanan "+order.OrderNumber+" gagal dan masuk proses tinjauan pengembalian dana.")
                s.orderEvent("order_failed", order.ID)
        }
}
func (s *CommerceService) ProcessOrder(ctx context.Context, orderID string) error {
        order, err := s.repo.FindOrder(orderID, "")
        if err != nil {
                return err
        }
        if order.PaymentStatus != domain.PaymentPaid || order.Status == domain.OrderCompleted || order.Status == domain.OrderFailed || order.Status == domain.OrderCancelled {
                return nil
        }
        product, err := s.repo.FindProductIncludingDeleted(order.ProductID)
        if err != nil {
                return err
        }
        if product.ProductType == "wallet_topup" {
                return s.completeWalletTopup(order)
        }
        if product.ProductType == "reseller_plan" {
                return s.completeResellerPlan(order)
        }
        if isJokiProduct(product) {
                return s.handleJokiOrder(order, product)
        }
        adapter, supplierRecord, err := s.adapterForOrder(order, product)
        if err != nil {
                return err
        }
        now := s.now().UTC()
        claimedAttempt := false
        if order.SupplierAttemptID == "" {
                attemptID := uuid.NewString()
                claimed, err := s.repo.ClaimSupplierOrder(order.ID, order.Version, supplierRecord.ID, attemptID, order.OrderNumber, now)
                if err != nil {
                        return err
                }
                if !claimed {
                        order, err = s.repo.FindOrder(orderID, "")
                        if err != nil {
                                return err
                        }
                        if order.PaymentStatus != domain.PaymentPaid || order.Status == domain.OrderCompleted || order.Status == domain.OrderFailed || order.Status == domain.OrderCancelled {
                                return nil
                        }
                        if order.SupplierAttemptID == "" {
                                return repository.ErrStaleOrder
                        }
                } else {
                        claimedAttempt = true
                        order.AssignedSupplier = &supplierRecord.ID
                        order.SupplierAttemptID = attemptID
                        order.SupplierReference = order.OrderNumber
                        order.SupplierStatus = "submitting"
                        order.Status = domain.OrderProcessing
                        order.Version++
                }
                adapter, supplierRecord, err = s.adapterForOrder(order, product)
                if err != nil {
                        return err
                }
        }
        var customerData map[string]string
        _ = json.Unmarshal([]byte(order.CustomerData), &customerData)
        contact := ""
        for _, key := range []string{"phone", "contact", "kontak", "whatsapp", "wa"} {
                if value := strings.TrimSpace(customerData[key]); value != "" {
                        contact = value
                        break
                }
        }
        callbackURL := ""
        if supplierRecord.Code == "digiflazz" {
                callbackURL = s.cfg.AppURL + "/webhooks/digiflazz"
        }
        request := supplier.TransactionRequest{
                OrderID: order.ID, SKU: product.SupplierSKU, CustomerNo: order.Destination, Contact: contact,
                ReferenceID: order.OrderNumber, MaxPrice: product.CapitalPrice, CallbackURL: callbackURL,
        }
        checking := order.SupplierTransactionID != "" && adapter.CanCheckStatus()
        if checking {
                request.OrderID = order.SupplierTransactionID
        }
        if order.SupplierAttemptID != "" && !claimedAttempt && !checking && order.SupplierStatus != "" {
                if order.SupplierStatus != "submitting" {
                        s.enqueueOrderAfter(order.ID, time.Minute)
                }
                return nil
        }
        start := time.Now()
        var result supplier.TransactionResult
        var callErr error
        if checking {
                result, callErr = adapter.CheckTransactionStatus(ctx, request)
        } else if order.SupplierStatus == "submitting" {
                result, callErr = adapter.CreateTransaction(ctx, request)
        } else {
                return nil
        }
        action := "create"
        if checking {
                action = "status"
        }
        s.logSupplier(order, supplierRecord.ID, action, result, callErr, time.Since(start))
        if callErr != nil || result.Status == "" || result.Status == "unknown" {
                next := s.now().Add(time.Minute)
                _, _, applyErr := s.repo.ApplySupplierResult(order.ID, order.SupplierAttemptID, order.Version, "unknown", result.TransactionID, result.SerialNumber, "Status supplier belum pasti; tidak melakukan transaksi ulang.", &next, s.now().UTC())
                if applyErr != nil {
                        return applyErr
                }
                if callErr != nil {
                        return callErr
                }
                return nil
        }
        if err := s.validateSupplierResult(order, product, result, checking); err != nil {
                next := s.now().Add(time.Minute)
                _, _, applyErr := s.repo.ApplySupplierResult(order.ID, order.SupplierAttemptID, order.Version, "unknown", result.TransactionID, result.SerialNumber, "Respons supplier tidak sesuai; perlu tinjauan.", &next, s.now().UTC())
                if applyErr != nil {
                        return applyErr
                }
                return err
        }
        var nextCheck *time.Time
        if result.Status == "pending" || result.Status == "unknown" {
                next := s.now().Add(time.Minute)
                nextCheck = &next
        }
        updated, changed, err := s.repo.ApplySupplierResult(order.ID, order.SupplierAttemptID, order.Version, result.Status, result.TransactionID, result.SerialNumber, result.Message, nextCheck, s.now().UTC())
        if err != nil {
                return err
        }
        if !changed {
                return nil
        }
        s.notifyOrder(updated.ID)
        if nextCheck != nil {
                s.enqueueOrderAfter(order.ID, time.Minute)
        }
        return nil
}
func (s *CommerceService) validateSupplierResult(order *domain.Order, product *domain.Product, result supplier.TransactionResult, checking bool) error {
        if result.ReferenceID != "" && result.ReferenceID != order.OrderNumber {
                return fmt.Errorf("referensi supplier tidak sesuai")
        }
        if result.CustomerNo != "" && result.CustomerNo != order.Destination {
                return fmt.Errorf("tujuan supplier tidak sesuai")
        }
        if result.SupplierCode != "" && result.SupplierCode != product.SupplierSKU {
                return fmt.Errorf("SKU supplier tidak sesuai")
        }
        if checking && result.TransactionID != order.SupplierTransactionID {
                return fmt.Errorf("transaksi supplier tidak sesuai")
        }
        if result.Price != 0 && result.Price != product.CapitalPrice {
                return fmt.Errorf("harga supplier tidak sesuai")
        }
        switch result.Status {
        case "success", "pending", "failed", "refunded", "cancelled", "unknown":
                return nil
        default:
                return fmt.Errorf("status supplier tidak dikenali")
        }
}
func (s *CommerceService) adapterForOrder(order *domain.Order, product *domain.Product) (supplier.Adapter, *domain.Supplier, error) {
        if order.AssignedSupplier != nil && *order.AssignedSupplier != "" {
                record, err := s.repo.FindSupplier(*order.AssignedSupplier)
                if err != nil {
                        return nil, nil, err
                }
                adapter := s.suppliers[record.Code]
                if adapter == nil || !adapter.Configured() || !record.Enabled {
                        return nil, nil, ErrSupplierUnavailable
                }
                return adapter, record, nil
        }
        record, adapter, err := s.selectSupplier(product)
        if err != nil {
                return nil, nil, err
        }
        return adapter, record, nil
}
func (s *CommerceService) selectSupplier(product *domain.Product) (*domain.Supplier, supplier.Adapter, error) {
        suppliers, err := s.repo.ListSuppliers()
        if err != nil {
                return nil, nil, err
        }
        for _, item := range suppliers {
                if !item.Enabled || product.SupplierSKU == "" {
                        continue
                }
                adapter := s.suppliers[item.Code]
                if adapter == nil || !adapter.Configured() {
                        continue
                }
                if product.SupplierID != nil && *product.SupplierID == item.ID {
                        return &item, adapter, nil
                }
        }
        for _, item := range suppliers {
                if !item.Enabled || product.SupplierSKU == "" {
                        continue
                }
                adapter := s.suppliers[item.Code]
                if adapter != nil && adapter.Configured() {
                        return &item, adapter, nil
                }
        }
        return nil, nil, ErrSupplierUnavailable
}
func (s *CommerceService) logSupplier(order *domain.Order, supplierID, action string, result supplier.TransactionResult, err error, duration time.Duration) {
        status := result.Status
        if status == "" {
                status = "unknown"
        }
        errorText := ""
        if err != nil {
                errorText = "supplier_request_failed"
        }
        _ = s.repo.CreateSupplierLog(&domain.SupplierTransactionLog{
                ID: uuid.NewString(), OrderID: order.ID, SupplierID: supplierID, Action: action,
                Status: status, RequestSummary: "sku=" + truncate(result.SupplierCode, 80),
                ResponseSummary: "status=" + status + "; rc=" + truncate(result.Code, 40), Error: errorText,
                DurationMS: duration.Milliseconds(), CreatedAt: s.now().UTC(),
        })
}
func truncate(value string, limit int) string {
        if limit <= 0 {
                return ""
        }
        runes := []rune(value)
        if len(runes) > limit {
                return string(runes[:limit])
        }
        return value
}
func (s *CommerceService) enqueueOrder(orderID string) {
        s.enqueueOrderAfter(orderID, 0)
}
func (s *CommerceService) enqueueOrderAfter(orderID string, delay time.Duration) {
        now := s.now().UTC()
        _ = s.repo.EnqueueJob(&domain.BackgroundJob{
                ID: uuid.NewString(), Type: "order.process", Payload: orderJobPayload(orderID), Status: "pending",
                MaxAttempts: 8,
                AvailableAt: now.Add(delay), CreatedAt: now, UpdatedAt: now,
        })
}
func orderJobPayload(orderID string) string {
        payload, _ := json.Marshal(map[string]string{"order_id": orderID})
        return string(payload)
}
func (s *CommerceService) supplierByID(id string) (*domain.Supplier, supplier.Adapter, error) {
        record, err := s.repo.FindSupplier(id)
        if err != nil {
                return nil, nil, err
        }
        adapter := s.suppliers[record.Code]
        if adapter == nil || !adapter.Configured() {
                return record, nil, ErrNotConfiguredForSupplier
        }
        return record, adapter, nil
}
func (s *CommerceService) SyncSupplier(ctx context.Context, supplierID string) error {
        record, adapter, err := s.supplierByID(supplierID)
        if err != nil {
                if errors.Is(err, ErrNotConfiguredForSupplier) && record != nil {
                        start := time.Now()
                        end := time.Now().UTC()
                        _ = s.repo.CreateSyncLog(&domain.SupplierSyncLog{
                                ID: uuid.NewString(), SupplierID: supplierID, Status: "skipped",
                                Error: "supplier_not_configured", StartedAt: start, FinishedAt: &end,
                                DurationMS: time.Since(start).Milliseconds(),
                        })
                        record.Status = "unconfigured"
                        record.LastError = "supplier belum dikonfigurasi"
                        _ = s.repo.SaveSupplier(record)
                        return nil
                }
                return err
        }
        start := time.Now()
        log := &domain.SupplierSyncLog{ID: uuid.NewString(), SupplierID: supplierID, Status: "success", StartedAt: start}
        products, err := adapter.GetProducts(ctx, "prepaid")
        if err != nil {
                log.Status = "failed"
                log.Error = "supplier_sync_failed"
                end := time.Now().UTC()
                log.FinishedAt = &end
                log.DurationMS = time.Since(start).Milliseconds()
                _ = s.repo.CreateSyncLog(log)
                record.Status = "error"
                record.LastError = "supplier_sync_failed"
                _ = s.repo.SaveSupplier(record)
                return err
        }
        if len(products) == 0 {
                log.Status = "failed"
                log.Error = "supplier_catalog_empty"
                end := time.Now().UTC()
                log.FinishedAt = &end
                log.DurationMS = time.Since(start).Milliseconds()
                _ = s.repo.CreateSyncLog(log)
                record.Status = "error"
                record.LastError = "supplier_catalog_empty"
                _ = s.repo.SaveSupplier(record)
                return fmt.Errorf("katalog supplier kosong")
        }
        markup := s.settings.Int("markup_percent", 15)
        if markup < 0 || markup > 1000 {
                markup = 15
        }
        categoryIDs := make(map[string]string)
        inputs := make([]repository.ProductUpsert, 0, len(products))
        seenSKUs := make(map[string]struct{}, len(products))
        failed := 0
        for _, item := range products {
                sku := strings.TrimSpace(item.SKU)
                if sku == "" || item.Price <= 0 {
                        failed++
                        continue
                }
                if _, exists := seenSKUs[sku]; exists {
                        failed++
                        continue
                }
                seenSKUs[sku] = struct{}{}
                categoryName := strings.TrimSpace(item.Category)
                if categoryName == "" {
                        categoryName = "Lainnya"
                }
                categoryName = shortenText(categoryName, 100)
                categorySlug := slugify(categoryName)
                if categorySlug == "" {
                        categorySlug = "kategori"
                }
                categoryID, ok := categoryIDs[categorySlug]
                if !ok {
                        category, findErr := s.repo.FindCategoryBySlug(categorySlug)
                        if findErr == nil {
                                if category.DeletedAt.Valid {
                                        return fmt.Errorf("kategori supplier %s telah dihapus", categoryName)
                                }
                                categoryID = category.ID
                        } else if errors.Is(findErr, gorm.ErrRecordNotFound) {
                                now := s.now().UTC()
                                category = &domain.Category{
                                        ID: uuid.NewString(), Name: categoryName, Slug: categorySlug,
                                        Description: "Kategori produk digital", Active: true,
                                        CreatedAt: now, UpdatedAt: now,
                                }
                                if saveErr := s.repo.SaveCategory(category); saveErr != nil {
                                        return saveErr
                                }
                                categoryID = category.ID
                        } else {
                                return findErr
                        }
                        categoryIDs[categorySlug] = categoryID
                }
                code := supplierCatalogCode(supplierID, sku)
                existing, findErr := s.repo.FindProductByCodeIncludingDeleted(code)
                if findErr != nil && !errors.Is(findErr, gorm.ErrRecordNotFound) {
                        return findErr
                }
                if errors.Is(findErr, gorm.ErrRecordNotFound) {
                        mapped, mapErr := s.repo.FindProductBySupplierSKU(supplierID, sku)
                        if mapErr == nil {
                                existing = mapped
                        } else if !errors.Is(mapErr, gorm.ErrRecordNotFound) {
                                return mapErr
                        }
                }
                requiredFields := `[{"name":"user_id","label":"ID Pelanggan","required":true}]`
                fieldHaystack := strings.ToLower(item.Brand + " " + item.Name + " " + item.Category)
                switch {
                case strings.Contains(fieldHaystack, "mobile legends") || strings.Contains(fieldHaystack, "mlbb"):
                        requiredFields = `[{"name":"user_id","label":"User ID","type":"number","required":true,"placeholder":"12345678"},{"name":"zone_id","label":"Zone ID","type":"number","required":true,"placeholder":"1234"}]`
                case strings.Contains(fieldHaystack, "free fire"):
                        requiredFields = `[{"name":"user_id","label":"User ID","type":"number","required":true,"placeholder":"123456789"}]`
                case strings.Contains(fieldHaystack, "roblox"):
                        requiredFields = `[{"name":"username","label":"Username","type":"text","required":true,"placeholder":"username kamu"}]`
                case strings.Contains(fieldHaystack, "honor of kings") || strings.Contains(fieldHaystack, "genshin") || strings.Contains(fieldHaystack, "valorant"):
                        requiredFields = `[{"name":"user_id","label":"User ID","type":"number","required":true,"placeholder":"123456789"}]`
                }
                imageURL := ""
                featured := false
                popular := false
                if existing != nil && existing.ID != "" {
                        if existing.DeletedAt.Valid {
                                failed++
                                continue
                        }
                        if existing.SupplierID != nil && *existing.SupplierID != supplierID {
                                failed++
                                continue
                        }
                        if existing.SupplierID != nil && existing.SupplierSKU != sku {
                                failed++
                                continue
                        }
                        if existing.RequiredFields != "" {
                                requiredFields = existing.RequiredFields
                        }
                        imageURL = existing.ImageURL
                        featured = existing.Featured
                        popular = existing.Popular
                }
                description := strings.TrimSpace(item.Description)
                if description == "" {
                        parts := make([]string, 0, 2)
                        if brand := strings.TrimSpace(item.Brand); brand != "" {
                                parts = append(parts, brand)
                        }
                        if productType := strings.TrimSpace(item.Type); productType != "" {
                                parts = append(parts, productType)
                        }
                        description = strings.Join(parts, " · ")
                }
                status := "inactive"
                if item.Available {
                        status = "active"
                }
                name := strings.TrimSpace(item.Name)
                if name == "" {
                        name = "Produk Digital"
                }
                stock := item.Stock
                unlimitedStock := item.UnlimitedStock
                if !item.StockKnown {
                        if existing != nil && existing.ID != "" {
                                stock = existing.Stock
                                unlimitedStock = existing.UnlimitedStock
                        } else {
                                failed++
                        }
                }
                if stock < 0 {
                        stock = 0
                }
                inputs = append(inputs, repository.ProductUpsert{
                        Code: code, Name: shortenText(name, 180), Slug: supplierCatalogSlug(name, code),
                        CategoryID: categoryID, Description: description, ImageURL: imageURL,
                        Brand: shortenText(strings.TrimSpace(item.Brand), 100), SupplierType: shortenText(strings.TrimSpace(item.Type), 100), ProductType: "prepaid",
                        SupplierID: supplierID, SupplierSKU: sku, CapitalPrice: item.Price,
                        SellingPrice: catalogSellingPrice(item.Price, markup), Stock: stock, UnlimitedStock: unlimitedStock,
                        Status: status, Visible: item.Available && (unlimitedStock || stock > 0), Featured: featured, Popular: popular,
                        RequiredFields: requiredFields,
                })
        }
        if len(inputs) == 0 {
                log.Status = "failed"
                log.Error = "supplier_catalog_no_valid_products"
                log.Records = len(products)
                log.Failed = failed
                end := time.Now().UTC()
                log.FinishedAt = &end
                log.DurationMS = time.Since(start).Milliseconds()
                _ = s.repo.CreateSyncLog(log)
                record.Status = "error"
                record.LastError = "supplier_catalog_no_valid_products"
                _ = s.repo.SaveSupplier(record)
                return fmt.Errorf("tidak ada produk supplier yang valid")
        }
        _, err = s.repo.ImportSupplierProducts(supplierID, inputs)
        end := time.Now().UTC()
        log.Records = len(products)
        log.Failed = failed
        log.FinishedAt = &end
        log.DurationMS = time.Since(start).Milliseconds()
        if err != nil {
                log.Status = "failed"
                log.Failed = len(inputs)
                log.Error = "supplier_catalog_write_failed"
                _ = s.repo.CreateSyncLog(log)
                record.Status = "error"
                record.LastError = "supplier_catalog_write_failed"
                _ = s.repo.SaveSupplier(record)
                return err
        }
        if failed > 0 {
                log.Status = "partial"
        }
        _ = s.repo.CreateSyncLog(log)
        record.LastSyncAt = &end
        record.Status = "connected"
        record.LastError = ""
        if err := s.repo.SaveSupplier(record); err != nil {
                return err
        }
        return nil
}
func supplierCatalogCode(supplierID, sku string) string {
        sum := sha256.Sum256([]byte(supplierID + "\x00" + sku))
        return "MS-" + strings.ToUpper(hex.EncodeToString(sum[:])[:16])
}
func supplierCatalogSlug(name, code string) string {
        slug := slugify(name + "-" + code)
        if slug == "" {
                slug = slugify(code)
        }
        if len([]rune(slug)) <= 200 {
                return slug
        }
        sum := sha256.Sum256([]byte(code))
        return shortenText(slug, 191) + "-" + hex.EncodeToString(sum[:])[:8]
}
func catalogSellingPrice(cost int64, markup int) int64 {
        if cost <= 0 {
                return 0
        }
        return cost + (cost*int64(markup)+99)/100
}
func shortenText(value string, max int) string {
        runes := []rune(value)
        if len(runes) <= max {
                return value
        }
        return string(runes[:max])
}
func (s *CommerceService) TestSupplier(ctx context.Context, supplierID string) (supplier.Health, error) {
        record, adapter, err := s.supplierByID(supplierID)
        if err != nil {
                return supplier.Health{}, err
        }
        health, err := adapter.HealthCheck(ctx)
        now := s.now().UTC()
        record.LastCheckAt = &now
        record.Balance = health.Balance
        if err != nil {
                record.Status = "error"
                record.LastError = "supplier_health_check_failed"
        } else {
                record.Status = "connected"
                record.LastError = ""
        }
        _ = s.repo.SaveSupplier(record)
        return health, err
}
func (s *CommerceService) ReconcilePayments(ctx context.Context) error {
        if s.gateway == nil || !s.gateway.Configured() {
                return ErrPaymentDisabled
        }
        payments, err := s.repo.PendingPayments(100)
        if err != nil {
                return err
        }
        for i := range payments {
                result, err := s.gateway.Status(ctx, payments[i].InvoiceID)
                if err != nil {
                        continue
                }
                if result.ID != payments[i].InvoiceID || result.Amount != payments[i].Amount ||
                        result.Currency != payments[i].Currency || result.ExternalID == "" || result.MerchantRef == "" ||
                        result.LiveMode == nil || payments[i].LiveMode == nil || *result.LiveMode != *payments[i].LiveMode {
                        continue
                }
                order, findErr := s.repo.FindOrder(payments[i].OrderID, "")
                if findErr != nil {
                        continue
                }
                if result.ExternalID != order.ID || result.MerchantRef != order.OrderNumber {
                        continue
                }
                status := normalizePaymentStatus(result.Status)
                verification := repository.VerifiedKaseraPayment{
                        InvoiceID: result.ID, ExternalID: result.ExternalID, MerchantRef: result.MerchantRef,
                        Amount: result.Amount, Currency: result.Currency, LiveMode: result.LiveMode, Status: status,
                }
                if status == domain.PaymentPaid {
                        paid, parseErr := time.Parse(time.RFC3339, result.PaidAt)
                        if parseErr != nil || paid.IsZero() {
                                continue
                        }
                        verification.PaidAt = &paid
                }
                orderID, changed, err := s.repo.ApplyKaseraPayment(nil, verification)
                if err == nil && changed && orderID != "" {
                        s.notifyPayment(orderID)
                }
                select {
                case <-ctx.Done():
                        return ctx.Err()
                case <-time.After(1100 * time.Millisecond):
                }
        }
        return nil
}
func (s *CommerceService) completeWalletTopup(order *domain.Order) error {
        credited, err := s.repo.CompleteWalletTopup(order.ID, order.UserID, order.Total, order.OrderNumber)
        if err != nil {
                return err
        }
        if credited {
                _ = s.notify.Notify(order.UserID, "topup_success", "Saldo bertambah", "Top up "+order.OrderNumber+" berhasil masuk ke saldo akunmu.")
                s.orderEvent("topup_success", order.ID)
        }
        return nil
}
func isJokiProduct(product *domain.Product) bool {
        if product == nil {
                return false
        }
        haystack := strings.ToLower(product.Brand + " " + product.BrandSlug + " " + product.Name)
        return strings.Contains(haystack, "joki")
}

var jokiFieldLabels = map[string]string{
        "id":          "Data Akun",
        "other_id":    "Password",
        "more_id":     "Login Via",
        "user_id":     "User ID",
        "zone_id":     "Zone ID",
        "guest_email": "Email",
        "guest_phone": "No. HP",
        "phone":       "No. HP",
        "whatsapp":    "WhatsApp",
        "wa":          "WhatsApp",
}

func (s *CommerceService) handleJokiOrder(order *domain.Order, product *domain.Product) error {
        marked, err := s.repo.MarkJokiOrderProcessing(order.ID)
        if err != nil {
                return err
        }
        if !marked {
                return nil
        }
        s.notifyJokiAdmins(order, product)
        if order.UserID != "" {
                _ = s.notify.Notify(order.UserID, "order_processing", "Pesanan joki diterima",
                        "Pesanan "+order.OrderNumber+" ("+product.Brand+") sudah dibayar dan masuk antrean tim joki. Kamu akan dinotifikasi saat selesai.")
        }
        s.orderEvent("order_processing", order.ID)
        return nil
}
func (s *CommerceService) notifyJokiAdmins(order *domain.Order, product *domain.Product) {
        var adminIDs []string
        if err := s.repo.DB.Model(&domain.User{}).Where("role = ?", "admin").Pluck("id", &adminIDs).Error; err != nil {
                return
        }
        if len(adminIDs) == 0 {
                return
        }
        var data map[string]string
        _ = json.Unmarshal([]byte(order.CustomerData), &data)
        var parts []string
        for _, key := range []string{"id", "other_id", "more_id", "user_id", "zone_id", "phone", "whatsapp", "wa", "guest_email", "guest_phone"} {
                if value := strings.TrimSpace(data[key]); value != "" {
                        label := jokiFieldLabels[key]
                        if label == "" {
                                label = key
                        }
                        parts = append(parts, label+": "+truncate(value, 60))
                }
        }
        message := "Pesanan joki " + order.OrderNumber + " — " + product.Name + ". " + strings.Join(parts, " | ")
        for _, adminID := range adminIDs {
                _ = s.notify.Notify(adminID, "joki_order", "Pesanan Joki Baru", message)
        }
}
func (s *CommerceService) CompleteJokiOrder(orderID string) (bool, error) {
        return s.repo.MarkOrderCompleted(orderID, "manual-joki", "joki")
}
func (s *CommerceService) completeResellerPlan(order *domain.Order) error {
        days := s.settings.Int("reseller_plan_days", 30)
        if days <= 0 {
                days = 30
        }
        activated, err := s.repo.CompleteResellerPlan(order, days)
        if err != nil {
                return err
        }
        if activated {
                _ = s.notify.Notify(order.UserID, "reseller_active", "Reseller aktif", "Paket reseller "+order.OrderNumber+" berhasil diaktivasi. Harga khusus reseller siap dipakai.")
        }
        return nil
}
func (s *CommerceService) ConfirmManualPayment(orderID string) (string, error) {
        orderIDOut, changed, err := s.repo.ApplyManualPayment(orderID, domain.PaymentPaid)
        if err != nil {
                return "", err
        }
        if changed && orderIDOut != "" {
                s.notifyPayment(orderIDOut)
        }
        return orderIDOut, nil
}
func (s *CommerceService) CancelManualOrder(orderID string) (string, error) {
        orderIDOut, changed, err := s.repo.ApplyManualPayment(orderID, domain.PaymentCancelled)
        if err != nil {
                return "", err
        }
        if changed && orderIDOut != "" {
                s.orderEvent("order_cancelled", orderIDOut)
        }
        return orderIDOut, nil
}
