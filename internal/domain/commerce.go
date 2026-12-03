package domain

import (
	"errors"
	"time"
)

const (
	OrderPendingPayment = "pending_payment"
	OrderPendingReview  = "pending_review"
	OrderPaid           = "paid"
	OrderApproved       = "approved"
	OrderProcessing     = "processing"
	OrderCompleted      = "completed"
	OrderFailed         = "failed"
	OrderRejected       = "rejected"
	OrderCancelled      = "cancelled"
	OrderExpired        = "expired"
	PaymentPending      = "pending"
	PaymentPaid         = "paid"
	PaymentExpired      = "expired"
	PaymentFailed       = "failed"
	PaymentCancelled    = "cancelled"
	PaymentRefunded     = "refunded"
	PaymentDisabled     = "disabled"

	// Mode pemrosesan pesanan.
	FulfillmentAuto   = "auto"
	FulfillmentManual = "manual"
)

// ErrEvidenceRequired: pesanan joki menolak penyelesaian sebelum bukti hasil
// (screenshot) diterima. Didefinisikan di domain agar bridge/bot dapat
// mengimpornya tanpa siklus import.
var ErrEvidenceRequired = errors.New("bukti penyelesaian (screenshot hasil) wajib diunggah sebelum pesanan ditandai selesai")

// TerminalOrderStatus melaporkan apakah status pesanan sudah final.
func TerminalOrderStatus(status string) bool {
	switch status {
	case OrderCompleted, OrderFailed, OrderRejected, OrderCancelled, OrderExpired:
		return true
	}
	return false
}

