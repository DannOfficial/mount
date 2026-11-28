(() => {
  const fields = Array.from(document.querySelectorAll('.cf-turnstile'));
  if (!fields.length) return;

  const state = new WeakMap();

  const setStatus = (field, message, tone = 'muted') => {
    let status = state.get(field)?.status;
    if (!status) {
      status = document.createElement('small');
      status.className = 'form-hint turnstile-status';
      field.after(status);
      if (!state.has(field)) state.set(field, { status });
      else state.get(field).status = status;
    }
    status.textContent = message;
    status.dataset.tone = tone;
  };

  const renderFields = () => {
    fields.forEach((field) => {
      if (field.dataset.rendered === 'true') return;
      const form = field.closest('form');
      const widgetState = { status: field.parentElement.querySelector('.turnstile-status') };
      state.set(field, widgetState);
      try {
        widgetState.id = window.turnstile.render(field, {
          sitekey: field.dataset.sitekey,
          action: field.dataset.action,
          theme: 'dark',
          callback: () => setStatus(field, 'Verifikasi selesai.', 'success'),
          'expired-callback': () => setStatus(field, 'Verifikasi kedaluwarsa. Sentuh widget untuk mengulang.', 'warning'),
          'error-callback': () => setStatus(field, 'Verifikasi gagal dimuat. Periksa koneksi lalu muat ulang halaman.', 'danger'),
        });
        field.dataset.rendered = 'true';
      } catch {
        setStatus(field, 'Verifikasi Cloudflare tidak dapat dimuat.', 'danger');
      }
      form?.addEventListener('submit', (event) => {
        const token = field.querySelector('input[name="cf-turnstile-response"]')?.value;
        if (!token) {
          event.preventDefault();
          setStatus(field, 'Selesaikan verifikasi Cloudflare sebelum mengirim form.', 'warning');
          if (widgetState.id && window.turnstile) window.turnstile.reset(widgetState.id);
        }
      });
    });
  };

  const load = () => {
    if (window.turnstile) {
      renderFields();
      return;
    }
    const script = document.createElement('script');
    script.src = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';
    script.async = true;
    script.defer = true;
    script.onload = renderFields;
    script.onerror = () => fields.forEach((field) => setStatus(field, 'Verifikasi Cloudflare tidak dapat dimuat.', 'danger'));
    document.head.appendChild(script);
  };

  load();
})();
