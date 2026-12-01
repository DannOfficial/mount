(function () {
  'use strict';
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
  fetch('/admin/payouts/products', { credentials: 'same-origin' })
    .then(function (r) { return r.json(); })
    .then(function (data) {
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
        select.innerHTML = '<option value="">Gagal memuat — cek koneksi ke hotelmurah.com</option>';
      }
      updatePrice();
    })
    .catch(function () {
      select.innerHTML = '<option value="">Gagal memuat — cek koneksi ke hotelmurah.com</option>';
    });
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
})();
