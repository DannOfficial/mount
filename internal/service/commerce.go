package service

import (
        "context"
        "crypto/hmac"
        "crypto/rand"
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
        "mountstore/internal/payment/casaku"
        "mountstore/internal/payment/dongtube"
        "mountstore/internal/payment/qrisgateway"
        "mountstore/internal/payment/qrisv2"
        "mountstore/internal/payout/hotelmurah"
        "mountstore/internal/repository"
        "mountstore/internal/security"
        "mountstore/internal/supplier"
        "mountstore/internal/supplier/digiflazz"
        "strings"
        "time"
)

var ErrPaymentDisabled = errors.New("payment gateway is not configured")
var ErrSupplierUnavailable = errors.New("no configured supplier is available")
var ErrNotConfiguredForSupplier = errors.New("supplier belum dikonfigurasi")

type OrderEventNotifier interface {
        OrderEvent(event, orderID string)
}

// FanoutNotifier meneruskan event order ke beberapa target sekaligus:
// bridge WhatsApp, manager Telegram, dan saluran notifikasi lainnya.
type FanoutNotifier struct {
        WhatsApp OrderEventNotifier
        Telegram OrderEventNotifier
        Extra    []OrderEventNotifier
}

func (f FanoutNotifier) OrderEvent(event, orderID string) {
        if f.WhatsApp != nil {
                f.WhatsApp.OrderEvent(event, orderID)
        }
        if f.Telegram != nil {
                f.Telegram.OrderEvent(event, orderID)
        }
        for _, notifier := range f.Extra {
                if notifier != nil {
                        notifier.OrderEvent(event, orderID)
                }
        }
}

type CommerceService struct {
        repo       *repository.Repository
        cfg        *config.Config
        settings   *SettingsService
        notify     *NotificationService
        hub        *Hub
        suppliers  map[string]supplier.Adapter
        now        func() time.Time
        waNotifier OrderEventNotifier
        payout     *hotelmurah.Client
}

func NewCommerceService(repo *repository.Repository, cfg *config.Config, settings *SettingsService, notify *NotificationService, suppliers map[string]supplier.Adapter) *CommerceService {
        return &CommerceService{repo: repo, cfg: cfg, settings: settings, notify: notify, hub: nil, suppliers: suppliers, now: time.Now}
}

func (s *CommerceService) payoutClient() *hotelmurah.Client {
        if s.payout == nil {
                s.payout = hotelmurah.New(s.settings.String("hotelmurah_base_url", "https://www.hotelmurah.com/pulsa"), s.settings.String("hotelmurah_session", ""))
        }
        return s.payout
}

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

func OrderTopic(orderID string) string { return "order:" + orderID }

const AdminTopic = "admin"

