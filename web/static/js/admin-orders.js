// admin-orders.js — perilaku khusus halaman pesanan admin.
// - Tombol "Lihat" kredensial: membuka nilai tersegel lewat endpoint
//   terproteksi (POST + CSRF), hasilnya hanya tampil 30 detik lalu
//   bermask kembali. Setiap reveal tercatat di audit log server.
(function () {
  'use strict';

  function readCSRF() {
    var input = document.querySelector('input[name="_csrf"]');
    if (input && input.value) return input.value;
    return readCookie('csrf_token');
  }

  function readCookie(name) {
    var parts = document.cookie.split(';');
    for (var i = 0; i < parts.length; i++) {
      var kv = parts[i].trim().split('=');
      if (kv[0] === name) return decodeURIComponent(kv.slice(1).join('='));
    }
    return '';
  }

  function maskAgain(cell) {
    cell.textContent = '••••••••';
  }

  document.addEventListener('click', function (event) {
    var button = event.target.closest('.reveal-cred');
    if (!button) return;
    event.preventDefault();
    var orderID = button.getAttribute('data-order');
    if (!orderID) return;
    var row = button.closest('tr');
    var cell = row ? row.querySelector('td[data-cred="1"]') : null;
    if (!cell) return;
    button.disabled = true;
    button.textContent = '...';
    var body = new URLSearchParams();
    body.set('_csrf', readCSRF());
    fetch('/admin/orders/' + orderID + '/credentials', {
      method: 'POST',
      headers: { 'X-Requested-With': 'fetch' },
      body: body,
      credentials: 'same-origin',
    })
      .then(function (res) {
        if (res.status === 204) return { credentials: {} };
        if (!res.ok) throw new Error('HTTP ' + res.status);
        return res.json();
      })
      .then(function (payload) {
        var values = Object.keys(payload.credentials || {}).map(function (key) {
          return payload.credentials[key];
        });
        if (!values.length) {
          button.textContent = 'Tidak ada';
          return;
        }
        cell.textContent = values.join(' · ');
        button.textContent = 'Sembunyikan';
        var timer = setTimeout(function () {
          maskAgain(cell);
          button.textContent = 'Lihat';
          button.disabled = false;
        }, 30000);
        button.addEventListener('click', function () {
          clearTimeout(timer);
        }, { once: true });
      })
      .catch(function () {
        button.textContent = 'Gagal';
        button.disabled = false;
      });
  });
})();
