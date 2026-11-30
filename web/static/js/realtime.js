/* MOUNT STORE realtime layer.
 *
 * - Order/payment pages (data-order-id on <body>) stream live status changes
 *   for that one order: when Kasera confirms (or expires) a payment, the page
 *   refreshes itself — no polling, no manual reload.
 * - Admin pages stream /admin/api/events: every order event shows a toast and
 *   safely refreshes the page when the admin is not typing.
 */
(() => {
  if (!('EventSource' in window)) return;

  const toast = (message, tone = 'info') => {
    const host = document.querySelector('.main-content') || document.body;
    const node = document.createElement('div');
    node.className = `alert alert-${tone === 'success' ? 'success' : tone === 'danger' ? 'danger' : 'info'} realtime-toast`;
    node.setAttribute('role', 'status');
    node.style.cssText = 'position:fixed;right:18px;bottom:18px;z-index:9998;max-width:340px;box-shadow:0 18px 44px rgba(0,0,0,.35)';
    node.textContent = message;
    host.appendChild(node);
    window.setTimeout(() => node.remove(), 6000);
  };

  const safeToRefresh = () => {
    if (document.visibilityState !== 'visible') return false;
    const active = document.activeElement;
    if (active && (active.tagName === 'INPUT' || active.tagName === 'SELECT' || active.tagName === 'TEXTAREA') && active.value) return false;
    return true;
  };

  let reloadTimer = null;
  const refreshSoon = (delay = 600) => {
    window.clearTimeout(reloadTimer);
    reloadTimer = window.setTimeout(() => window.location.reload(), delay);
  };

  const statusLabel = {
    order_created: 'dibuat',
    payment_success: 'pembayaran diterima',
    payment_expired: 'waktu pembayaran habis',
    payment_failed: 'pembayaran gagal',
    order_processing: 'sedang diproses',
    order_success: 'selesai',
    order_failed: 'gagal',
    order_cancelled: 'dibatalkan',
    topup_success: 'saldo masuk'
  };

  // --- Customer: live order + payment page -------------------------------
  const orderID = document.body.dataset.orderId;
  if (orderID) {
    const source = new EventSource(`/api/v1/orders/${encodeURIComponent(orderID)}/events`);
    source.addEventListener('update', (event) => {
      try {
        const payload = JSON.parse(event.data || '{}');
        if (payload.order_id && payload.order_id !== orderID) return;
        const label = statusLabel[payload.event] || 'diperbarui';
        toast(`Pesanan ${payload.order_number || ''}: ${label}.`, payload.event === 'payment_success' ? 'success' : 'info');
        if (payload.event !== 'order_created') refreshSoon(800);
      } catch { refreshSoon(800); }
    });
    window.addEventListener('beforeunload', () => source.close());
    return;
  }

  // --- Admin console ------------------------------------------------------
  if (!document.body.classList.contains('admin-page')) return;
  const source = new EventSource('/admin/api/events');
  source.addEventListener('update', (event) => {
    let payload = {};
    try { payload = JSON.parse(event.data || '{}'); } catch { payload = {}; }
    if (payload.type === 'order') {
      const label = statusLabel[payload.event] || payload.event;
      toast(`Pesanan ${payload.order_number || ''} — ${label}.`, payload.event === 'payment_success' ? 'success' : 'info');
      if (safeToRefresh()) refreshSoon(1200);
    } else if (payload.type === 'notification') {
      // notification events are handled by app.js badge logic
    }
  });
  window.addEventListener('beforeunload', () => source.close());
})();
