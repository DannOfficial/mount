package service

import (
	"fmt"
	"log"
	"strings"

	"mountstore/internal/domain"
)

// Manual order workflow: pesanan produk fulfillment manual diproses admin
// (review -> approve -> proses -> selesai), terpisah dari verifikasi
// pembayaran. Semua aksi tercatat di timeline order_events + audit log
// dan memicu notifikasi bot + event realtime SSE.

// orderWorkflowResult membawa hasil transisi untuk handler/bot.
type orderWorkflowResult struct {
	Order   *domain.Order
	Changed bool
	Message string
}

func (s *CommerceService) afterOrderTransition(res orderWorkflowResult, customerMsg, adminNote string) {
	if !res.Changed || res.Order == nil {
		return
	}
	order := res.Order
	if order.UserID != "" && customerMsg != "" {
		_ = s.notify.Notify(order.UserID, "order_"+order.Status, "Pesanan "+order.OrderNumber, customerMsg)
	}
	s.orderEvent("order_"+order.Status, order.ID)
	_ = adminNote
}

// ApproveOrder menyetujui pesanan yang menunggu review.
func (s *CommerceService) ApproveOrder(orderID, actorID string) (orderWorkflowResult, error) {
	changed, order, err := s.repo.ApproveOrder(orderID, actorID)
	if err != nil {
		return orderWorkflowResult{}, err
	}
	res := orderWorkflowResult{Order: order, Changed: changed, Message: "Pesanan disetujui."}
	if !changed {
		if order != nil && order.Status == domain.OrderApproved {
			res.Message = "Pesanan sudah disetujui sebelumnya."
			return res, nil
		}
		return res, fmt.Errorf("pesanan tidak bisa disetujui dari status %s", orderStatusLabel(order))
	}
	s.afterOrderTransition(res, "Pesanan "+order.OrderNumber+" sudah disetujui dan akan segera diproses tim kami.", "")
	return res, nil
}

// RejectOrder menolak pesanan dengan alasan.
func (s *CommerceService) RejectOrder(orderID, actorID, reason string) (orderWorkflowResult, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return orderWorkflowResult{}, fmt.Errorf("alasan penolakan wajib diisi")
	}
	if len(reason) > 400 {
		reason = reason[:400]
	}
	changed, order, err := s.repo.RejectOrder(orderID, actorID, reason)
	if err != nil {
		return orderWorkflowResult{}, err
	}
	res := orderWorkflowResult{Order: order, Changed: changed, Message: "Pesanan ditolak."}
	if !changed {
		if order != nil && order.Status == domain.OrderRejected {
			res.Message = "Pesanan sudah ditolak sebelumnya."
			return res, nil
		}
		return res, fmt.Errorf("pesanan tidak bisa ditolak dari status %s", orderStatusLabel(order))
	}
	s.afterOrderTransition(res, "Pesanan "+order.OrderNumber+" ditolak. Alasan: "+reason+". Dana akan dikembalikan sesuai ketentuan.", reason)
	return res, nil
}

// StartOrderProcessing menandai pesanan sedang dikerjakan.
func (s *CommerceService) StartOrderProcessing(orderID, actorID string) (orderWorkflowResult, error) {
	changed, order, err := s.repo.StartOrderProcessing(orderID, actorID)
	if err != nil {
		return orderWorkflowResult{}, err
	}
	res := orderWorkflowResult{Order: order, Changed: changed, Message: "Pesanan sedang diproses."}
	if !changed {
		if order != nil && order.Status == domain.OrderProcessing {
			res.Message = "Pesanan sudah dalam proses."
			return res, nil
		}
		return res, fmt.Errorf("pesanan tidak bisa diproses dari status %s", orderStatusLabel(order))
	}
	s.afterOrderTransition(res, "Pesanan "+order.OrderNumber+" sedang dikerjakan tim kami.", "")
	return res, nil
}

