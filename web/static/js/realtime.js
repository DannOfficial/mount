
(() => {
  if (!('EventSource' in window)) return;

  // ===== Toast notifikasi realtime =====
  // Satu host toast; pesan identik dalam 4 detik tidak diulang (mencegah
  // alert tampak dobel saat beberapa event datang bersamaan).
  const toastHost = () => document.querySelector('.main-content') || document.body;
  let lastToast = { message: '', at: 0 };
  const toast = (message, tone = 'info') => {
    const now = Date.now();
    if (message === lastToast.message && now - lastToast.at < 4000) return;
    lastToast = { message, at: now };
    const node = document.createElement('div');
    node.className = `alert alert-${tone === 'success' ? 'success' : tone === 'danger' ? 'danger' : 'info'} realtime-toast`;
    node.setAttribute('role', 'status');
    node.style.cssText = 'position:fixed;right:18px;bottom:18px;z-index:9998;max-width:340px;box-shadow:0 18px 44px rgba(0,0,0,.35)';
    node.textContent = message;
    toastHost().appendChild(node);
    window.setTimeout(() => node.remove(), 6000);
  };

  // ===== Util pemuatan ulang aman =====
  // 1) Jangan reload bila tab tidak terlihat atau admin sedang mengisi form.
  // 2) Buang parameter flash (?success=/?error=/?notice=) sebelum reload agar
  //    alert tidak muncul LAGI setelah muat ulang (penyebab alert "dobel").
  // 3) Beri jeda minimal 5 detik antar reload otomatis.
  const safeToRefresh = () => {
    if (document.visibilityState !== 'visible') return false;
    const active = document.activeElement;
    if (active && (active.tagName === 'INPUT' || active.tagName === 'SELECT' || active.tagName === 'TEXTAREA') && active.value) return false;
    return true;
  };

  const stripFlashParams = () => {
    try {
      const url = new URL(window.location.href);
      let changed = false;
      ['success', 'error', 'notice'].forEach((key) => {
        if (url.searchParams.has(key)) { url.searchParams.delete(key); changed = true; }
      });
      if (changed) window.history.replaceState(window.history.state, '', url.pathname + (url.searchParams.toString() ? '?' + url.searchParams.toString() : '') + url.hash);
    } catch (e) { /* abaikan */ }
  };

  let reloadTimer = null;
  let lastReloadAt = 0;
  const refreshSoon = (delay = 600) => {
    window.clearTimeout(reloadTimer);
    reloadTimer = window.setTimeout(() => {
      if (!safeToRefresh()) return;
      const now = Date.now();
      if (now - lastReloadAt < 5000) return;
      lastReloadAt = now;
      stripFlashParams();
      window.location.reload();
    }, delay);
  };

  const statusLabel = {
    order_created: 'dibuat',
    order_approved: 'disetujui',
    order_rejected: 'ditolak',
    payment_success: 'pembayaran diterima',
    payment_expired: 'waktu pembayaran habis',
    payment_failed: 'pembayaran gagal',
    order_processing: 'sedang diproses',
    order_success: 'selesai',
    order_failed: 'gagal',
    order_cancelled: 'dibatalkan',
    topup_success: 'saldo masuk'
  };

  // ===== Halaman pesanan pelanggan =====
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

  // ===== Halaman admin (Control Center) =====
  if (!document.body.classList.contains('admin-page')) return;
  const source = new EventSource('/admin/api/events');
  source.addEventListener('update', (event) => {
    let payload = {};
    try { payload = JSON.parse(event.data || '{}'); } catch { payload = {}; }
    if (payload.type === 'order') {
      const label = statusLabel[payload.event] || payload.event;
      toast(`Pesanan ${payload.order_number || ''} — ${label}.`, payload.event === 'payment_success' ? 'success' : 'info');
      // Muat ulang hanya bila halaman ini memang menampilkan data order
      // (daftar pesanan, detail, ringkasan) — bukan saat admin mengedit form.
      const path = location.pathname;
      const orderRelated = path === '/admin' || path === '/admin/' || path.startsWith('/admin/orders');
      if (orderRelated && safeToRefresh()) refreshSoon(1200);
    }
  });
  window.addEventListener('beforeunload', () => source.close());
})();
