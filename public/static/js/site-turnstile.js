(() => {
  const form = document.getElementById('homeTurnstileForm');
  const widget = document.getElementById('homeTurnstileWidget');
  const submit = document.getElementById('homeTurnstileSubmit');
  const status = document.getElementById('homeTurnstileStatus');
  if (!form || !widget || !submit || !status) return;

  let widgetId = null;
  let token = '';
  const say = (message, tone = 'muted') => {
    status.textContent = message;
    status.dataset.tone = tone;
  };

  const render = () => {
    if (!window.turnstile || widget.dataset.rendered === 'true') return;
    widgetId = window.turnstile.render(widget, {
      sitekey: widget.dataset.sitekey,
      action: 'homepage',
      theme: 'dark',
      callback(value) {
        token = value;
        submit.disabled = false;
        say('Verifikasi selesai. Tekan tombol untuk mengonfirmasi.', 'success');
      },
      'expired-callback'() {
        token = '';
        submit.disabled = true;
        say('Verifikasi kedaluwarsa. Silakan ulangi.', 'warning');
      },
      'error-callback'() {
        token = '';
        submit.disabled = true;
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

  form.addEventListener('submit', async (event) => {
    event.preventDefault();
    if (!token) {
      say('Selesaikan verifikasi terlebih dahulu.', 'warning');
      return;
    }
    submit.disabled = true;
    say('Memeriksa token keamanan…');
    try {
      const body = new URLSearchParams({ 'cf-turnstile-response': token });
      const response = await fetch('/api/v1/site-challenge', {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8' },
        credentials: 'same-origin',
        body
      });
      const result = await response.json();
      if (!response.ok || !result.ok) throw new Error(result.error || 'Verifikasi gagal.');
      say('Verification complete. Redirecting to the store…', 'success');
      const challenge = form.closest('.turnstile-home-card');
      if (challenge) {
        challenge.setAttribute('aria-live', 'polite');
        challenge.classList.add('is-verified');
        window.setTimeout(() => challenge.remove(), 350);
      }
    } catch (error) {
      say(error.message || 'Verifikasi gagal. Silakan coba lagi.', 'danger');
      token = '';
      if (window.turnstile && widgetId !== null) window.turnstile.reset(widgetId);
    } finally {
      if (document.body.contains(form)) submit.disabled = !token;
    }
  });
})();
