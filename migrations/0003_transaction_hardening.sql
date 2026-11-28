ALTER TABLE payments ADD COLUMN currency TEXT NOT NULL DEFAULT 'IDR';
ALTER TABLE payments ADD COLUMN live_mode INTEGER;
UPDATE payments SET response_redacted = '';
CREATE UNIQUE INDEX IF NOT EXISTS ux_payments_provider_invoice ON payments(provider, invoice_id) WHERE invoice_id <> '';
CREATE INDEX IF NOT EXISTS idx_payments_pending_reconcile ON payments(status, updated_at);

ALTER TABLE orders ADD COLUMN version INTEGER NOT NULL DEFAULT 0;
ALTER TABLE orders ADD COLUMN supplier_attempt_id TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN supplier_transaction_id TEXT NOT NULL DEFAULT '';
ALTER TABLE orders ADD COLUMN next_status_check_at DATETIME;
UPDATE orders SET assigned_supplier = (
  SELECT suppliers.id FROM suppliers WHERE suppliers.code = orders.assigned_supplier
) WHERE EXISTS (
  SELECT 1 FROM suppliers WHERE suppliers.code = orders.assigned_supplier
);
UPDATE orders SET supplier_attempt_id = 'legacy-' || lower(hex(randomblob(16)))
WHERE assigned_supplier IS NOT NULL AND assigned_supplier <> '' AND supplier_attempt_id = '';
UPDATE orders SET supplier_status = 'submitting'
WHERE assigned_supplier IS NOT NULL AND assigned_supplier <> '' AND supplier_status = '';
CREATE UNIQUE INDEX IF NOT EXISTS ux_orders_supplier_attempt ON orders(supplier_attempt_id) WHERE supplier_attempt_id <> '';
CREATE INDEX IF NOT EXISTS idx_orders_status_check ON orders(next_status_check_at) WHERE next_status_check_at IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS ux_refunds_order ON refunds(order_id);

ALTER TABLE webhook_events RENAME TO webhook_events_legacy;
CREATE TABLE webhook_events (
  id TEXT PRIMARY KEY,
  provider TEXT NOT NULL,
  event_id TEXT NOT NULL DEFAULT '',
  signature_valid INTEGER NOT NULL DEFAULT 0,
  body_hash TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'received',
  error TEXT NOT NULL DEFAULT '',
  received_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  processed_at DATETIME
);
INSERT INTO webhook_events(id, provider, event_id, signature_valid, body_hash, status, error, received_at, processed_at)
SELECT id, provider, event_id, signature_valid, body_hash, status, '', received_at, processed_at FROM webhook_events_legacy;
DROP TABLE webhook_events_legacy;
CREATE INDEX IF NOT EXISTS idx_webhook_events_provider_event ON webhook_events(provider, event_id);
CREATE UNIQUE INDEX IF NOT EXISTS ux_webhook_events_provider_event ON webhook_events(provider, event_id) WHERE event_id <> '';
