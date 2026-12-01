(() => {
  'use strict';
  const status = document.getElementById('gateStatus');
  const fail = document.getElementById('gateFail');
  const widgetHost = document.getElementById('gateWidget');
  const retryButton = document.getElementById('gateRetry');
  if (!status || !widgetHost || !retryButton) return;

  const next = widgetHost.dataset.next || '/';
  const spinner = document.querySelector('.cf-spinner');
  const subText = document.querySelector('.cf-sub');
  let token = '';
  let verifying = false;
  let widgetId = null;
  let rendered = false;

  function say(message) {
    status.textContent = message;
  }
  function showFailure(message) {
    if (spinner) spinner.style.display = 'none';
    fail.textContent = message;
    fail.classList.add('is-visible');
    retryButton.classList.add('is-visible');
    say('Verifikasi keamanan butuh perhatian Anda');
    if (subText) subText.textContent = 'Pastikan JavaScript dan cookie aktif, lalu muat ulang.';
  }
  function restoreCleanURL() {
    try {
      const clean = window.__cfCleanURL;
      if (clean && window.history && window.history.replaceState) {
        window.history.replaceState(null, '', clean);
      }
    } catch (e) {}
  }
  function verify() {
    if (!token || verifying) return;
    verifying = true;
    retryButton.classList.remove('is-visible');
    say('Memeriksa verifikasi Anda ke server…');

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
      say('Verifikasi berhasil. Membuka toko…');
      restoreCleanURL();
      window.setTimeout(() => window.location.replace(result.redirect || next || '/'), 300);
    }).catch(error => {
      token = '';
      verifying = false;
      showFailure(error.message || 'Verifikasi gagal. Silakan coba lagi.');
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
        theme: 'light',
        'refresh-expired': 'auto',
        callback(value) {
          token = value || '';
          if (token) verify();
          else say('Token verifikasi kosong. Silakan ulangi.');
        },
        'timeout-callback'() {
          token = '';
          verifying = false;
          say('Verifikasi kedaluwarsa. Coba lagi…');
          try { window.turnstile.reset(widgetId); } catch (_) {}
        },
        'error-callback'() {
          token = '';
          verifying = false;
          showFailure('Pembuatan tantangan gagal (jaringan/adblock). Muat ulang halaman.');
        }
      });
      rendered = true;
      // Tantangan managed Cloudflare: mulai dengan spinner, widget interaktif
      // baru muncul setelah jeda singkat bila perlu interaksi manusia.
      say('Memeriksa apakah koneksi situs aman');
    } catch (error) {
      showFailure('Gagal merender verifikasi: ' + (error && error.message ? error.message : error));
    }
  }

  function loadTurnstile() {
    if (window.turnstile && typeof window.turnstile.render === 'function') {
      window.setTimeout(renderWidget, 1200);
      return;
    }
    const script = document.createElement('script');
    script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?onload=__cfGateTurnstileReady&render=explicit';
    script.async = true;
    script.defer = true;
    window.__cfGateTurnstileReady = () => {
      window.setTimeout(renderWidget, 1200);
    };
    script.onerror = () => showFailure('Gagal memuat API Cloudflare. Periksa koneksi atau matikan pemblokir iklan.');
    document.head.appendChild(script);
  }

  retryButton.addEventListener('click', () => {
    fail.classList.remove('is-visible');
    retryButton.classList.remove('is-visible');
    if (spinner) spinner.style.display = '';
    say('Memeriksa apakah koneksi situs aman');
    token = '';
    verifying = false;
    rendered = false;
    if (window.turnstile && widgetId !== null) {
      try { window.turnstile.reset(widgetId); } catch (_) {}
      window.setTimeout(renderWidget, 600);
    } else {
      loadTurnstile();
    }
  });

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', loadTurnstile, { once: true });
  } else {
    loadTurnstile();
  }
})();
