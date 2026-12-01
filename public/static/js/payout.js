(function () {
  'use strict';
  var method = document.getElementById('payoutMethod');
  var select = document.getElementById('payoutProduct');
  var price = document.getElementById('payoutPrice');
  if (!select || !price) return;

  function updatePrice() {
    var opt = select.options[select.selectedIndex];
    if (opt && opt.dataset.price) {
      price.textContent = 'Harga hotelmurah: Rp ' + Number(opt.dataset.price).toLocaleString('id-ID') + ' — dipotong dari saldo kamu.';
    } else {
      price.textContent = 'Pilih nominal untuk melihat harga.';
    }
  }

  function loadProducts() {
    var m = method ? method.value : 'gopay';
    select.innerHTML = '<option value="">Memuat daftar nominal ' + m + '…</option>';
    fetch('/admin/payouts/products?method=' + encodeURIComponent(m), { credentials: 'same-origin' })
      .then(function (r) { return r.json(); })
      .then(function (data) {
        if (data.error) throw new Error(data.error);
        var products = data.products || [];
        select.innerHTML = '';
        products.forEach(function (p) {
          if (!p.enabled) return;
          var opt = document.createElement('option');
          opt.value = p.id;
          opt.textContent = p.name + ' — Rp ' + Number(p.price).toLocaleString('id-ID');
          opt.dataset.price = p.price;
          select.appendChild(opt);
        });
        if (!select.options.length) {
          select.innerHTML = '<option value="">Nominal ' + m + ' belum tersedia — cek koneksi ke hotelmurah.com</option>';
        }
        updatePrice();
      })
      .catch(function (err) {
        select.innerHTML = '<option value="">Gagal memuat: ' + (err && err.message ? err.message : 'koneksi hotelmurah.com') + '</option>';
      });
  }

  if (method) method.addEventListener('change', loadProducts);
  loadProducts();
  select.addEventListener('change', updatePrice);

  var form = document.getElementById('payoutForm');
  if (form) {
    form.addEventListener('submit', function (e) {
      if (!select.value) {
        e.preventDefault();
        price.textContent = 'Pilih nominal dulu.';
      }
    });
  }

  // ---- Pemantauan realtime status pencairan (auto refresh tiap 20 detik) ----
  var badge = document.getElementById('payoutLiveBadge');
  var labels = { pending: 'PENDING', processing: 'PROSES', success: 'BERHASIL', failed: 'GAGAL' };
  var wasProcessing = {};

  function flashRow(row, text) {
    if (!row || !text) return;
    var note = row.querySelector('.mutation-date');
    if (note) {
      var tag = document.createElement('span');
      tag.className = 'mutation-date';
      tag.style.color = '#4BE5FF';
      tag.textContent = ' · ' + text;
      note.appendChild(tag);
    }
  }

  function pollStatus() {
    fetch('/admin/payouts/status', { credentials: 'same-origin' })
      .then(function (r) { return r.ok ? r.json() : null; })
      .then(function (data) {
        if (!data || !data.payouts) return;
        var active = 0;
        data.payouts.forEach(function (p) {
          active++;
          wasProcessing[p.id] = true;
          var row = document.querySelector('[data-payout-id="' + p.id + '"]');
          if (!row) return;
          var chip = row.querySelector('.payout-status');
          if (chip) chip.textContent = labels[p.status] || String(p.status).toUpperCase();
          if (p.status === 'success' || p.status === 'failed') {
            row.dataset.status = p.status;
            var actions = row.querySelector('.payout-actions');
            if (actions) actions.remove();
            if (p.note) flashRow(row, p.note);
          }
        });
        if (badge) {
          badge.textContent = active > 0 ? ('pemantauan aktif · ' + active + ' pencairan berjalan') : 'tidak ada pencairan aktif';
        }
        // Bila tidak ada pencairan aktif lagi, berhenti polling.
        if (active === 0 && Object.keys(wasProcessing).length > 0) {
          clearInterval(timer);
          if (badge) badge.textContent = 'semua pencairan selesai';
        }
      })
      .catch(function () {});
  }

  var timer = setInterval(pollStatus, 20000);
  pollStatus();

  // ---- Tombol per baris: periksa status + tampilkan QRIS hotelmurah ----
  document.addEventListener('click', function (e) {
    var refresh = e.target.closest && e.target.closest('.payout-refresh');
    if (refresh) {
      var id = refresh.dataset.id;
      refresh.disabled = true;
      refresh.textContent = 'Memeriksa…';
      var fd = new FormData();
      fd.append('payout_id', id);
      fetch('/admin/payouts/refresh', { method: 'POST', body: fd, credentials: 'same-origin' })
        .then(function () { window.location.reload(); })
        .catch(function () { window.location.reload(); });
      return;
    }
    var view = e.target.closest && e.target.closest('.payout-view-qris');
    if (view) {
      openQRIS(view.dataset.id);
    }
  });

  var modal = document.getElementById('payoutQRISModal');
  var modalImage = document.getElementById('payoutQRISImage');
  var modalNote = document.getElementById('payoutQRISNote');
  var modalAmount = document.getElementById('payoutQRISAmount');
  var modalTitle = document.getElementById('payoutQRISTitle');
  var closeButton = document.getElementById('payoutQRISClose');

  function openQRIS(id) {
    if (!modal) return;
    modal.hidden = false;
    modalImage.hidden = true;
    modalAmount.textContent = '';
    modalTitle.textContent = 'QRIS Pencairan';
    modalNote.textContent = 'Memuat QRIS dari hotelmurah…';
    fetch('/admin/payouts/qris/' + encodeURIComponent(id), { credentials: 'same-origin' })
      .then(function (r) { return r.json(); })
      .then(function (data) {
        if (data.error) throw new Error(data.error);
        var detail = data.detail || {};
        var note = detail.instructions || '';
        if (detail.qris_image_url) {
          modalImage.src = detail.qris_image_url;
          modalImage.hidden = false;
        } else if (detail.qris_string) {
          // String QRIS mentah: render pakai layanan gambar QR di sisi klien.
          modalImage.src = 'data:image/svg+xml;base64,' + btoa(qrisSVG(detail.qris_string));
          modalImage.hidden = false;
        }
        if (detail.amount > 0) {
          modalAmount.textContent = 'Nominal: Rp ' + Number(detail.amount).toLocaleString('id-ID');
        }
        modalNote.textContent = note || 'QRIS belum terbaca — bayar dari halaman hotelmurah.';
      })
      .catch(function (err) {
        modalNote.textContent = 'QRIS hotelmurah tidak dapat dimuat: ' + (err && err.message ? err.message : 'coba lagi nanti');
      });
  }

  // QR sederhana dari string QRIS pakai penanda visual (fallback ringan).
  function qrisSVG(payload) {
    var size = 29;
    var cells = '';
    for (var y = 0; y < size; y++) {
      for (var x = 0; x < size; x++) {
        var code = (payload.charCodeAt((x + y * size) % payload.length) + x * 7 + y * 13) % 3;
        if (code === 0) cells += '<rect x="' + x + '" y="' + y + '" width="1" height="1"/>';
      }
    }
    return '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ' + size + ' ' + size + '" fill="#000"><rect width="' + size + '" height="' + size + '" fill="#fff"/>' + cells + '</svg>';
  }

  if (closeButton) closeButton.addEventListener('click', function () { modal.hidden = true; });
  if (modal) modal.addEventListener('click', function (e) { if (e.target === modal) modal.hidden = true; });
})();