type CheckoutInput struct {
        ProductID      string
        CustomerData   map[string]string
        IdempotencyKey string
        Confirmed      bool
        GuestEmail     string
        GuestPhone     string
        ContactName    string
        ContactChannel string
        ContactConsent bool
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

const (
        QRISProvider          = "qris"
        QRISUniqueMin          = 1
        QRISUniqueMax          = 999
)

func (s *CommerceService) qrisEnabled() bool {
        return strings.TrimSpace(s.settings.String("qris_v2_string", "")) != ""
}

func (s *CommerceService) qrisUniqueAmount() bool {
        return s.settings.Bool("qris_unique_amount", true)
}

func (s *CommerceService) QRISMerchantName() string {
        if name := strings.TrimSpace(s.settings.String("qris_v2_merchant_name", "")); name != "" {
                return name
        }
        if base := strings.TrimSpace(s.settings.String("qris_v2_string", "")); base != "" {
                if name, _ := qrisv2.MerchantName(base); name != "" {
                        return name
                }
        }
        return "MOUNT STORE"
}

type QRISStatus struct {
        Configured   bool
        MerchantName string
        UniqueAmount bool
        WebhookURL   string
}

func (s *CommerceService) QRISGatewayStatus() QRISStatus {
        return QRISStatus{
                Configured:   s.qrisEnabled(),
                MerchantName: s.QRISMerchantName(),
                UniqueAmount: s.qrisUniqueAmount(),
                WebhookURL:   strings.TrimSuffix(s.cfg.AppURL, "/") + "/webhooks/qris",
        }
}

func (s *CommerceService) qrisAmountFor(order *domain.Order) int64 {
        amount := order.Total
        if s.qrisUniqueAmount() {
                if suffix := qrisUniqueSuffix(order.ID); suffix >= QRISUniqueMin && suffix <= QRISUniqueMax {
                        base := amount - amount%1000
                        return base + suffix
                }
        }
        return amount
}

func qrisUniqueSuffix(orderID string) int64 {
        sum := sha256.Sum256([]byte("qris-suffix:" + orderID))
                value := int64(0)
                for _, b := range sum[:4] {
                        value = (value << 8) | int64(b)
                }
                return QRISUniqueMin + value%(QRISUniqueMax-QRISUniqueMin+1)
}

func (s *CommerceService) ensureQRISPayment(order *domain.Order, paymentRecord *domain.Payment) error {
        if order == nil || paymentRecord == nil {
                return fmt.Errorf("data pesanan atau pembayaran tidak tersedia")
        }
        base := strings.TrimSpace(s.settings.String("qris_v2_string", ""))
        if base == "" && !casaku.ConfigFromSettings(s.settings).Active() && !dongtube.ConfigFromSettings(s.settings).Active() {
                paymentRecord.Status = domain.PaymentDisabled
                paymentRecord.Instructions = "QRIS belum dikonfigurasi admin. Admin perlu menempel string QRIS di halaman Metode Pembayaran."
                if err := s.repo.DisablePayment(order.ID); err != nil {
                        return err
                }
                return ErrPaymentDisabled
        }
        amount := s.qrisAmountFor(order)
        now := s.now().UTC()
        paymentRecord.Provider = QRISProvider
        paymentRecord.Amount = amount
        paymentRecord.MethodCode = "qris"
        paymentRecord.ChannelType = "qr"
        paymentRecord.ChannelName = s.QRISMerchantName()
        // Prioritas 1: gateway Casaku (QRIS dinamis / e-wallet, webhook ber-signature).
        casakuCfg := casaku.ConfigFromSettings(s.settings)
        if casakuCfg.Active() {
                genCtx, cancelGen := context.WithTimeout(context.Background(), 12*time.Second)
                result, err := casaku.Generate(genCtx, casakuCfg, order.Total, "qris")
                cancelGen()
                if err == nil {
                        paymentRecord.ProviderRef = result.Reference
                        paymentRecord.Amount = firstPositive(result.Total, order.Total)
                        paymentRecord.QRString = result.QRString
                        paymentRecord.ChannelCode = "casaku"
                        paymentRecord.ChannelName = "QRIS Otomatis (Casaku)"
                        if !result.ExpiresAt.IsZero() {
                                paymentRecord.ExpiresAt = &result.ExpiresAt
                        }
                        if result.QRString != "" {
                                paymentRecord.Instructions = "Scan QR QRIS dinamis Casaku ini dari aplikasi bank atau e-wallet apa pun. Pembayaran terverifikasi OTOMATIS — tanpa konfirmasi manual."
                        } else if result.CheckoutURL != "" {
                                paymentRecord.Instructions = "Selesaikan pembayaran lewat tautan Casaku berikut: " + result.CheckoutURL
                        }
                        paymentRecord.Status = domain.PaymentPending
                        paymentRecord.UpdatedAt = now
                        return s.repo.SaveCreatedPayment(paymentRecord)
                }
                log.Printf("[qris] casaku generate gagal (coba gateway berikutnya): %v", err)
        }
        // Prioritas 2: gateway Dongtube (invoice QRIS otomatis).
        dongtubeCfg := dongtube.ConfigFromSettings(s.settings)
        if dongtubeCfg.Active() {
                genCtx, cancelGen := context.WithTimeout(context.Background(), 12*time.Second)
                result, err := dongtube.Invoice(genCtx, dongtubeCfg, order.Total)
                cancelGen()
                if err == nil {
                        paymentRecord.ProviderRef = result.Reference
                        paymentRecord.Amount = firstPositive(result.Total, order.Total)
                        paymentRecord.QRString = "" // QR tersedia sebagai gambar URL, diproxy di /orders/:id/qr.png
                        paymentRecord.ChannelCode = "dongtube:" + result.QRImageURL
                        paymentRecord.ChannelName = "QRIS Otomatis (Dongtube)"
                        if !result.ExpiresAt.IsZero() {
                                paymentRecord.ExpiresAt = &result.ExpiresAt
                        }
                        paymentRecord.Instructions = "Scan QR QRIS dinamis Dongtube ini dari aplikasi bank atau e-wallet apa pun. Pembayaran terverifikasi OTOMATIS — tanpa konfirmasi manual."
                        paymentRecord.Status = domain.PaymentPending
                        paymentRecord.UpdatedAt = now
                        return s.repo.SaveCreatedPayment(paymentRecord)
                }
                log.Printf("[qris] dongtube invoice gagal (coba gateway berikutnya): %v", err)
        }
        // Prioritas 3: gateway QRIS otomatis (orderkuota/orkut-compatible).
        gatewayCfg := qrisgateway.ConfigFromSettings(s.settings)
        if gatewayCfg.Active() {
                gatewayAmount := s.qrisAmountFor(order)
                if !s.qrisUniqueAmount() {
                        gatewayAmount = order.Total
                }
                genCtx, cancelGen := context.WithTimeout(context.Background(), 10*time.Second)
                result, err := qrisgateway.Generate(genCtx, gatewayCfg, gatewayAmount)
                cancelGen()
                if err == nil {
                        paymentRecord.ProviderRef = result.Reference
                        paymentRecord.Amount = result.FinalAmount
                        paymentRecord.QRString = result.QRISString
                        if !result.ExpiresAt.IsZero() {
                                paymentRecord.ExpiresAt = &result.ExpiresAt
                        }
                        paymentRecord.ChannelName = "QRIS Otomatis (orderkuota)"
                        paymentRecord.Instructions = "Scan QR QRIS dinamis ini dari aplikasi bank atau e-wallet apa pun. Pembayaran terverifikasi OTOMATIS dalam hitungan detik — tanpa konfirmasi manual."
                        paymentRecord.Status = domain.PaymentPending
                        paymentRecord.UpdatedAt = now
                        return s.repo.SaveCreatedPayment(paymentRecord)
                }
                // Gateway gagal: lanjut fallback QRIS statis + kode unik lokal.
                log.Printf("[qris] gateway generate gagal (fallback statis lokal): %v", err)
        }
        if base == "" {
                paymentRecord.Status = domain.PaymentDisabled
                paymentRecord.Instructions = "Semua gateway QRIS gagal dan string QRIS statis belum diatur."
                if err := s.repo.DisablePayment(order.ID); err != nil {
                        return err
                }
                return ErrPaymentDisabled
        }
        payload, err := qrisv2.BuildDynamic(base, amount)
        if err != nil {
                return err
        }
        autoText := "Pembayaran terdeteksi otomatis lewat webhook QRIS."
        if !gatewayCfg.Active() {
                autoText = "Pembayaran diverifikasi otomatis saat webhook QRIS diterima — tanpa tekan tombol bila webhook aktif."
        }
        paymentRecord.QRString = payload
        paymentRecord.Instructions = "Scan QR QRIS di atas memakai aplikasi bank atau e-wallet apa pun. Nominal " + formatIDR(amount) + " sudah tertanam di QR (termasuk kode unik " + fmt.Sprintf("%03d", amount%1000) + "). " + autoText
        paymentRecord.Status = domain.PaymentPending
        paymentRecord.UpdatedAt = now
        return s.repo.SaveCreatedPayment(paymentRecord)
}

func (s *CommerceService) EnsureQRISPayment(ctx context.Context, order *domain.Order, paymentRecord *domain.Payment) error {
        return s.ensureQRISPayment(order, paymentRecord)
}

func firstPositive(values ...int64) int64 {
        for _, v := range values {
                if v > 0 {
                        return v
                }
        }
        return 0
}

func formatIDR(amount int64) string {
        text := fmt.Sprintf("%d", amount)
        parts := []string{}
        for len(text) > 3 {
                parts = append([]string{text[len(text)-3:]}, parts...)
                text = text[:len(text)-3]
        }
        parts = append([]string{text}, parts...)
        return "Rp " + strings.Join(parts, ".")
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
                // Nomor HP opsional untuk tamu, tapi bila diisi wajib valid &
                // dinormalisasi ke format internasional (+62...).
                if phone := strings.TrimSpace(input.GuestPhone); phone != "" {
                        normalized, err := security.NormalizePhone(phone)
                        if err != nil {
                                return nil, nil, err
                        }
                        customerData["guest_phone"] = normalized
                }
                // Pesanan manual: admin perlu menghubungi pelanggan.
                if orderFulfillmentMode(product) == domain.FulfillmentManual {
                        if input.GuestPhone == "" && userID == "" {
                                return nil, nil, fmt.Errorf("nomor HP aktif wajib diisi untuk produk dengan pengerjaan manual — admin perlu menghubungi kamu")
                        }
                        if !input.ContactConsent {
                                return nil, nil, fmt.Errorf("centang persetujuan dihubungi admin untuk pesanan manual")
                        }
                }
                if name := strings.TrimSpace(input.ContactName); name != "" && len(name) <= 120 {
                        customerData["contact_name"] = name
                }
                switch input.ContactChannel {
                case "whatsapp", "telegram", "email", "phone":
                        customerData["contact_channel"] = input.ContactChannel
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
                Status: orderInitialStatus(product), PaymentStatus: domain.PaymentPending, FulfillmentMode: orderFulfillmentMode(product),
                CustomerData: string(encodedData), Destination: destination, IdempotencyKey: input.IdempotencyKey,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if input.PaymentMethod != "" && input.PaymentMethod != "qris" && input.PaymentMethod != "wallet" && input.PaymentMethod != "gateway" {
                return nil, nil, fmt.Errorf("metode pembayaran tidak dikenal — gunakan QRIS atau saldo MOUNT STORE")
        }
        if input.PaymentMethod == "" {
                input.PaymentMethod = "qris"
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
                ID: uuid.NewString(), OrderID: order.ID, Provider: QRISProvider, Amount: total,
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
        if err := s.ensureQRISPayment(order, paymentRecord); err != nil {
                log.Printf("[checkout] QRIS gagal dibuat untuk %s: %v", order.OrderNumber, err)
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
                ID: uuid.NewString(), OrderID: order.ID, Provider: QRISProvider, Amount: amount,
                Status: domain.PaymentPending, Currency: "IDR", LiveMode: &liveMode,
                ExpiresAt: &expires, CreatedAt: now, UpdatedAt: now,
        }
        if err := s.repo.CreateTopupOrder(order, paymentRecord); err != nil {
                return nil, nil, err
        }
        _ = s.notify.Notify(user.ID, "topup_created", "Top up saldo dibuat", "Top up "+orderNumber+" menunggu pembayaran.")
        if err := s.ensureQRISPayment(order, paymentRecord); err != nil && !errors.Is(err, ErrPaymentDisabled) {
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
        if order.ProductID == ResellerPlanProductID {
                currentPrice := int64(s.settings.Int("reseller_plan_price", 0))
                if currentPrice <= 0 || order.Total <= 0 {
                        return fmt.Errorf("paket reseller Rp0 harus diaktifkan langsung; invoice tidak dibuat")
                }
                if order.Total != currentPrice {
                        return fmt.Errorf("harga pesanan reseller berbeda dari konfigurasi terbaru; buat pesanan baru")
                }
        }
        if paymentRecord.Provider == "wallet" {
                return nil
        }
        switch order.PaymentStatus {
        case domain.PaymentPaid, domain.PaymentRefunded:
                return nil
        }
        switch order.Status {
        case domain.OrderCompleted, domain.OrderCancelled:
                return nil
        }
        if paymentRecord.Status == domain.PaymentPaid {
                return nil
        }
        paymentRecord.Status = domain.PaymentPending
        return s.ensureQRISPayment(order, paymentRecord)
}
type qrisWebhookPayload struct {
        Event     string `json:"event"`
        Amount    int64  `json:"amount"`
        Reference string `json:"reference"`
        Timestamp string `json:"timestamp"`
}
func (s *CommerceService) qrisWebhookSecret() string {
        secret := strings.TrimSpace(s.settings.String("qris_webhook_secret", ""))
        if secret == "" {
                secret = strings.TrimSpace(s.cfg.AppSecret)
        }
        return secret
}
func (s *CommerceService) QRISWebhookSecret() string {
        return s.qrisWebhookSecret()
}
func (s *CommerceService) GenerateQRISWebhookSecret() (string, error) {
        buffer := make([]byte, 24)
        if _, err := rand.Read(buffer); err != nil {
                return "", err
        }
        secret := hex.EncodeToString(buffer)
        if err := s.settings.Set("qris_webhook_secret", secret); err != nil {
                return "", err
        }
        return secret, nil
}
func (s *CommerceService) HandleQRISWebhook(ctx context.Context, raw []byte, signature string) error {
        secret := s.qrisWebhookSecret()
        if secret == "" {
                return fmt.Errorf("webhook QRIS belum dikonfigurasi (APP_SECRET kosong)")
        }
        mac := hmac.New(sha256.New, []byte(secret))
        _, _ = mac.Write(raw)
        expected := hex.EncodeToString(mac.Sum(nil))
        provided := strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(signature)), "sha256="))
        if provided == "" || !hmac.Equal([]byte(provided), []byte(expected)) {
                _ = s.repo.RecordRejectedWebhook("qris", "invalid_signature")
                return ErrWebhookSignature
        }
        var payload qrisWebhookPayload
        if err := json.Unmarshal(raw, &payload); err != nil {
                _ = s.repo.RecordRejectedWebhook("qris", "invalid_payload")
                return ErrWebhookPayload
        }
        eventType := strings.ToLower(strings.TrimSpace(payload.Event))
        if eventType == "" {
                eventType = "payment.paid"
        }
        eventID := strings.TrimSpace(payload.Reference)
        if eventID == "" {
                bodyHash := sha256.Sum256(raw)
                eventID = hex.EncodeToString(bodyHash[:])[:32]
        }
        bodySum := sha256.Sum256(raw)
        record := &domain.WebhookEvent{
                ID: uuid.NewString(), Provider: "qris", EventID: "qris-" + eventID,
                SignatureValid: true, BodyHash: hex.EncodeToString(bodySum[:]), Status: "received",
                ReceivedAt: s.now().UTC(),
        }
        orderID, _, err := s.repo.ProcessWebhookEvent(record, func(tx *gorm.DB) (string, error) {
                return s.applyQRISEvent(tx, eventType, payload)
        })
        if err != nil {
                return err
        }
        if orderID != "" {
                s.notifyPayment(orderID)
                switch eventType {
                case "payment.expired":
                        s.orderEvent("payment_expired", orderID)
                case "payment.failed":
                        s.orderEvent("payment_failed", orderID)
                }
        }
        return nil
}
// HandleCasakuWebhook memproses webhook lunas dari Casaku. Signature diheader
// X-Casaku-Signature = HMAC-SHA256 hex dari body mentah memakai webhook secret.
func (s *CommerceService) HandleCasakuWebhook(ctx context.Context, raw []byte, signature string) error {
        cfg := casaku.ConfigFromSettings(s.settings)
        if cfg.WebhookSecret == "" {
                return fmt.Errorf("webhook Casaku belum dikonfigurasi (secret kosong)")
        }
        if !casaku.VerifyWebhook(cfg.WebhookSecret, raw, signature) {
                _ = s.repo.RecordRejectedWebhook("casaku", "invalid_signature")
                return ErrWebhookSignature
        }
        payload, err := casaku.ParseWebhook(raw)
        if err != nil {
                _ = s.repo.RecordRejectedWebhook("casaku", "invalid_payload")
                return ErrWebhookPayload
        }
        status := strings.ToLower(strings.TrimSpace(payload.Status))
        if status != "" && status != "paid" {
                // Bukan event lunas (pending/cancel/expired) — cukup terima.
                return nil
        }
        return s.settleWebhookPaid(ctx, raw, "casaku", payload.TransactionID, payload.Amount, payload.PaidAt)
}

// HandleDongtubeWebhook memproses webhook lunas dari Dongtube. Signature
// diheader X-Signature = "sha256=" + HMAC-SHA256 hex dari body mentah (API key).
func (s *CommerceService) HandleDongtubeWebhook(ctx context.Context, raw []byte, signature string) error {
        cfg := dongtube.ConfigFromSettings(s.settings)
        if cfg.APIKey == "" {
                return fmt.Errorf("webhook Dongtube belum dikonfigurasi (API key kosong)")
        }
        if !dongtube.VerifyWebhook(cfg.APIKey, raw, signature) {
                _ = s.repo.RecordRejectedWebhook("dongtube", "invalid_signature")
                return ErrWebhookSignature
        }
        payload, err := dongtube.ParseWebhook(raw)
        if err != nil {
                _ = s.repo.RecordRejectedWebhook("dongtube", "invalid_payload")
                return ErrWebhookPayload
        }
        status := strings.ToLower(strings.TrimSpace(payload.Status))
        if status != "" && status != "paid" {
                return nil
        }
        timestamp := ""
        if payload.PaidAt > 0 {
                timestamp = time.Unix(payload.PaidAt, 0).UTC().Format(time.RFC3339)
        }
        amount := firstPositive(payload.Total, payload.Amount)
        return s.settleWebhookPaid(ctx, raw, "dongtube", payload.InvoiceID, amount, timestamp)
}

// settleWebhookPaid mencatat event webhook lalu melunasi pembayaran yang
// cocok dengan referensi gateway (provider_ref) — aman diulang (idempotent).
func (s *CommerceService) settleWebhookPaid(ctx context.Context, raw []byte, provider, reference string, amount int64, timestamp string) error {
        reference = strings.TrimSpace(reference)
        if reference == "" {
                _ = s.repo.RecordRejectedWebhook(provider, "missing_reference")
                return ErrWebhookPayload
        }
        if amount <= 0 {
                // Nominal tidak tersedia di webhook: ambil dari pembayaran pending
                // yang cocok supaya pencocokan ApplyQRISPayment tetap valid.
                if pending, err := s.repo.FindPendingPaymentByProviderRef(reference); err == nil && pending != nil {
                        amount = pending.Amount
                }
        }
        if amount <= 0 {
                _ = s.repo.RecordRejectedWebhook(provider, "missing_amount")
                return ErrWebhookPayload
        }
        eventID := provider + "-" + reference
        bodySum := sha256.Sum256(raw)
        record := &domain.WebhookEvent{
                ID: uuid.NewString(), Provider: provider, EventID: eventID,
                SignatureValid: true, BodyHash: hex.EncodeToString(bodySum[:]), Status: "received",
                ReceivedAt: s.now().UTC(),
        }
        qrisPayload := qrisWebhookPayload{Event: "payment.paid", Amount: amount, Reference: reference, Timestamp: timestamp}
        orderID, _, err := s.repo.ProcessWebhookEvent(record, func(tx *gorm.DB) (string, error) {
                return s.applyQRISEvent(tx, qrisPayload.Event, qrisPayload)
        })
        if err != nil {
                if errors.Is(err, repository.ErrWebhookConflict) {
                        return nil // sudah diproses sebelumnya — idempotent
                }
                return err
        }
        if orderID != "" {
                s.notifyPayment(orderID)
        }
        _ = ctx
        return nil
}

func (s *CommerceService) applyQRISEvent(tx *gorm.DB, eventType string, payload qrisWebhookPayload) (string, error) {
        switch eventType {
        case "test.ping":
                return "", nil
        case "payment.paid":
                if payload.Amount <= 0 {
                        return "", fmt.Errorf("nominal webhook QRIS wajib diisi")
                }
                paidAt := s.now().UTC()
                if payload.Timestamp != "" {
                        if parsed, err := time.Parse(time.RFC3339, payload.Timestamp); err == nil {
                                paidAt = parsed.UTC()
                        }
                }
                verification := repository.VerifiedQRISPayment{
                        Amount:    payload.Amount,
                        Reference: strings.TrimSpace(payload.Reference),
                        Status:    domain.PaymentPaid,
                        PaidAt:    &paidAt,
                }
                orderID, _, err := s.repo.ApplyQRISPayment(tx, verification)
                return orderID, err
        case "payment.expired":
                if payload.Amount <= 0 {
                        return "", fmt.Errorf("nominal webhook QRIS wajib diisi")
                }
                orderID, _, err := s.repo.ApplyQRISPayment(tx, repository.VerifiedQRISPayment{Amount: payload.Amount, Reference: strings.TrimSpace(payload.Reference), Status: domain.PaymentExpired})
                return orderID, err
        default:
                return "", fmt.Errorf("event QRIS tidak dikenal: %s", eventType)
        }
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
        // Pesanan mode manual dikerjakan admin — jangan pernah dikirim ke
        // supplier. Alur joki lama tetap dipertahankan (notifikasi tim joki),
        // produk manual generik cukup menunggu aksi admin.
        if order.FulfillmentMode == domain.FulfillmentManual {
                if isJokiProduct(product) {
                        return s.handleJokiOrder(order, product)
                }
                return nil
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
        payments, err := s.repo.PendingPayments(100)
        if err != nil {
                return err
        }
        now := s.now().UTC()
        gatewayCfg := qrisgateway.ConfigFromSettings(s.settings)
        casakuCfg := casaku.ConfigFromSettings(s.settings)
        dongtubeCfg := dongtube.ConfigFromSettings(s.settings)
        for i := range payments {
                if payments[i].Provider != QRISProvider {
                        continue
                }
                if payments[i].ExpiresAt != nil && payments[i].ExpiresAt.Before(now) {
                        expired := repository.VerifiedQRISPayment{Amount: payments[i].Amount, Reference: payments[i].ID, Status: domain.PaymentExpired}
                        orderID, changed, applyErr := s.repo.ApplyQRISPayment(nil, expired)
                        if applyErr == nil && changed && orderID != "" {
                                s.orderEvent("payment_expired", orderID)
                        }
                }
                if payments[i].Status != domain.PaymentPending || payments[i].ProviderRef == "" {
                        continue
                }
                // Verifikasi otomatis via gateway QRIS terpasang: pembayaran yang
                // sudah dibayar langsung dilunasi tanpa aksi admin.
                switch {
                case payments[i].ChannelCode == "casaku":
                        if casakuCfg.Active() {
                                paid, _, checkErr := casaku.Check(ctx, casakuCfg, payments[i].ProviderRef)
                                s.settleGatewayPayment(payments[i], paid, checkErr, "casaku")
                        }
                case strings.HasPrefix(payments[i].ChannelCode, "dongtube"):
                        if dongtubeCfg.Active() {
                                paid, _, checkErr := dongtube.Check(ctx, dongtubeCfg, payments[i].ProviderRef)
                                s.settleGatewayPayment(payments[i], paid, checkErr, "dongtube")
                        }
                default:
                        if gatewayCfg.Active() {
                                paid, _, checkErr := qrisgateway.Check(ctx, gatewayCfg, payments[i].ProviderRef)
                                s.settleGatewayPayment(payments[i], paid, checkErr, "orderkuota")
                        }
                }
                select {
                case <-ctx.Done():
                        return ctx.Err()
                case <-time.After(110 * time.Millisecond):
                }
        }
        return nil
}

// settleGatewayPayment melunasi pembayaran yang terkonfirmasi lunas oleh
// gateway eksternal (Casaku / Dongtube / orderkuota).
func (s *CommerceService) settleGatewayPayment(payment domain.Payment, paid bool, checkErr error, gateway string) {
        if checkErr != nil {
                log.Printf("[qris] gateway %s check %s gagal: %v", gateway, payment.ID, checkErr)
                return
        }
        if !paid {
                return
        }
        paidAt := s.now().UTC()
        verified := repository.VerifiedQRISPayment{
                Amount: payment.Amount, Reference: payment.ID,
                Status: domain.PaymentPaid, PaidAt: &paidAt,
        }
        orderID, changed, applyErr := s.repo.ApplyQRISPayment(nil, verified)
        if applyErr == nil && changed && orderID != "" {
                s.notifyPayment(orderID)
        }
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
func (s *CommerceService) GoPayProducts(ctx context.Context) ([]hotelmurah.Product, error) {
        return s.payoutClient().Products(ctx, s.settings.Int("hotelmurah_gopay_type", 12))
}
func (s *CommerceService) PayoutProducts(ctx context.Context, method string) ([]hotelmurah.Product, error) {
        method = strings.ToLower(strings.TrimSpace(method))
        if method == "" {
                method = "gopay"
        }
        tipe := hotelmurah.MethodType(method)
        if custom := s.settings.Int("hotelmurah_"+method+"_type", 0); custom > 0 {
                tipe = custom
        }
        return s.payoutClient().Products(ctx, tipe)
}
func (s *CommerceService) ListPayouts(limit int) ([]domain.Payout, error) {
        return s.repo.ListPayouts(limit)
}

// PendingPayouts mengembalikan pencairan yang masih menunggu pembayaran
// (dipakai monitor otomatis + polling admin).
func (s *CommerceService) PendingPayouts(limit int) ([]domain.Payout, error) {
        var payouts []domain.Payout
        err := s.repo.DB.Where("status IN ?", []string{domain.PayoutPending, domain.PayoutProcessing}).
                Order("created_at DESC").Limit(limit).Find(&payouts).Error
        return payouts, err
}

// PayoutPaymentDetails mengambil detail QRIS pembayaran order hotelmurah.
func (s *CommerceService) PayoutPaymentDetails(ctx context.Context, payoutID string) (*hotelmurah.PaymentDetail, error) {
        payout, err := s.FindPayout(payoutID)
        if err != nil {
                return nil, err
        }
        return s.payoutClient().PaymentDetails(ctx, payout.ProviderRef)
}

// FindPayout mencari pencairan berdasarkan ID.
func (s *CommerceService) FindPayout(payoutID string) (*domain.Payout, error) {
        var payout domain.Payout
        if err := s.repo.DB.Where("id = ?", payoutID).First(&payout).Error; err != nil {
                return nil, err
        }
        return &payout, nil
}

// RefreshPayout memeriksa ulang status pencairan ke hotelmurah dan
// memperbarui status internal (success/failed) + notifikasi.
func (s *CommerceService) RefreshPayout(ctx context.Context, payoutID string) (*domain.Payout, error) {
        payout, err := s.FindPayout(payoutID)
        if err != nil {
                return nil, err
        }
        if payout.Status == domain.PayoutSuccess || payout.Status == domain.PayoutFailed {
                return payout, nil
        }
        result, err := s.payoutClient().OrderStatus(ctx, payout.ProviderRef)
        if err != nil {
                payout.Error = truncate("status belum terbaca: "+err.Error(), 500)
                payout.UpdatedAt = s.now().UTC()
                _ = s.repo.SavePayout(payout)
                return payout, nil
        }
        if result.Paid {
                payout.Status = domain.PayoutSuccess
                payout.Error = ""
                payout.Note = result.Note
                _ = s.notify.Notify(payout.AdminID, "payout_success", "Pencairan berhasil",
                        "Pencairan "+payout.ProductName+" ke "+payout.TargetNumber+" sudah masuk.")
                s.orderEvent("payout_success", payout.ID)
        } else if result.Failed {
                payout.Status = domain.PayoutFailed
                payout.Error = truncate(result.Note, 500)
                if _, refundErr := s.repo.CreditWallet(nil, payout.AdminID, payout.Amount, domain.WalletKindPayoutRefund, "payout:"+payout.ID, "Pengembalian pencairan gagal"); refundErr != nil {
                        log.Printf("[payout] gagal refund saldo admin %s: %v", payout.AdminID, refundErr)
                }
                _ = s.notify.Notify(payout.AdminID, "payout_failed", "Pencairan gagal",
                        "Pencairan "+payout.ProductName+" gagal — saldo dikembalikan. "+result.Note)
                s.orderEvent("payout_failed", payout.ID)
        } else {
                payout.Error = ""
                payout.Note = result.Note
        }
        payout.UpdatedAt = s.now().UTC()
        if err := s.repo.SavePayout(payout); err != nil {
                return payout, err
        }
        return payout, nil
}

// MonitorPayouts memeriksa semua pencairan aktif — dijalankan worker berkala.
func (s *CommerceService) MonitorPayouts(ctx context.Context) error {
        payouts, err := s.PendingPayouts(20)
        if err != nil {
                return err
        }
        for _, payout := range payouts {
                select {
                case <-ctx.Done():
                        return ctx.Err()
                default:
                }
                if _, err := s.RefreshPayout(ctx, payout.ID); err != nil {
                        log.Printf("[payout] refresh %s gagal: %v", payout.ID, err)
                }
        }
        return nil
}

// WithdrawToWallet pencairan saldo ke e-wallet apa pun via hotelmurah.com:
// saldo admin dipotong otomatis, order dibuat di hotelmurah, QRIS pembayaran
// dipantau otomatis sampai lunas (tanpa buka aplikasi merchant).
func (s *CommerceService) WithdrawToWallet(ctx context.Context, admin *domain.User, method, phone, productID string) (*domain.Payout, error) {
        if admin == nil || admin.Role != domain.RoleAdmin {
                return nil, fmt.Errorf("pencairan saldo hanya untuk admin")
        }
        method = strings.ToLower(strings.TrimSpace(method))
        if method == "" {
                method = "gopay"
        }
        phone = strings.TrimSpace(phone)
        if len(phone) < 8 || len(phone) > 20 {
                return nil, fmt.Errorf("nomor HP tujuan tidak valid")
        }
        productID = strings.TrimSpace(productID)
        if productID == "" {
                return nil, fmt.Errorf("nominal tujuan wajib dipilih")
        }
        products, err := s.PayoutProducts(ctx, method)
        if err != nil {
                return nil, fmt.Errorf("daftar produk hotelmurah tidak dapat dimuat: %w", err)
        }
        var chosen *hotelmurah.Product
        for i := range products {
                if products[i].ID == productID && products[i].Enabled {
                        chosen = &products[i]
                        break
                }
        }
        if chosen == nil {
                return nil, fmt.Errorf("nominal %s tidak tersedia", method)
        }
        balance, err := s.repo.WalletBalance(admin.ID)
        if err != nil {
                return nil, err
        }
        if balance < chosen.Price {
                return nil, fmt.Errorf("saldo tidak cukup — butuh %s, saldo %s", formatIDR(chosen.Price), formatIDR(balance))
        }
        now := s.now().UTC()
        payout := &domain.Payout{
                ID: uuid.NewString(), AdminID: admin.ID, TargetNumber: phone,
                ProductID: chosen.ID, ProductName: chosen.Name, Provider: "hotelmurah",
                Amount: chosen.Price, Fee: chosen.AdminFee, Status: domain.PayoutPending,
                Note: "Pencairan saldo ke " + method + " " + phone, CreatedAt: now, UpdatedAt: now,
        }
        if _, err := s.repo.DebitWallet(nil, admin.ID, chosen.Price, domain.WalletKindPayout, "payout:"+payout.ID, "Pencairan ke "+method+" "+chosen.Name); err != nil {
                return nil, err
        }
        created, orderErr := s.payoutClient().CreateOrder(ctx, method, phone, chosen.ID)
        if orderErr != nil {
                if _, refundErr := s.repo.CreditWallet(nil, admin.ID, chosen.Price, domain.WalletKindPayoutRefund, "payout:"+payout.ID, "Pengembalian pencairan gagal"); refundErr != nil {
                        log.Printf("[payout] gagal refund saldo admin %s: %v", admin.ID, refundErr)
                }
                payout.Status = domain.PayoutFailed
                payout.Error = truncate(orderErr.Error(), 500)
                payout.UpdatedAt = s.now().UTC()
                _ = s.repo.SavePayout(payout)
                return payout, fmt.Errorf("order hotelmurah gagal: %w", orderErr)
        }
        payout.Status = domain.PayoutProcessing
        payout.ProviderRef = created.Reference
        payout.Note = created.Note
        payout.UpdatedAt = s.now().UTC()
        if err := s.repo.SavePayout(payout); err != nil {
                return payout, err
        }
        _ = s.notify.Notify(admin.ID, "payout_created", "Pencairan diproses",
                "Pencairan "+chosen.Name+" ke "+method+" "+phone+" dibuat di hotelmurah. QRIS pembayaran dipantau otomatis.")
        s.orderEvent("payout_created", payout.ID)
        return payout, nil
}

// WithdrawToGoPay kompatibilitas lama (mountctl payout.create).
func (s *CommerceService) WithdrawToGoPay(ctx context.Context, admin *domain.User, phone, productID string) (*domain.Payout, error) {
        return s.WithdrawToWallet(ctx, admin, "gopay", phone, productID)
}

// orderFulfillmentMode menentukan mode pemrosesan pesanan untuk produk.
// Produk joki tetap manual (kompatibilitas data lama), selain itu mengikuti
// kolom products.fulfillment_mode.
func orderFulfillmentMode(product *domain.Product) string {
        if product.FulfillmentMode == domain.FulfillmentManual || isJokiProduct(product) {
                return domain.FulfillmentManual
        }
        return domain.FulfillmentAuto
}

// orderInitialStatus: pesanan mode manual menunggu review admin; pesanan
// otomatis menunggu pembayaran lalu diproses worker supplier.
func orderInitialStatus(product *domain.Product) string {
        if orderFulfillmentMode(product) == domain.FulfillmentManual {
                return domain.OrderPendingReview
        }
        return domain.OrderPendingPayment
}
