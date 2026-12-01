#!/usr/bin/env python3
"""Mock Kasera Pay API for local end-to-end testing of MOUNT STORE.

Implements the documented contract of https://pay.kasera.id/v1:
- POST /v1/transactions        -> create payment request (Direct API, QRIS)
- GET  /v1/transactions/{id}   -> retrieve status
- GET  /v1/payment_methods     -> health check
- POST /__test/pay/{id}        -> simulate payment.paid webhook (test-only)
- POST /__test/expire/{id}     -> simulate payment.expired webhook

Webhook signatures use Kasera-Signature-V1: t=<unix>,v1=<hex> where
v1 = HMAC-SHA256(secret, t + "." + rawBody), plus legacy Kasera-Signature.
"""
import hashlib
import hmac
import json
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

SECRET = "ksr_test_whsec_mountstorelocal"
CALLBACK = "http://localhost:3003/webhooks/kasera"
STATE = {}  # payreq id -> record


def sign_v1(raw: bytes, secret: str) -> str:
    t = str(int(time.time()))
    mac = hmac.new(secret.encode(), (t + ".").encode() + raw, hashlib.sha256).hexdigest()
    return f"t={t},v1={mac}"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *a):
        pass

    def _send(self, code, body, headers=None):
        raw = json.dumps(body).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        for k, v in (headers or {}).items():
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        if self.path == "/v1/payment_methods":
            return self._send(200, {"data": [
                {"code": "qris", "name": "QRIS", "shape": "qr", "live": True},
                {"code": "va_bri", "name": "BRI Virtual Account", "shape": "payment_code", "live": True},
            ]})
        if self.path.startswith("/v1/transactions/"):
            pid = self.path.rsplit("/", 1)[1]
            rec = STATE.get(pid)
            if not rec:
                return self._send(404, {"error": {"code": "not_found", "message": "transaction not found"}})
            return self._send(200, rec)
        return self._send(404, {"error": {"code": "not_found", "message": "unknown route"}})

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        raw = self.rfile.read(length) if length else b""
        if self.path == "/v1/transactions":
            try:
                payload = json.loads(raw or b"{}")
            except json.JSONDecodeError:
                return self._send(400, {"error": {"code": "invalid_json", "message": "bad json"}})
            amount = int(payload.get("amount") or 0)
            if amount <= 0:
                return self._send(422, {"error": {"code": "amount_invalid", "message": "amount required"}})
            pid = "payreq_mock_" + hashlib.sha1(raw + str(time.time()).encode()).hexdigest()[:12]
            live = not str(self.headers.get("Authorization", "")).startswith("Bearer kp_test")
            rec = {
                "id": pid, "livemode": live, "status": "pending", "currency": "IDR",
                "amount": amount, "fee": max(1, int(amount * 0.007)) + 250, "net": amount - (max(1, int(amount * 0.007)) + 250),
                "fee_bearer": "merchant", "description": payload.get("description", ""),
                "external_id": payload.get("external_id", ""), "merchant_ref": payload.get("merchant_ref", ""),
                "customer": payload.get("customer", {}), "order_items": payload.get("order_items", []),
                "return_url": payload.get("return_url", ""),
                "checkout_url": "http://localhost:9099/p/" + pid.split("_")[-1],
                "source": "api", "payment_method": "qris",
                "payment": {"type": "qr", "qr_string": "00020101021226670016COM.KASERA.WWW011893600014036991530303UKE5204540053033605405" + str(amount) + "5802ID5905Kasera6007Jakarta6304A1B2"},
                "instructions": {"title": "Cara membayar dengan QRIS", "steps": [
                    "Buka aplikasi e-wallet atau mobile banking.",
                    "Pilih menu bayar dengan QRIS, lalu scan kode QR di halaman pembayaran.",
                    "Periksa nama merchant dan nominal, lalu konfirmasi pembayaran.",
                    "Pembayaran terkonfirmasi otomatis dalam beberapa detik."]},
                "expires_at": time.strftime("%Y-%m-%dT%H:%M:%S+07:00", time.gmtime(time.time() + 3600)),
                "paid_at": None, "created_at": time.strftime("%Y-%m-%dT%H:%M:%S+07:00", time.gmtime()),
            }
            STATE[pid] = rec
            return self._send(201, rec, {"Idempotency-Replayed": "false"})
        # test-only simulation endpoints
        if self.path.startswith("/__test/pay/") or self.path.startswith("/__test/expire/"):
            pid = self.path.rsplit("/", 1)[1]
            rec = STATE.get(pid)
            if not rec:
                return self._send(404, {"error": {"message": "unknown transaction"}})
            paid = self.path.startswith("/__test/pay/")
            event_type = "payment.paid" if paid else "payment.expired"
            rec["status"] = "succeeded" if paid else "expired"
            rec["paid_at"] = time.strftime("%Y-%m-%dT%H:%M:%S+07:00", time.gmtime()) if paid else None
            event = {
                "id": "evt_mock_" + hashlib.sha1((pid + event_type).encode()).hexdigest()[:10],
                "type": event_type, "livemode": rec.get("livemode", True),
                "created_at": time.strftime("%Y-%m-%dT%H:%M:%S+07:00", time.gmtime()),
                "data": {
                    "payment_request_id": pid, "external_id": rec["external_id"],
                    "merchant_ref": rec["merchant_ref"], "amount": rec["amount"],
                    "fee": rec["fee"], "net": rec["net"], "fee_bearer": "merchant",
                    "currency": "IDR", "customer": rec.get("customer", {}),
                    "paid_at": rec["paid_at"], "status": rec["status"],
                },
            }
            raw_event = json.dumps(event).encode()
            # deliver webhook to the local app
            import urllib.request
            req = urllib.request.Request(CALLBACK, data=raw_event, method="POST", headers={
                "Content-Type": "application/json",
                "Kasera-Signature-V1": sign_v1(raw_event, SECRET),
                "Kasera-Signature": hmac.new(SECRET.encode(), raw_event, hashlib.sha256).hexdigest(),
                "Kasera-Event-Id": event["id"],
            })
            try:
                with urllib.request.urlopen(req, timeout=10) as resp:
                    delivered = resp.status
            except Exception as exc:  # noqa: BLE001
                delivered = str(exc)
            return self._send(200, {"event": event_type, "webhook": delivered})
        return self._send(404, {"error": {"code": "not_found", "message": "unknown route"}})


if __name__ == "__main__":
    server = ThreadingHTTPServer(("127.0.0.1", 9099), Handler)
    print("mock kasera listening on 127.0.0.1:9099 (secret:", SECRET[:6] + "...)")  # noqa: T201
    server.serve_forever()
