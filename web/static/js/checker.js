(() => {
  const form = document.querySelector('.checker-form');
  if (!form) return;
  const submit = document.getElementById('checkerSubmit');
  const modal = document.getElementById('checkerModal');
  const modalNickname = document.getElementById('modalNickname');
  const modalGrid = document.getElementById('modalGrid');
  const modalClose = document.getElementById('modalClose');
  const modalCheckout = document.getElementById('modalCheckoutLink');
  const gameType = form.dataset.type;

  function field(name) {
    return form.querySelector('[data-field="' + name + '"]');
  }

  function rows(target, data) {
    target.replaceChildren();
    const labels = {
      id: 'ID Akun', zone: 'Zone ID', nickname: 'Nickname', country: 'Negara',
      country_code: 'Kode Negara', region: 'Region', level: 'Level', rank: 'Rank',
      source: 'Sumber Data', verified: 'Terverifikasi', user_id: 'User ID'
    };
    Object.keys(data).forEach((key) => {
      if (data[key] === undefined || data[key] === null || data[key] === '') return;
      const dt = document.createElement('dt');
      dt.textContent = labels[key] || key;
      const dd = document.createElement('dd');
      const value = String(data[key]);
      dd.textContent = key === 'verified' && (value === 'true' || value === '1') ? 'Ya' : value;
      target.append(dt, dd);
    });
  }

  function openModal(data) {
    if (!modal) return;
    modalNickname.textContent = data.nickname || data.username || '—';
    rows(modalGrid, data);
    const params = new URLSearchParams();
    if (gameType === 'ml') { params.set('type', 'ml'); params.set('user_id', data.id); params.set('zone', data.zone); }
    if (gameType === 'ff') { params.set('type', 'ff'); params.set('user_id', data.id); }
    if (gameType === 'roblox') { params.set('type', 'roblox'); params.set('username', data.nickname); }
    modalCheckout.href = '/products';
    modal.hidden = false;
    document.body.classList.add('modal-open');
  }

  function closeModal() {
    if (!modal) return;
    modal.hidden = true;
    document.body.classList.remove('modal-open');
  }

  modalClose?.addEventListener('click', closeModal);
  modal?.addEventListener('click', (event) => { if (event.target === modal) closeModal(); });
  document.addEventListener('keydown', (event) => { if (event.key === 'Escape') closeModal(); });

  async function runCheck() {
    const payload = { type: gameType, region: 'global' };
    if (gameType === 'ml') {
      const userID = field('user_id')?.value.trim();
      const zoneID = field('zone_id')?.value.trim();
      if (!userID || !zoneID) { alert('Isi User ID dan Zone ID dulu ya.'); return; }
      payload.user_id = userID;
      payload.zone_id = zoneID;
    } else if (gameType === 'ff') {
      const userID = field('user_id')?.value.trim();
      if (!userID) { alert('Isi User ID Free Fire dulu ya.'); return; }
      payload.user_id = userID;
    } else if (gameType === 'roblox') {
      const username = field('username')?.value.trim();
      if (!username) { alert('Isi username Roblox dulu ya.'); return; }
      payload.username = username;
    }
    submit.classList.add('is-loading');
    submit.setAttribute('aria-disabled', 'true');
    try {
      const response = await fetch('/api/v1/check-username', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
        body: JSON.stringify(payload)
      });
      const body = await response.json();
      if (!response.ok || body.error) {
        alert(body.error || 'Akun tidak ditemukan. Periksa kembali ID kamu.');
        return;
      }
      openModal(body.data || {});
    } catch (error) {
      alert('Koneksi bermasalah: ' + error.message);
    } finally {
      submit.classList.remove('is-loading');
      submit.removeAttribute('aria-disabled');
    }
  }

  submit?.addEventListener('click', runCheck);
  form.addEventListener('submit', (event) => { event.preventDefault(); runCheck(); });
  form.querySelectorAll('input').forEach((input) => {
    input.addEventListener('keydown', (event) => { if (event.key === 'Enter') { event.preventDefault(); runCheck(); } });
  });
})();
