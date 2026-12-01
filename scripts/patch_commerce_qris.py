#!/usr/bin/env python3
import re

path = "/home/z/my-project/work-main/internal/service/commerce.go"
src = open(path, encoding="utf-8").read()

def cut(start_marker, end_marker):
    global src
    i = src.index(start_marker)
    j = src.index(end_marker, i)
    src = src[:i] + src[j:]

cut("func (s *CommerceService) EnsurePayment(", "func normalizePaymentStatus(status string) string {")
cut("func kaseraTime(value string, fallback *time.Time) *time.Time {", "func (s *CommerceService) HandleKaseraWebhook(")

i = src.index("func (s *CommerceService) HandleKaseraWebhook(")
j = src.index("func (s *CommerceService) notifyPayment(", i)
new_handlers = '''func (s *CommerceService) QRISProbe() (bool, string) {
        if s.QRISReady() {
                return true, "QRIS merchant aktif — string QRIS terkonfigurasi, pembayaran diverifikasi webhook/polling otomatis"
        }
        return false, "String QRIS belum diisi admin (Pengaturan > Pembayaran > QRIS Merchant)"
}
type qrisWebhookPayload struct {
        Amount      int64
        PaidAt      time.Time
        Reference   string
        Description string
}
func parseQrisWebhookAmount(raw map[string]interface{}) (int64, bool) {
        amountKeys := []string{"amount", "nominal", "jumlah", "total", "value", "gross_amount", "amount_str"}
        for _, key := range amountKeys {
                value, ok := raw[key]
                if !ok || value == nil {
                        continue
                }
                switch typed := value.(type) {
                case float64:
                        if typed > 0 {
                                return int64(typed), true
                        }
                case string:
                        text := strings.ReplaceAll(strings.TrimSpace(typed), ",", "")
                        text = strings.ReplaceAll(text, ".00", "")
                        if parsed, err := strconv.ParseFloat(text, 64); err == nil && parsed > 0 {
                                return int64(parsed), true
                        }
                }
        }
        return 0, false
}
func parseQrisWebhookTime(raw map[string]interface{}) time.Time {
        timeKeys := []string{"paid_at", "paidAt", "transaction_time", "datetime", "date", "timestamp", "created_at"}
        now := time.Now().UTC()
        for _, key := range timeKeys {
                value, ok := raw[key]
                if !ok || value == nil {
                        continue
                }
                text, _ := value.(string)
                text = strings.TrimSpace(text)
                if text == "" {
                        continue
                }
                layouts := []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "02/01/2006 15:04:05", "02-01-2006 15:04:05", "2006-01-02"}
                for _, layout := range layouts {
                        if parsed, err := time.Parse(layout, text); err == nil {
                                return parsed.UTC()
                        }
                }
                if unix, err := strconv.ParseInt(text, 10, 64); err == nil && unix > 1_000_000_000 {
                        if unix > 1_000_000_000_000 {
                                return time.UnixMilli(unix).UTC()
                        }
                        return time.Unix(unix, 0).UTC()
                }
        }
        return now
}
func parseQrisWebhookReference(raw map[string]interface{}) string {
        refKeys := []string{"reference", "ref", "reference_id", "transaction_id", "trx_id", "invoice_id", "id", "bill_ref"}
        for _, key := range refKeys {
                value, ok := raw[key]
                if !ok || value == nil {
                        continue
                }
                if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
                        return strings.TrimSpace(text)
                }
        }
        return ""
}
func flattenQrisWebhook(raw []byte) (map[string]interface{}, error) {
        payload := map[string]interface{}{}
        if err := json.Unmarshal(raw, &payload); err == nil {
                for _, key := range []string{"data", "payload", "result", "notification", "body"} {
                        if nested, ok := payload[key].(map[string]interface{}); ok {
                                merged := map[string]interface{}{}
                                for k, v := range payload {
                                        merged[k] = v
                                }
                                for k, v := range nested {
                                        merged[k] = v
                                }
                                return merged, nil
                        }
                }
                return payload, nil
        }
        values, err := url.ParseQuery(string(raw))
        if err != nil {
                return nil, fmt.Errorf("payload webhook tidak valid")
        }
        for key, list := range values {
                if len(list) > 0 {
                        payload[key] = list[0]
                }
        }
        return payload, nil
}
func (s *CommerceService) HandleQrisWebhook(ctx context.Context, raw []byte, secret string) (string, error) {
        if len(raw) == 0 {
                return "", fmt.Errorf("payload webhook kosong")
        }
        expected := strings.TrimSpace(s.settings.String("qris_webhook_secret", ""))
        if expected != "" && !strings.EqualFold(expected, strings.TrimSpace(secret)) {
                _ = s.repo.RecordRejectedWebhook("qris", "invalid_secret")
                return "", ErrWebhookSignature
        }
        payload, err := flattenQrisWebhook(raw)
        if err != nil {
                _ = s.repo.RecordRejectedWebhook("qris", "invalid_payload")
                return "", ErrWebhookPayload
        }
        amount, ok := parseQrisWebhookAmount(payload)
        if !ok || amount <= 0 {
                _ = s.repo.RecordRejectedWebhook("qris", "amount_missing")
                return "", fmt.Errorf("nominal pembayaran tidak ditemukan di payload")
        }
        paidAt := parseQrisWebhookTime(payload)
        reference := parseQrisWebhookReference(payload)
        if reference == "" {
                reference = fmt.Sprintf("qris-%d", paidAt.UnixNano())
        }
        bodyHash := sha256.Sum256(raw)
        record := &domain.WebhookEvent{
                ID: uuid.NewString(), Provider: "qris", EventID: reference,
                SignatureValid: expected == "" || strings.EqualFold(expected, strings.TrimSpace(secret)),
                BodyHash:       hex.EncodeToString(bodyHash[:]), Status: "received",
                ReceivedAt: s.now().UTC(),
        }
        orderID, _, err := s.repo.ProcessWebhookEvent(record, func(tx *gorm.DB) (string, error) {
                orderIDOut, _, applyErr := s.repo.ApplyQrisPaymentByAmount(amount, paidAt, "qris-webhook:"+reference)
                if applyErr != nil {
                        return "", applyErr
                }
                return orderIDOut, nil
        })
        if err != nil {
                return "", err
        }
        if orderID != "" {
                s.notifyPayment(orderID)
                s.orderEvent("payment_paid", orderID)
                log.Printf("[qris-webhook] order %s terkonfirmasi otomatis (nominal %d, ref %s)", orderID, amount, reference)
        }
        return orderID, nil
}
'''
src = src[:i] + new_handlers + src[j:]
src = src.replace('"encoding/hex"\n', '"encoding/hex"\n\t"strconv"\n', 1)
cut("func (s *CommerceService) ReconcilePayments(ctx context.Context) error {", "func (s *CommerceService) completeWalletTopup(")

open(path, "w", encoding="utf-8").write(src)
print("patched")