// CompleteOrder menyelesaikan pesanan manual + info pengiriman opsional.
// Pesanan joki MENOLAK penyelesaikan sebelum bukti hasil diunggah —
// kesalahan ErrEvidenceRequired dikembalikan dan status tidak berubah;
// selesaikan bukti lewat AttachOrderEvidence (otomatis menyelesaikan) atau
// CompleteOrderException (pengecualian beralasan + audit).
func (s *CommerceService) CompleteOrder(orderID, actorID, deliveryInfo string) (orderWorkflowResult, error) {
	deliveryInfo = strings.TrimSpace(deliveryInfo)
	if len(deliveryInfo) > 2000 {
		deliveryInfo = deliveryInfo[:2000]
	}
	order, err := s.repo.FindOrder(orderID, "")
	if err != nil {
		return orderWorkflowResult{}, err
	}
	if s.orderNeedsEvidence(order) {
		if count, cerr := s.repo.CountOrderEvidence(orderID); cerr == nil && count == 0 {
			return orderWorkflowResult{Order: order, Message: "Bukti penyelesaian belum diunggah."}, domain.ErrEvidenceRequired
		}
	}
	changed, order, err := s.repo.CompleteOrderWithDelivery(orderID, actorID, deliveryInfo)
	if err != nil {
		return orderWorkflowResult{}, err
	}
	res := orderWorkflowResult{Order: order, Changed: changed, Message: "Pesanan diselesaikan."}
	if !changed {
		if order != nil && order.Status == domain.OrderCompleted {
			res.Message = "Pesanan sudah selesai sebelumnya."
			return res, nil
		}
		return res, fmt.Errorf("pesanan tidak bisa diselesaikan dari status %s", orderStatusLabel(order))
	}
	msg := "Pesanan " + order.OrderNumber + " selesai. Terima kasih sudah berbelanja di MOUNT STORE!"
	if deliveryInfo != "" {
		msg += " Detail: " + deliveryInfo
	}
	s.afterOrderTransition(res, msg, "")
	s.DeliverEvidenceToCustomer(orderID)
	return res, nil
}

// CancelOrder membatalkan pesanan dengan alasan.
func (s *CommerceService) CancelOrder(orderID, actorID, reason string) (orderWorkflowResult, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return orderWorkflowResult{}, fmt.Errorf("alasan pembatalan wajib diisi")
	}
	if len(reason) > 400 {
		reason = reason[:400]
	}
	changed, order, err := s.repo.CancelOrderWithReason(orderID, actorID, reason)
	if err != nil {
		return orderWorkflowResult{}, err
	}
	res := orderWorkflowResult{Order: order, Changed: changed, Message: "Pesanan dibatalkan."}
	if !changed {
		if order != nil && order.Status == domain.OrderCancelled {
			res.Message = "Pesanan sudah dibatalkan sebelumnya."
			return res, nil
		}
		return res, fmt.Errorf("pesanan tidak bisa dibatalkan dari status %s", orderStatusLabel(order))
	}
	s.afterOrderTransition(res, "Pesanan "+order.OrderNumber+" dibatalkan. Alasan: "+reason+".", reason)
	return res, nil
}

// SaveOrderNote menyimpan catatan internal admin.
func (s *CommerceService) SaveOrderNote(orderID, actorID, note string) error {
	return s.repo.SaveOrderNote(orderID, actorID, note)
}

// SaveDeliveryInfo menyimpan info pengiriman tanpa mengubah status.
func (s *CommerceService) SaveDeliveryInfo(orderID, actorID, info string) error {
	return s.repo.SaveDeliveryInfo(orderID, actorID, info)
}

// RefundReview mencatat permulaan tinjauan pengembalian dana (tidak mengubah
// status pembayaran otomatis — keputusan refund tetap manual di payment).
func (s *CommerceService) RefundReview(orderID, actorID string) error {
	order, err := s.repo.FindOrder(orderID, "")
	if err != nil {
		return err
	}
	if err := s.repo.RecordOrderEvent(nil, orderID, "refund_review", actorID, "", "Tinjauan pengembalian dana dimulai"); err != nil {
		return err
	}
	log.Printf("[order] refund review dimulai untuk %s oleh %s", order.OrderNumber, actorID)
	return nil
}

func orderStatusLabel(order *domain.Order) string {
	if order == nil || order.Status == "" {
		return "(tidak diketahui)"
	}
	return order.Status
}
