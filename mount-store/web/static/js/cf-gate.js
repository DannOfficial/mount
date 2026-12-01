(() => {
  'use strict';
  const status = document.getElementById('gateStatus');
  const widgetHost = document.getElementById('gateWidget');
  const retryButton = document.getElementById('gateRetry');
  if (!status || !widgetHost || !retryButton) return;

  const next = widgetHost.dataset.next || '/';
  let token = '';
  let verifying = false;
  let widgetId = null;
  let rendered = false;

  function say(message, tone = 'muted') {
    status.textContent = message;
    status.dataset.tone = tone;
  }

  function showFailure(message) {
    say(message, 'danger');
    retryButton.classList.add('is-visible');
  }

  function verify() {
    if (!token || verifying) return;
    verifying = true;
    retryButton.classList.remove('is-visible');
    say('Token diterima. Memeriksa verifikasi ke server…');

    const body = new URLSearchParams();
    body.set('cf-turnstile-response', token);
    body.set('next', next);

    fetch('/cf/verify', {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8' },
      credentials: 'same-origin',
      cache: 'no-store',
      body: body.toString()
    }).then(async response => {
      const result = await response.json().catch(() => ({}));
      if (!response.ok || !result.ok) {
        throw new Error(result.error || 'Verifikasi ditolak server (HTTP ' + response.status + ').');
      }
      return result;
    }).then(result => {
      say('Verifikasi berhasil. Membuka toko…', 'success');
      window.setTimeout(() => window.location.replace(result.redirect || next || '/'), 300);
    }).catch(error => {
      token = '';
      verifying = false;
      say(error.message || 'Verifikasi gagal. Silakan coba lagi.', 'danger');
      if (window.turnstile && widgetId !== null) {
        try { window.turnstile.reset(widgetId); } catch (_) {}
      }
    });
  }

  function renderWidget() {
    if (rendered) return;
    if (!window.turnstile || typeof window.turnstile.render !== 'function') {
      showFailure('API Cloudflare tidak tersedia. Periksa koneksi ke challenges.cloudflare.com.');
      return;
    }
    const sitekey = (widgetHost.dataset.sitekey || '').trim();
    if (!sitekey) {
      showFailure('Site Key Cloudflare belum dikonfigurasi pada server.');
      return;
    }
    try {
      widgetId = window.turnstile.render(widgetHost, {
        sitekey,
        action: 'homepage',
        theme: 'dark',
        'refresh-expired': 'auto',
        callback(value) {
          token = value || '';
          if (token) verify();
          else say('Token verifikasi kosong. Silakan ulangi.', 'warning');
        },
        'expired-callback'() {
          token = '';
          verifying = false;
          say('Verifikasi kedaluwarsa. Selesaikan kembali kotak verifikasi.', 'warning');
        },
        'error-callback'(code) {
          token = '';
          verifying = false;
          showFailure('Widget Cloudflare gagal dijalankan' + (code ? ' (kode ' + code + ')' : '') + '. Periksa hostname, Site Key, atau pemblokir script.');
        },
        'unsupported-callback'() {
          showFailure('Browser ini tidak mendukung verifikasi Cloudflare.');
        }
      });
      rendered = true;
      widgetHost.dataset.rendered = 'true';
      say('Selesaikan verifikasi Cloudflare untuk melanjutkan.');
    } catch (error) {
      showFailure('Widget Turnstile gagal ditampilkan: ' + (error.message || 'kesalahan tidak diketahui'));
    }
  }

  function loadTurnstile() {
    if (window.turnstile && typeof window.turnstile.render === 'function') {
      renderWidget();
      return;
    }
    if (document.querySelector('script[data-mount-turnstile="true"]')) return;
    const script = document.createElement('script');
    script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
    script.async = true;
    script.defer = true;
    script.dataset.mountTurnstile = 'true';
    script.onload = () => {
      if (window.turnstile && typeof window.turnstile.render === 'function') renderWidget();
      else showFailure('Script Cloudflare dimuat, tetapi API Turnstile tidak ditemukan.');
    };
    script.onerror = () => showFailure('Script Cloudflare diblokir atau gagal dimuat. Periksa koneksi dan Content Security Policy.');
    document.head.appendChild(script);
  }

  retryButton.addEventListener('click', () => {
    retryButton.classList.remove('is-visible');
    if (window.turnstile && widgetId !== null) {
      try { window.turnstile.remove(widgetId); } catch (_) {}
    }
    widgetId = null;
    rendered = false;
    widgetHost.innerHTML = '';
    widgetHost.removeAttribute('data-rendered');
    say('Memuat ulang widget Cloudflare…');
    loadTurnstile();
  });

  loadTurnstile();
  window.setTimeout(() => {
    if (!rendered && !retryButton.classList.contains('is-visible')) {
      showFailure('Turnstile belum berhasil muncul. Periksa koneksi ke challenges.cloudflare.com.');
    }
  }, 10000);
})();