type Order struct {
	ID                    string     `gorm:"primaryKey;size:36" json:"id"`
	OrderNumber           string     `gorm:"uniqueIndex;size:40;not null" json:"order_number"`
	UserID                string     `gorm:"index;size:36;not null" json:"user_id"`
	ProductID             string     `gorm:"index;size:36;not null" json:"product_id"`
	Quantity              int        `gorm:"not null;default:1" json:"quantity"`
	UnitPrice             int64      `gorm:"not null" json:"unit_price"`
	DiscountAmount        int64      `gorm:"not null;default:0" json:"discount_amount"`
	VoucherCode           string     `gorm:"size:40" json:"voucher_code"`
	Total                 int64      `gorm:"not null" json:"total"`
	Status                string     `gorm:"size:32;not null;default:pending_payment;index" json:"status"`
	PaymentStatus         string     `gorm:"size:32;not null;default:pending;index" json:"payment_status"`
	FulfillmentMode       string     `gorm:"size:16;not null;default:''" json:"fulfillment_mode"`
	CustomerData          string     `gorm:"type:text;default:'{}'" json:"customer_data"`
	Destination           string     `gorm:"size:200" json:"destination"`
	AdminNote             string     `gorm:"type:text" json:"-"`
	DeliveryInfo          string     `gorm:"type:text" json:"delivery_info,omitempty"`
	ReviewedBy            string     `gorm:"size:36" json:"-"`
	ReviewedAt            *time.Time `json:"-"`
	AssignedSupplier      *string    `gorm:"size:36" json:"-"`
	SupplierReference     string     `gorm:"size:160" json:"-"`
	SupplierStatus        string     `gorm:"size:80" json:"-"`
	FailureReason         string     `gorm:"size:500" json:"-"`
	IdempotencyKey        string     `gorm:"uniqueIndex;size:80;not null" json:"-"`
	Version               int        `gorm:"not null;default:0" json:"-"`
	SupplierAttemptID     string     `gorm:"size:80;index" json:"-"`
	SupplierTransactionID string     `gorm:"size:160" json:"-"`
	NextStatusCheckAt     *time.Time `json:"-"`
	ExpiresAt             *time.Time `json:"expires_at,omitempty"`
	PaidAt                *time.Time `json:"paid_at,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

// OrderEvent adalah satu entri timeline perubahan pesanan.
type OrderEvent struct {
	ID        string    `gorm:"primaryKey;size:36" json:"id"`
	OrderID   string    `gorm:"index:idx_order_events_order;size:36;not null" json:"order_id"`
	Event     string    `gorm:"size:40;not null" json:"event"`
	ActorID   string    `gorm:"size:36" json:"actor_id"`
	ActorName string    `gorm:"size:120" json:"actor_name"`
	Note      string    `gorm:"size:500" json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

func (OrderEvent) TableName() string { return "order_events" }

// OrderEvidence adalah satu berkas bukti penyelesaian pesanan (mis. screenshot
// hasil joki). Hanya pemilik pesanan dan admin yang boleh mengaksesnya.
type OrderEvidence struct {
	ID         string    `gorm:"primaryKey;size:36" json:"id"`
	OrderID    string    `gorm:"index:idx_order_evidence_order;size:36;not null" json:"order_id"`
	UploadedBy string    `gorm:"size:120" json:"uploaded_by"`
	Source     string    `gorm:"size:16;not null;default:admin" json:"source"`
	FilePath   string    `gorm:"size:500;not null" json:"-"`
	FileID     *string   `gorm:"size:256;uniqueIndex:idx_order_evidence_file_id" json:"-"`
	MimeType   string    `gorm:"size:64;not null;default:image/jpeg" json:"mime_type"`
	SizeBytes  int64     `gorm:"not null;default:0" json:"size_bytes"`
	Caption    string    `gorm:"size:500" json:"caption"`
	CreatedAt  time.Time `json:"created_at"`
}

func (OrderEvidence) TableName() string { return "order_evidence" }

// Status sesi unggah Telegram.
const (
	UploadAwaiting  = "awaiting_completion_evidence"
	UploadCompleted = "completed"
	UploadCancelled = "cancelled"
	UploadExpired   = "expired"
)

// TelegramUploadSession: permintaan bukti penyelesaian ke admin via Telegram.
// Persisten di database sehingga restart bot tidak kehilangan sesi menunggu.
type TelegramUploadSession struct {
	ID          string     `gorm:"primaryKey;size:36" json:"id"`
	OrderID     string     `gorm:"index:idx_tg_upload_order;size:36;not null" json:"order_id"`
	AdminChatID int64      `gorm:"index:idx_tg_upload_admin;not null" json:"admin_chat_id"`
	State       string     `gorm:"size:40;not null;default:awaiting_completion_evidence" json:"state"`
	CreatedAt   time.Time  `json:"created_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	CancelledAt *time.Time `json:"cancelled_at,omitempty"`
}

func (TelegramUploadSession) TableName() string { return "telegram_upload_sessions" }

// TelegramStagedPhoto: foto sementara saat admin punya beberapa sesi unggah
// aktif dan harus memilih pesanan tujuan.
type TelegramStagedPhoto struct {
	ID         string    `gorm:"primaryKey;size:36" json:"id"`
	ChatID     int64     `gorm:"index:idx_tg_staged_chat;not null" json:"chat_id"`
	FileID     string    `gorm:"size:256;not null" json:"file_id"`
	IsDocument bool      `gorm:"not null;default:false" json:"is_document"`
	CreatedAt  time.Time `json:"created_at"`
}

func (TelegramStagedPhoto) TableName() string { return "telegram_staged_photos" }

type Payment struct {
	ID               string     `gorm:"primaryKey;size:36" json:"id"`
	OrderID          string     `gorm:"uniqueIndex;size:36;not null" json:"order_id"`
	Provider         string     `gorm:"size:32;not null;default:qris" json:"provider"`
	Amount           int64      `gorm:"not null" json:"amount"`
	Status           string     `gorm:"size:32;not null;default:pending;index" json:"status"`
	Currency         string     `gorm:"size:8;not null;default:IDR" json:"currency"`
	LiveMode         *bool      `json:"-"`
	InvoiceID        string     `gorm:"size:160" json:"invoice_id,omitempty"`
	InvoiceURL       string     `gorm:"size:700" json:"invoice_url,omitempty"`
	Instructions     string     `gorm:"type:text" json:"instructions,omitempty"`
	MethodCode       string     `gorm:"size:40" json:"method_code,omitempty"`
	ChannelType      string     `gorm:"size:32" json:"channel_type,omitempty"`
	QRString         string     `gorm:"type:text" json:"-"`
	ChannelCode      string     `gorm:"size:200" json:"channel_code,omitempty"`
	ChannelName      string     `gorm:"size:120" json:"channel_name,omitempty"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
	PaidAt           *time.Time `json:"paid_at,omitempty"`
	ProviderRef      string     `gorm:"size:160" json:"-"`
	ResponseRedacted string     `gorm:"type:text" json:"-"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}
type PaymentMethod struct {
	ID            string    `gorm:"primaryKey;size:36" json:"id"`
	Code          string    `gorm:"uniqueIndex;size:40;not null" json:"code"`
	Name          string    `gorm:"size:120;not null" json:"name"`
	Type          string    `gorm:"size:24;not null;default:ewallet" json:"type"`
	Logo          string    `gorm:"size:500" json:"logo"`
	AccountNumber string    `gorm:"size:200" json:"account_number"`
	AccountName   string    `gorm:"size:200" json:"account_name"`
	Instructions  string    `gorm:"type:text" json:"instructions"`
	FeeFlat       int64     `gorm:"not null;default:0" json:"fee_flat"`
	FeePercent    float64   `gorm:"not null;default:0" json:"fee_percent"`
	MinAmount     int64     `json:"min_amount"`
	MaxAmount     int64     `json:"max_amount"`
	SortOrder     int       `gorm:"not null;default:0" json:"sort_order"`
	Active        bool      `gorm:"not null;default:false" json:"active"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (PaymentMethod) TableName() string { return "payment_methods" }
func (m *PaymentMethod) FeeFor(total int64) int64 {
	fee := m.FeeFlat
	if m.FeePercent > 0 {
		fee += int64(float64(total) * m.FeePercent / 100)
	}
	return fee
}
func (m *PaymentMethod) TypeLabel() string {
	switch m.Type {
	case "qris":
		return "QRIS"
	case "bank":
		return "Transfer Bank / Virtual Account"
	case "retail":
		return "Gerai Ritel"
	case "ewallet":
		return "E-Wallet"
	default:
		return m.Type
	}
}

type WebhookEvent struct {
	ID             string     `gorm:"primaryKey;size:36" json:"-"`
	Provider       string     `gorm:"size:32;not null" json:"provider"`
	EventID        string     `gorm:"size:190;index" json:"-"`
	SignatureValid bool       `json:"signature_valid"`
	BodyHash       string     `gorm:"size:64" json:"-"`
	Status         string     `gorm:"size:32;not null;default:received" json:"status"`
	Error          string     `gorm:"size:500" json:"error,omitempty"`
	ReceivedAt     time.Time  `json:"received_at"`
	ProcessedAt    *time.Time `json:"processed_at,omitempty"`
}
type SupplierTransactionLog struct {
	ID              string    `gorm:"primaryKey;size:36" json:"id"`
	OrderID         string    `gorm:"index;size:36" json:"order_id"`
	SupplierID      string    `gorm:"index;size:36" json:"supplier_id"`
	Action          string    `gorm:"size:40" json:"action"`
	Status          string    `gorm:"size:40" json:"status"`
	RequestSummary  string    `gorm:"size:500" json:"request_summary"`
	ResponseSummary string    `gorm:"size:500" json:"response_summary"`
	Error           string    `gorm:"size:500" json:"error,omitempty"`
	DurationMS      int64     `json:"duration_ms"`
	CreatedAt       time.Time `json:"created_at"`
}
type Refund struct {
	ID          string    `gorm:"primaryKey;size:36" json:"id"`
	OrderID     string    `gorm:"index;size:36;not null" json:"order_id"`
	Amount      int64     `json:"amount"`
	Status      string    `gorm:"size:32" json:"status"`
	ProviderRef string    `gorm:"size:160" json:"provider_ref,omitempty"`
	Reason      string    `gorm:"size:300" json:"reason"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Payout struct {
	ID           string    `gorm:"primaryKey;size:36" json:"id"`
	AdminID      string    `gorm:"index;size:36;not null" json:"admin_id"`
	TargetNumber string    `gorm:"size:32;not null" json:"target_number"`
	ProductID    string    `gorm:"size:40;not null" json:"product_id"`
	ProductName  string    `gorm:"size:120" json:"product_name"`
	Provider     string    `gorm:"size:32;not null;default:hotelmurah" json:"provider"`
	ProviderRef  string    `gorm:"size:160" json:"provider_ref,omitempty"`
	Amount       int64     `gorm:"not null" json:"amount"`
	Fee          int64     `gorm:"not null;default:0" json:"fee"`
	Status       string    `gorm:"size:32;not null;default:pending;index" json:"status"`
	Note         string    `gorm:"size:300" json:"note,omitempty"`
	Error        string    `gorm:"size:500" json:"error,omitempty"`
	CreatedAt    time.Time `gorm:"index" json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Payout) TableName() string { return "payouts" }

const (
	PayoutPending    = "pending"
	PayoutProcessing = "processing"
	PayoutSuccess    = "success"
	PayoutFailed     = "failed"
)
