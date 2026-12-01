(() => {
  const form = document.getElementById('checkoutForm');
  if (!form) return;
  const previewModal = document.getElementById('previewModal');
  const previewGrid = document.getElementById('previewGrid');
  const previewConfirm = document.getElementById('previewConfirm');
  const previewCancel = document.getElementById('previewCancel');
  const previewSubmit = document.getElementById('previewSubmit');
  const accountModal = document.getElementById('accountModal');
  const accountNickname = document.getElementById('accountNickname');
  const accountGrid = document.getElementById('accountGrid');
  const accountClose = document.getElementById('accountClose');
  const checkerBtn = document.getElementById('checkoutChecker');
  const inline = document.getElementById('checkerInline');
  const checkerType = document.getElementById('checkerType')?.value || '';
  // Gerbang "cek ID dulu": akun ML wajib terverifikasi sebelum order dibuat.
  let accountVerified = false;
  let checkerFails = 0;
  const CHECKER_MAX_FAILS = 3;
  let autoCheckTimer = null;
  const pinModal = document.getElementById('pinModal');
  const pinBoxes = document.querySelectorAll('.pin-otp input');
  const pinError = document.getElementById('pinError');
  const productId = form.querySelector('[name="product_id"]')?.value || '';
  const voucherInput = document.getElementById('voucherInput');
  const voucherApply = document.getElementById('voucherApply');
  const voucherFeedback = document.getElementById('voucherFeedback');
  const csrfField = form.querySelector('[name="_csrf"]');
  const hasPIN = document.getElementById('hasPinFlag')?.value === '1';
  const denomRadios = Array.from(form.querySelectorAll('input[name="denomination"]'));
  const productIdField = form.querySelector('[name="product_id"]');
  const sumProduct = document.getElementById('sumProduct');
  const sumPrice = document.getElementById('sumPrice');
  const sumFee = document.getElementById('sumFee');
  const sumFeeRow = document.getElementById('sumFeeRow');
  const sumTotal = document.getElementById('sumTotal');
  const methodRows = Array.from(form.querySelectorAll('.wt-method-row'));
  let methodInput = form.querySelector('[name="payment_method"]');
  if (!methodInput) {
    methodInput = document.createElement('input');
    methodInput.type = 'hidden';
    methodInput.name = 'payment_method';
    methodInput.value = 'gateway';
    form.appendChild(methodInput);
  }
  let pinInput = form.querySelector('[name="pin"]');
  if (!pinInput) {
    pinInput = document.createElement('input');
    pinInput.type = 'hidden';
    pinInput.name = 'pin';
    form.appendChild(pinInput);
  }
  let appliedVoucher = { code: '', discount: 0, valid: false };
  async function revalidateVoucher(code, options) {
    const opts = options || {};
    if (!code) {
      appliedVoucher = { code: '', discount: 0, valid: false };
      renderTotals();
      return;
    }
    const body = new URLSearchParams();
    body.set('code', code);
    body.set('product_id', form.querySelector('[name="product_id"]')?.value || productId);
    if (csrfField) body.set('_csrf', csrfField.value);
    try {
      const response = await fetch('/api/v1/voucher/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/x-www-form-urlencoded', 'Accept': 'application/json' },
        body: body.toString()
      });
      const data = await response.json();
      if (data.valid) {
        appliedVoucher = { code, discount: Number(data.discount) || 0, valid: true };
        if (voucherFeedback && !opts.silent) {
          voucherFeedback.textContent = 'Voucher ' + code + ' aktif — hemat ' + money(appliedVoucher.discount);
          voucherFeedback.className = 'voucher-feedback ok';
        } else if (voucherFeedback && opts.silent) {
          voucherFeedback.textContent = 'Voucher ' + code + ' diperbarui — hemat ' + money(appliedVoucher.discount);
          voucherFeedback.className = 'voucher-feedback ok';
        }
      } else {
        appliedVoucher = { code: '', discount: 0, valid: false };
        if (voucherFeedback) {
          voucherFeedback.textContent = (opts.reason ? opts.reason + ' — ' : '') + (data.error || 'Voucher tidak dapat digunakan.');
          voucherFeedback.className = 'voucher-feedback err';
        }
        if (voucherInput) voucherInput.value = '';
      }
    } catch (error) {
      if (voucherFeedback && !opts.silent) {
        voucherFeedback.textContent = 'Gagal memeriksa voucher: ' + error.message;
        voucherFeedback.className = 'voucher-feedback err';
      }
    }
    renderTotals();
  }
  function input(name) {
    return form.querySelector('[data-checkout="' + name + '"]');
  }
  function basePrice() {
    const reseller = document.getElementById('resellerPrice')?.value;
    const base = Number(document.getElementById('basePrice')?.value || 0);
    if (reseller) {
      const resellerNum = Number(reseller);
      if (resellerNum > 0 && base > 0) return Math.round(resellerNum * (base / originalBase()));
    }
    return base || null;
  }
  function originalBase() {
    const checked = denomRadios.find((r) => r.checked);
    if (checked) return Number(checked.dataset.price) || Number(document.getElementById('basePrice')?.value || 0);
    return Number(document.getElementById('basePrice')?.value || 0);
  }
  function methodFee(total) {
    const row = methodRows.find((r) => r.querySelector('input:checked'));
    if (!row) return 0;
    const input = row.querySelector('input');
    const flat = Number(input.dataset.feeFlat || input.dataset.fee || 0);
    const percent = Number(input.dataset.feePercent || 0);
    return Math.ceil(flat + total * (percent / 100));
  }
  function money(number) {
    return 'Rp ' + Number(number || 0).toLocaleString('id-ID');
  }
  function currentTotal() {
    const base = originalBase();
    if (!base) return null;
    let total = base - appliedVoucher.discount;
    if (total < 1) total = 1;
    return total + methodFee(total);
  }
  function selectedMethodName() {
    const row = methodRows.find((r) => r.querySelector('input:checked'));
    if (!row) return 'Payment gateway';
    const input = row.querySelector('input');
    if (input.value === 'wallet') return 'Saldo MOUNT STORE';
    return row.querySelector('.wt-method-name')?.textContent.trim() || 'Payment gateway';
  }
  function selectedMethod() {
    return methodInput.value || 'gateway';
  }
  function renderTotals() {
    const totalEl = document.querySelector('.checkout-total strong');
    if (totalEl) totalEl.textContent = money(currentTotal());
    const checked = denomRadios.find((r) => r.checked);
    if (checked && sumProduct) sumProduct.textContent = checked.dataset.name || sumProduct.textContent;
    if (sumPrice) sumPrice.textContent = money(originalBase());
    const base = originalBase();
    if (!base) return;
    const net = Math.max(1, base - appliedVoucher.discount);
    const fee = methodFee(net);
    if (sumFee && sumFeeRow) {
      sumFee.textContent = money(fee);
      sumFeeRow.hidden = fee === 0;
    }
    if (sumTotal) sumTotal.textContent = money(net + fee);
    document.querySelectorAll('.wt-method-total-price').forEach((el) => {
      const flat = Number(el.dataset.feeFlat || 0);
      const percent = Number(el.dataset.feePercent || 0);
      el.textContent = money(net + Math.ceil(flat + net * (percent / 100)));
    });
    const discountEl = document.getElementById('discountLine');
    if (discountEl) {
      discountEl.hidden = !appliedVoucher.valid;
      if (appliedVoucher.valid) discountEl.textContent = 'Diskon voucher: -' + money(appliedVoucher.discount);
    }
  }
  voucherApply?.addEventListener('click', () => {
    const code = (voucherInput?.value || '').trim().toUpperCase();
    if (!code) {
      if (voucherFeedback) { voucherFeedback.textContent = 'Masukkan kode voucher dulu.'; voucherFeedback.className = 'voucher-feedback err'; }
      return;
    }
    voucherApply.classList.add('is-loading');
    revalidateVoucher(code).finally(() => voucherApply.classList.remove('is-loading'));
  });
  const methodCards = document.querySelectorAll('.pay-method');
  methodCards.forEach((card) => {
    card.addEventListener('click', () => {
      methodCards.forEach((item) => item.classList.remove('selected'));
      card.classList.add('selected');
      const radio = card.querySelector('input[type="radio"]');
      if (radio) {
        radio.checked = true;
        methodInput.value = radio.value;
      }
    });
  });
  const checkedRadio = document.querySelector('.pay-method input:checked');
  const checkedCard = checkedRadio?.closest('.pay-method');
  if (checkedCard) checkedCard.classList.add('selected');
  if (checkedRadio) methodInput.value = checkedRadio.value;
  function selectDenomination(radio) {
    denomRadios.forEach((r) => r.closest('.wt-denom')?.classList.toggle('is-selected', r === radio));
    if (productIdField) productIdField.value = radio.value;
    const baseField = document.getElementById('basePrice');
    if (baseField) baseField.value = radio.dataset.price;
    const reseller = document.getElementById('resellerPrice');
    if (reseller) reseller.value = '';
    if (appliedVoucher.valid && appliedVoucher.code) {
      revalidateVoucher(appliedVoucher.code, { silent: true, reason: 'Nominal berubah' });
    } else {
      renderTotals();
    }
  }
  denomRadios.forEach((radio) => {
    radio.addEventListener('change', () => { if (radio.checked) selectDenomination(radio); });
    if (radio.checked) radio.checked = true;
  });
  methodRows.forEach((row) => {
    row.addEventListener('click', () => {
      methodRows.forEach((r) => r.classList.remove('is-selected'));
      row.classList.add('is-selected');
      const input = row.querySelector('input[type="radio"]');
      if (input) input.checked = true;
      const value = input ? input.value : 'gateway';
      if (value.startsWith('gateway:')) {
        methodInput.value = value.split(':')[1];
        const walletRadio = form.querySelector('[name="pay_method_choice"][value="wallet"]');
        if (walletRadio) walletRadio.checked = false;
        const gatewayRadio = form.querySelector('[name="pay_method_choice"][value="gateway"]');
        if (gatewayRadio) gatewayRadio.checked = true;
      } else if (value === 'wallet') {
        const gatewayChips = form.querySelectorAll('[name="pay_method_choice"]');
        gatewayChips.forEach((g) => { if (g.value.startsWith('gateway:')) g.checked = false; });
        methodInput.value = 'wallet';
      }
      renderTotals();
    });
    if (row.querySelector('input:checked')) row.classList.add('is-selected');
  });
  const initialChecked = methodRows.find((r) => r.querySelector('input:checked'));
  if (initialChecked) {
    const v = initialChecked.querySelector('input').value;
    if (v.startsWith('gateway:')) methodInput.value = v.split(':')[1];
  }
  if (!initialChecked) {
    const firstGateway = form.querySelector('[name="pay_method_choice"][value^="gateway:"]');
    if (firstGateway) {
      firstGateway.checked = true;
      methodInput.value = firstGateway.value.split(':')[1];
      firstGateway.closest('.wt-method-row')?.classList.add('is-selected');
    }
  }
  const firstDenom = denomRadios.find((r) => r.checked) || denomRadios[0];
  if (firstDenom && !firstDenom.checked) { firstDenom.checked = true; selectDenomination(firstDenom); }
  document.querySelectorAll('.topup-chip').forEach((chip) => {
    chip.addEventListener('click', () => {
      const target = document.getElementById('topupAmount');
      if (target) target.value = chip.dataset.amount || chip.textContent.trim();
      document.querySelectorAll('.topup-chip').forEach((item) => item.classList.remove('selected'));
      chip.classList.add('selected');
    });
  });
  function fieldLabels() {
    const labels = {};
    form.querySelectorAll('label').forEach((label) => {
      const field = label.querySelector('input[data-checkout]');
      if (!field) return;
      const text = label.textContent.replace('*', '').trim();
      labels[field.dataset.checkout] = text;
    });
    return labels;
  }
  function fillPreview() {
    const labels = fieldLabels();
    previewGrid.replaceChildren();
    const checkedDenom = denomRadios.find((r) => r.checked);
    const productName = (checkedDenom && checkedDenom.dataset.name) || document.querySelector('.checkout-hero h2')?.textContent || '';
    const addRow = (key, value) => {
      if (value === '' || value == null) return;
      const dt = document.createElement('dt');
      dt.textContent = key;
      const dd = document.createElement('dd');
      dd.textContent = value;
      previewGrid.append(dt, dd);
    };
    addRow('Produk', productName);
    form.querySelectorAll('[data-checkout]').forEach((fieldEl) => {
      const name = fieldEl.dataset.checkout;
      if (name === 'email' || name === 'phone') {
        addRow(name === 'email' ? 'Email' : 'WhatsApp', fieldEl.value.trim());
      } else {
        addRow(labels[name] || name, fieldEl.value.trim());
      }
    });
    if (appliedVoucher.valid) {
      addRow('Voucher', appliedVoucher.code);
      addRow('Diskon', '-' + money(appliedVoucher.discount));
    }
    const total = currentTotal();
    if (total != null) {
      addRow('Metode bayar', selectedMethodName());
      addRow('Total', money(total));
    }
  }
  function openPreview() {
    if (!form.reportValidity()) return;
    // Cek ID dulu (id + zone id) sebelum pesanan joki/topup ML dibuat.
    if (checkerType === 'ml' && input('user_id') && input('zone_id') && !accountVerified) {
      if (checkerFails < CHECKER_MAX_FAILS) {
        if (inline) {
          inline.hidden = false;
          inline.textContent = 'Cek akun dulu ya — isi User ID & Zone ID lalu tekan "Cek Data Akun".';
          inline.className = 'checker-inline-result err';
          inline.scrollIntoView({ behavior: 'smooth', block: 'center' });
        }
        if (checkerBtn && !checkerBtn.classList.contains('is-loading')) {
          checkerBtn.classList.add('is-pulse');
          setTimeout(() => checkerBtn.classList.remove('is-pulse'), 1600);
        }
        return;
      }
      if (inline) {
        inline.hidden = false;
        inline.textContent = 'Lanjut tanpa verifikasi (server game sedang tidak merespons). Data tetap dicek admin sebelum diproses.';
        inline.className = 'checker-inline-result ok';
      }
    }
    if (selectedMethod() === 'wallet') {
      const balance = Number(document.getElementById('userBalance')?.value || 0);
      const total = currentTotal() || 0;
      if (balance < total) {
        if (voucherFeedback) { voucherFeedback.textContent = 'Saldo tidak cukup. Top up saldo dulu atau pilih metode lain.'; voucherFeedback.className = 'voucher-feedback err'; }
        return;
      }
    }
    fillPreview();
    previewModal.hidden = false;
    document.body.classList.add('modal-open');
  }
  function closePreview() {
    previewModal.hidden = true;
    document.body.classList.remove('modal-open');
  }
  function collectPin() {
    let pin = '';
    pinBoxes.forEach((box) => { pin += box.value.trim(); });
    return pin;
  }
  function clearPin() {
    pinBoxes.forEach((box) => { box.value = ''; });
    if (pinError) pinError.textContent = '';
  }
  function openPin() {
    if (!pinModal) { form.requestSubmit(); return; }
    clearPin();
    pinModal.hidden = false;
    document.body.classList.add('modal-open');
    pinBoxes[0]?.focus();
  }
  function closePin() {
    if (pinModal) pinModal.hidden = true;
    document.body.classList.remove('modal-open');
  }
  function submitForm() {
    if (appliedVoucher.valid && voucherInput) voucherInput.value = appliedVoucher.code;
    form.requestSubmit();
  }
  previewSubmit?.addEventListener('click', openPreview);
  previewCancel?.addEventListener('click', closePreview);
  previewModal?.addEventListener('click', (event) => { if (event.target === previewModal) closePreview(); });
  document.addEventListener('keydown', (event) => { if (event.key === 'Escape') { closePreview(); closePin(); } });
  previewConfirm?.addEventListener('click', () => {
    if (selectedMethod() === 'wallet' && hasPIN) {
      closePreview();
      openPin();
      return;
    }
    previewConfirm.classList.add('is-loading');
    submitForm();
  });
  pinBoxes.forEach((box, index) => {
    box.addEventListener('input', () => {
      box.value = box.value.replace(/\D/g, '').slice(0, 1);
      if (box.value && index < pinBoxes.length - 1) pinBoxes[index + 1].focus();
    });
    box.addEventListener('keydown', (event) => {
      if (event.key === 'Backspace' && !box.value && index > 0) pinBoxes[index - 1].focus();
    });
  });
  document.getElementById('pinConfirm')?.addEventListener('click', () => {
    const pin = collectPin();
    if (pin.length !== 6) {
      if (pinError) pinError.textContent = 'PIN harus 6 digit.';
      return;
    }
    pinInput.value = pin;
    closePin();
    submitForm();
  });
  document.getElementById('pinCancel')?.addEventListener('click', closePin);
  pinModal?.addEventListener('click', (event) => { if (event.target === pinModal) closePin(); });
  function fillAccount(data) {
    accountNickname.textContent = data.nickname || data.username || data.customer_name || data.carrier || data.riot_id || data.phone || '—';
    accountGrid.replaceChildren();
    const labels = { id: 'ID Akun', zone: 'Zone ID', nickname: 'Nickname', country: 'Negara', region: 'Region', level: 'Level', rank: 'Rank', source: 'Sumber Data', user_id: 'User ID', riot_id: 'Riot ID', phone: 'Nomor HP', carrier: 'Operator', customer_no: 'No. Pelanggan', customer_name: 'Nama Pelanggan', denom: 'Denom', segment: 'Segmen', verified: 'Terverifikasi' };
    Object.keys(data).forEach((key) => {
      if (data[key] === undefined || data[key] === null || data[key] === '') return;
      const dt = document.createElement('dt');
      dt.textContent = labels[key] || key;
      const dd = document.createElement('dd');
      dd.textContent = String(data[key]);
      accountGrid.append(dt, dd);
    });
    accountModal.hidden = false;
    document.body.classList.add('modal-open');
    if (inline) {
      inline.hidden = false;
      const where = data.country || data.region || '';
      inline.textContent = 'Data terverifikasi: ' + (data.nickname || data.customer_name || data.carrier || data.riot_id || data.username || '-') + (where ? ' (' + where + ')' : '');
      inline.className = 'checker-inline-result ok';
    }
  }
  accountClose?.addEventListener('click', () => {
    accountModal.hidden = true;
    document.body.classList.remove('modal-open');
  });
  async function runChecker(showModal) {
    if (!checkerType) return false;
    const region = document.getElementById('checkerRegion')?.value.trim() || '';
    const payload = { type: checkerType, region };
    if (checkerType === 'ml') {
      const explicitForm = !!input('user_id');
      let userID, zoneID;
      if (explicitForm) {
        userID = input('user_id')?.value.trim() || input('server_id')?.value.trim();
        zoneID = input('zone_id')?.value.trim() || input('zone')?.value.trim();
      } else {
        userID = input('id')?.value.trim() || input('server_id')?.value.trim();
        zoneID = input('other_id')?.value.trim() || input('zone_id')?.value.trim() || input('zone')?.value.trim();
      }
      if (!userID || !zoneID) {
        if (!showModal && inline) { inline.hidden = false; inline.textContent = 'Lengkapi User ID dan Zone ID dulu ya.'; inline.className = 'checker-inline-result err'; return false; }
        alert('Isi User ID dan Zone ID dulu ya.');
        return false;
      }
      payload.user_id = userID;
      payload.zone_id = zoneID;
    } else if (checkerType === 'ff') {
      const userID = input('user_id')?.value.trim() || input('id')?.value.trim();
      if (!userID) { alert('Isi User ID dulu ya.'); return false; }
      payload.user_id = userID;
    } else if (checkerType === 'roblox') {
      const username = input('username')?.value.trim() || input('id')?.value.trim();
      if (!username) { alert('Isi username dulu ya.'); return false; }
      payload.username = username;
    } else if (checkerType === 'genshin' || checkerType === 'hok') {
      const userID = input('user_id')?.value.trim() || input('uid')?.value.trim() || input('id')?.value.trim();
      if (!userID) { alert('Isi UID / User ID dulu ya.'); return false; }
      payload.user_id = userID;
    } else if (checkerType === 'valorant') {
      const riotID = input('username')?.value.trim() || input('id')?.value.trim();
      if (!riotID) { alert('Isi Riot ID (#tagline) dulu ya.'); return false; }
      payload.username = riotID;
    } else if (checkerType === 'pln') {
      const customer = input('customer_no')?.value.trim() || input('id')?.value.trim();
      if (!customer) { alert('Isi nomor pelanggan / ID meter dulu ya.'); return false; }
      payload.customer_no = customer;
    } else if (checkerType === 'ewallet') {
      const phone = input('phone')?.value.trim() || input('id')?.value.trim();
      if (!phone) { alert('Isi nomor HP tujuan dulu ya.'); return false; }
      payload.phone = phone;
    } else {
      return false;
    }
    checkerBtn?.classList.add('is-loading');
    if (inline && !accountVerified) { inline.hidden = false; inline.textContent = 'Mengecek akun di server game...'; inline.className = 'checker-inline-result'; }
    try {
      const response = await fetch('/api/v1/check-username', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', 'Accept': 'application/json' },
        body: JSON.stringify(payload)
      });
      const body = await response.json();
      if (!response.ok || body.error) {
        accountVerified = false;
        checkerFails++;
        if (inline) { inline.hidden = false; inline.textContent = body.error || 'Akun tidak ditemukan — periksa kembali ID & Zone ID.'; inline.className = 'checker-inline-result err'; }
        return false;
      }
      accountVerified = true;
      checkerFails = 0;
      if (showModal) {
        fillAccount(body.data || {});
      } else if (inline) {
        const data = body.data || {};
        inline.hidden = false;
        inline.textContent = 'Akun terverifikasi: ' + (data.nickname || data.username || '-') + ' — silakan lanjut.';
        inline.className = 'checker-inline-result ok';
      }
      return true;
    } catch (error) {
      accountVerified = false;
      checkerFails++;
      if (inline) { inline.hidden = false; inline.textContent = 'Koneksi bermasalah: ' + error.message; inline.className = 'checker-inline-result err'; }
      return false;
    } finally {
      checkerBtn?.classList.remove('is-loading');
    }
  }
  checkerBtn?.addEventListener('click', () => runChecker(true));
  // Auto "cek id dulu": begitu User ID + Zone ID terisi, verifikasi jalan sendiri.
  ['user_id', 'zone_id', 'server_id', 'zone'].forEach((name) => {
    const field = input(name);
    if (!field) return;
    field.addEventListener('input', () => {
      if (autoCheckTimer) clearTimeout(autoCheckTimer);
      autoCheckTimer = setTimeout(() => {
        const uid = input('user_id') || input('id');
        const zid = input('zone_id') || input('zone');
        const hasBoth = checkerType === 'ml'
          ? (input('user_id')?.value.trim() && input('zone_id')?.value.trim())
          : (uid?.value.trim() && (!zid || zid?.value.trim()));
        if (hasBoth) runChecker(false);
      }, 900);
    });
  });
  document.querySelectorAll('.wt-collapse-head').forEach((head) => {
    head.addEventListener('click', () => head.parentElement.classList.toggle('is-open'));
  });
  renderTotals();
})();
