-- Store the live payment channel returned by Kasera so the checkout page can
-- render the QRIS QR code (or virtual account number) directly from the app
-- instead of only linking out to the hosted invoice.
ALTER TABLE payments ADD COLUMN method_code TEXT NOT NULL DEFAULT '';
ALTER TABLE payments ADD COLUMN channel_type TEXT NOT NULL DEFAULT '';
ALTER TABLE payments ADD COLUMN qr_string TEXT NOT NULL DEFAULT '';
ALTER TABLE payments ADD COLUMN channel_code TEXT NOT NULL DEFAULT '';
ALTER TABLE payments ADD COLUMN channel_name TEXT NOT NULL DEFAULT '';
