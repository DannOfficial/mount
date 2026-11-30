(() => {
  const form = document.getElementById('homeTurnstileForm');
  const widget = document.getElementById('homeTurnstileWidget');
  const status = document.getElementById('homeTurnstileStatus');
  if (!form || !widget || !status) return;

  let widgetId = null;
  let token = '';
  let verifying = false;
  const say = (message, tone = 'muted') => {
    status.textContent = message;
    status.dataset.tone = tone;
  };

  // Server-side verification: the token is validated by /api/v1/site-challenge
  // before the gate ever opens. Auto-submit mirrors the native Cloudflare
  // challenge behaviour — once the widget passes, the page unlocks itself.
  const verify = async () => {
    if (!token || verifying) return;
    verifying = true;
    say('Memeriksa verifikasi…');
    try {
      const body = new URLSearchParams({ 'cf-turnstile-response': token });
      const response = await fetch('/api/v1/site-challenge', {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8' },
        credentials: 'same-origin',
        body
      });
      const result = await response.json().catch(() => ({}));
      if (!response.ok || !result.ok) throw new Error(result.error || 'Verifikasi gagal.');
      say('Verifikasi selesai. Membuka toko…', 'success');
      const gate = form.closest('.turnstile-gate');
      if (gate) {
        gate.setAttribute('aria-live', 'polite');
        gate.classList.add('is-verified');
        window.setTimeout(() => gate.remove(), 300);
      }
    } catch (error) {
      say(error.message || 'Verifikasi gagal. Silakan coba lagi.', 'danger');
      token = '';
      if (window.turnstile && widgetId !== null) window.turnstile.reset(widgetId);
    } finally {
      verifying = false;
    }
  };

  const render = () => {
    if (!window.turnstile || widget.dataset.rendered === 'true') return;
    widgetId = window.turnstile.render(widget, {
      sitekey: widget.dataset.sitekey,
      action: 'homepage',
      theme: 'dark',
      callback(value) {
        token = value;
        verify();
      },
      'expired-callback'() {
        token = '';
        say('Verifikasi kedaluwarsa. Silakan ulangi.', 'warning');
      },
      'error-callback'() {
        token = '';
        say('Widget gagal dimuat. Muat ulang halaman atau periksa koneksi.', 'danger');
      }
    });
    widget.dataset.rendered = 'true';
  };

  const script = document.createElement('script');
  script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
  script.async = true;
  script.defer = true;
  script.onload = render;
  script.onerror = () => say('Cloudflare Turnstile tidak dapat dimuat.', 'danger');
  document.head.appendChild(script);

  form.addEventListener('submit', (event) => {
    event.preventDefault();
    verify();
  });
})();
