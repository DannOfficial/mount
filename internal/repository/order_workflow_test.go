package repository

import (
	"path/filepath"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"mountstore/internal/domain"
)

// newTestDB membuat database SQLite terisolasi di memori dengan skema
// minimal yang dibutuhkan pengujian workflow pesanan.
func newTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("buka db: %v", err)
	}
	if err := db.AutoMigrate(&domain.Order{}, &domain.Payment{}, &domain.OrderEvent{}, &domain.Product{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func newTestRepo(t *testing.T) *Repository {
	t.Helper()
	return &Repository{DB: newTestDB(t)}
}

func seedOrder(t *testing.T, r *Repository, status, paymentStatus string) *domain.Order {
	t.Helper()
	order := &domain.Order{
		ID: "order-1", OrderNumber: "MS-20261202-TEST0001", UserID: "user-1", ProductID: "prod-1",
		Quantity: 1, UnitPrice: 50000, Total: 50000, Status: status, PaymentStatus: paymentStatus,
		FulfillmentMode: domain.FulfillmentManual, CustomerData: "{}", Destination: "123456",
		IdempotencyKey: "idem-key-12345678",
	}
	if err := r.DB.Create(order).Error; err != nil {
		t.Fatalf("seed order: %v", err)
	}
	return order
}

func TestApproveOrderFromPendingReview(t *testing.T) {
	r := newTestRepo(t)
	seedOrder(t, r, domain.OrderPendingReview, domain.PaymentPending)

	changed, order, err := r.ApproveOrder("order-1", "admin-1")
	if err != nil || !changed {
		t.Fatalf("approve gagal: changed=%v err=%v", changed, err)
	}
	if order.Status != domain.OrderApproved {
		t.Fatalf("status = %s, ingin approved", order.Status)
	}
	events, _ := r.ListOrderEvents("order-1", 10)
	if len(events) != 1 || events[0].Event != "approved" {
		t.Fatalf("timeline tidak tercatat: %+v", events)
	}
}

func TestApproveOrderIdempotent(t *testing.T) {
	r := newTestRepo(t)
	seedOrder(t, r, domain.OrderApproved, domain.PaymentPending)

	changed, order, err := r.ApproveOrder("order-1", "admin-1")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if changed {
		t.Fatalf("approve kedua harus idempotent (tidak mengubah)")
	}
	if order == nil || order.Status != domain.OrderApproved {
		t.Fatalf("status berubah tak terduga: %+v", order)
	}
	// Timeline tetap 1 event (tidak dobel).
	events, _ := r.ListOrderEvents("order-1", 10)
	if len(events) != 0 {
		t.Fatalf("approve idempotent tidak boleh menambah event, dapat %d", len(events))
	}
}

func TestRejectOrderRequiresPending(t *testing.T) {
	r := newTestRepo(t)
	seedOrder(t, r, domain.OrderCompleted, domain.PaymentPaid)

	changed, _, err := r.RejectOrder("order-1", "admin-1", "alasan")
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if changed {
		t.Fatalf("menolak pesanan selesai harus ditolak state machine")
	}
}

func TestCompleteOrderWithDelivery(t *testing.T) {
	r := newTestRepo(t)
	seedOrder(t, r, domain.OrderProcessing, domain.PaymentPaid)

	changed, order, err := r.CompleteOrderWithDelivery("order-1", "admin-1", "Top up 86 diamond terkirim")
	if err != nil || !changed {
		t.Fatalf("complete gagal: %v", err)
	}
	if order.Status != domain.OrderCompleted {
		t.Fatalf("status = %s", order.Status)
	}
	var stored domain.Order
	_ = r.DB.First(&stored, "id = ?", "order-1").Error
	if stored.DeliveryInfo == "" {
		t.Fatalf("delivery_info tidak tersimpan")
	}
}

func TestCancelOrderCancelsPendingPayment(t *testing.T) {
	r := newTestRepo(t)
	seedOrder(t, r, domain.OrderPendingReview, domain.PaymentPending)
	if err := r.DB.Create(&domain.Payment{ID: "pay-1", OrderID: "order-1", Provider: "qris", Amount: 50000, Status: domain.PaymentPending}).Error; err != nil {
		t.Fatalf("seed payment: %v", err)
	}

	changed, _, err := r.CancelOrderWithReason("order-1", "admin-1", "stok habis")
	if err != nil || !changed {
		t.Fatalf("cancel gagal: %v", err)
	}
	var payment domain.Payment
	_ = r.DB.First(&payment, "id = ?", "pay-1").Error
	if payment.Status != domain.PaymentCancelled {
		t.Fatalf("pembayaran pending ikut dibatalkan, status = %s", payment.Status)
	}
}

func TestSaveOrderNoteAndDelivery(t *testing.T) {
	r := newTestRepo(t)
	seedOrder(t, r, domain.OrderApproved, domain.PaymentPaid)

	if err := r.SaveOrderNote("order-1", "admin-1", "sudah dihubungi via WA"); err != nil {
		t.Fatalf("note: %v", err)
	}
	if err := r.SaveDeliveryInfo("order-1", "admin-1", "dikirim via email"); err != nil {
		t.Fatalf("delivery: %v", err)
	}
	var order domain.Order
	_ = r.DB.First(&order, "id = ?", "order-1").Error
	if order.AdminNote != "sudah dihubungi via WA" || order.DeliveryInfo != "dikirim via email" {
		t.Fatalf("catatan tidak tersimpan: %+v", order)
	}
	events, _ := r.ListOrderEvents("order-1", 10)
	if len(events) != 2 {
		t.Fatalf("timeline = %d event, ingin 2", len(events))
	}
}
