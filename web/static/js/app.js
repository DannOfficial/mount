(() => {
  document.querySelectorAll('form').forEach((form) => {
    form.addEventListener('submit', (event) => {
      if (form.dataset.submitting === 'true') {
        event.preventDefault();
        return;
      }
      form.dataset.submitting = 'true';
      form.querySelectorAll('button[type="submit"], button:not([type])').forEach((button) => {
        if (!button.dataset.keepEnabled) {
          button.classList.add('is-submitting');
          button.setAttribute('aria-disabled', 'true');
        }
      });
      window.setTimeout(() => {
        delete form.dataset.submitting;
        form.querySelectorAll('.is-submitting').forEach((button) => {
          button.classList.remove('is-submitting');
          button.removeAttribute('aria-disabled');
        });
      }, 5000);
    });
  });
  const badge = document.querySelector('.notification-link span');
  if (badge && document.body.classList.contains('dashboard-page') && 'EventSource' in window) {
    const events = new EventSource('/api/v1/events');
    events.addEventListener('update', () => {
      const current = Number(badge.textContent || 0);
      badge.textContent = String(current + 1);
      const toast = document.createElement('div');
      toast.className = 'alert alert-success realtime-toast';
      toast.textContent = 'Ada pembaruan baru pada akun Anda.';
      document.querySelector('.main-content')?.prepend(toast);
      window.setTimeout(() => toast.remove(), 6000);
    });
    window.addEventListener('beforeunload', () => events.close());
  }
})();
(() => {
  // Isi track marquee: satu set konten harus >= lebar bar supaya loop
  // -50% -> 0 mulus. scrollWidth track tidak bisa dipakai karena CSS
  // min-width:100% menggelembungkan nilainya (penyebab teks tampak double).
  document.querySelectorAll('.marquee-track').forEach((track) => {
    const initial = Array.from(track.children);
    if (!initial.length) return;
    const bar = track.parentElement;
    const barWidth = bar ? bar.clientWidth : window.innerWidth;
    const probe = document.createElement('div');
    probe.className = track.className;
    probe.style.cssText = 'position:absolute;visibility:hidden;pointer-events:none;width:max-content;min-width:0';
    initial.forEach((node) => probe.appendChild(node.cloneNode(true)));
    (bar || document.body).appendChild(probe);
    const setWidth = probe.getBoundingClientRect().width || 1;
    probe.remove();
    let sets = 1;
    let guard = 0;
    while (setWidth * sets < barWidth + 80 && guard < 24) {
      initial.forEach((node) => track.appendChild(node.cloneNode(true)));
      sets += 1;
      guard += 1;
    }
    Array.from(track.children).forEach((node) => track.appendChild(node.cloneNode(true)));
  });
})();
(() => {
  const track = document.getElementById('bannerTrack');
  if (!track) return;
  const slides = track.querySelectorAll('.banner-slide');
  if (slides.length < 2) return;
  let index = 0;
  const go = (i) => {
    index = (i + slides.length) % slides.length;
    slides[index].scrollIntoView({ behavior: 'smooth', inline: 'start', block: 'nearest' });
  };
  const prev = document.querySelector('.banner-prev');
  const next = document.querySelector('.banner-next');
  prev?.addEventListener('click', () => { go(index - 1); resetTimer(); });
  next?.addEventListener('click', () => { go(index + 1); resetTimer(); });
  let timer = setInterval(() => go(index + 1), 6000);
  const resetTimer = () => { clearInterval(timer); timer = setInterval(() => go(index + 1), 6000); };
  track.addEventListener('touchstart', () => clearInterval(timer), { passive: true });
})();
(() => {
  const nav = document.getElementById('bottomNav');
  if (nav) {
    const path = location.pathname;
    const tabs = { beranda: /^\/$/, produk: /^\/(products|categories)/, transaksi: /^\/(transactions|orders)/, akun: /^\/(dashboard|wallet|profile|security|notifications|login|register)/ };
    let active = 'beranda';
    Object.keys(tabs).some((key) => { if (tabs[key].test(path)) { active = key; return true; } return false; });
    nav.querySelectorAll('a').forEach((link) => {
      if (link.dataset.nav === active) link.classList.add('active');
    });
  }
})();
(() => {
  const drawer = document.getElementById('sideDrawer');
  const backdrop = document.getElementById('drawerBackdrop');
  const burger = document.getElementById('hamburgerBtn');
  const closeBtn = document.getElementById('drawerClose');
  if (!drawer || !burger) return;
  function openDrawer() {
    drawer.classList.add('is-open');
    drawer.setAttribute('aria-hidden', 'false');
    burger.setAttribute('aria-expanded', 'true');
    if (backdrop) { backdrop.hidden = false; requestAnimationFrame(() => backdrop.classList.add('is-visible')); }
    document.body.classList.add('drawer-open');
  }
  function closeDrawer() {
    drawer.classList.remove('is-open');
    drawer.setAttribute('aria-hidden', 'true');
    burger.setAttribute('aria-expanded', 'false');
    if (backdrop) { backdrop.classList.remove('is-visible'); window.setTimeout(() => { backdrop.hidden = true; }, 220); }
    document.body.classList.remove('drawer-open');
  }
  burger.addEventListener('click', (event) => {
    event.stopPropagation();
    if (drawer.classList.contains('is-open')) closeDrawer(); else openDrawer();
  });
  closeBtn?.addEventListener('click', closeDrawer);
  backdrop?.addEventListener('click', closeDrawer);
  drawer.addEventListener('click', (event) => {
    if (event.target.closest('a') || event.target.closest('button')) closeDrawer();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && drawer.classList.contains('is-open')) closeDrawer();
  });
})();
(() => {
  const widget = document.getElementById('csWidget');
  const fab = document.getElementById('csFab');
  const menu = document.getElementById('csMenu');
  if (!widget || !fab || !menu) return;
  const storageKey = 'cs-widget-pos';
  let pos = null;
  try { pos = JSON.parse(localStorage.getItem(storageKey) || 'null'); } catch (e) { pos = null; }
  if (pos && typeof pos.x === 'number' && typeof pos.y === 'number') applyPos(pos.x, pos.y);
  function clamp(v, min, max) { return Math.max(min, Math.min(max, v)); }
  function applyPos(x, y) {
    const rect = widget.getBoundingClientRect();
    const w = 56, h = 56;
    const maxX = window.innerWidth - w - 8;
    const maxY = window.innerHeight - h - 8;
    const nx = clamp(x, 8, Math.max(8, maxX));
    const ny = clamp(y, 8, Math.max(8, maxY));
    widget.style.left = nx + 'px';
    widget.style.top = ny + 'px';
    widget.style.right = 'auto';
    widget.style.bottom = 'auto';
  }
  let suppressNextClick = false;
  document.addEventListener('click', (event) => {
    if (!suppressNextClick) return;
    suppressNextClick = false;
    event.preventDefault();
    event.stopPropagation();
  }, true);

  function popFab() {
    fab.classList.remove('fab-pop', 'fab-ripple');
    void fab.offsetWidth;
    fab.classList.add('fab-pop', 'fab-ripple');
    window.setTimeout(() => fab.classList.remove('fab-pop', 'fab-ripple'), 480);
  }

  function toastUnconfigured(channel) {
    let toast = document.getElementById('csToast');
    if (!toast) {
      toast = document.createElement('div');
      toast.id = 'csToast';
      toast.setAttribute('role', 'status');
      document.body.appendChild(toast);
    }
    const label = { whatsapp: 'WhatsApp', telegram: 'Telegram', instagram: 'Instagram', email: 'Email' }[channel] || channel;
    toast.textContent = 'Kontak ' + label + ' belum dikonfigurasi admin.';
    toast.classList.add('is-show');
    window.clearTimeout(toast._t);
    toast._t = window.setTimeout(() => toast.classList.remove('is-show'), 2200);
  }

  function syncExpanded() {
    fab.setAttribute('aria-expanded', menu.hidden ? 'false' : 'true');
  }
  syncExpanded();

  // Tempatkan menu agar tidak menutupi titik sentuh FAB: membuka ke bawah bila
  // ruang cukup, atau ke atas (fab tetap diam) bila FAB dekat dasar layar.
  function placeMenu() {
    const rect = fab.getBoundingClientRect();
    let mh = 0;
    try { mh = menu.offsetHeight || menu.scrollHeight || 0; } catch (e) { mh = 0; }
    if (!mh) mh = 300;
    const gap = 12;
    const spaceBelow = window.innerHeight - rect.bottom;
    const spaceAbove = rect.top;
    if (mh + gap + 12 > spaceBelow && spaceAbove > mh + gap) {
      widget.classList.add('cs-menu-up');
      widget.style.top = 'auto';
      widget.style.bottom = Math.max(8, window.innerHeight - rect.bottom) + 'px';
      widget.style.left = Math.max(8, rect.left) + 'px';
    } else {
      widget.classList.remove('cs-menu-up');
      widget.style.bottom = 'auto';
      widget.style.top = Math.max(8, rect.top) + 'px';
      widget.style.left = Math.max(8, rect.left) + 'px';
    }
  }
  function restoreWidgetPosition() {
    widget.classList.remove('cs-menu-up');
    if (pos && typeof pos.x === 'number' && typeof pos.y === 'number') {
      applyPos(pos.x, pos.y);
    } else {
      widget.style.top = '';
      widget.style.bottom = '';
      widget.style.left = '';
      widget.style.right = '';
    }
  }

  let dragged = false;
  let startY = 0, startX = 0, startLeft = 0, startTop = 0;
  let activePointer = null;
  fab.addEventListener('pointerdown', (event) => {
    if (event.button !== undefined && event.button !== 0 && event.pointerType === 'mouse') return;
    event.preventDefault();
    dragged = false;
    activePointer = event.pointerId;
    const rect = widget.getBoundingClientRect();
    startX = event.clientX; startY = event.clientY;
    startLeft = rect.left; startTop = rect.top;
    try { fab.setPointerCapture(event.pointerId); } catch (e) {}
  });
  fab.addEventListener('pointermove', (event) => {
    if (!fab.hasPointerCapture(event.pointerId)) return;
    const dx = event.clientX - startX;
    const dy = event.clientY - startY;
    if (!dragged && Math.hypot(dx, dy) < 6) return;
    dragged = true;
    fab.classList.add('is-dragging');
    applyPos(startLeft + dx, startTop + dy);
    if (!menu.hidden) placeMenu();
  });
  function finishGesture(save) {
    if (dragged) {
      suppressNextClick = true;
      window.setTimeout(() => { suppressNextClick = false; }, 350);
    }
    fab.classList.remove('is-dragging');
    if (save && dragged) {
      const rect = widget.getBoundingClientRect();
      try { localStorage.setItem(storageKey, JSON.stringify({ x: rect.left, y: rect.top })); } catch (e) {}
    }
  }
  fab.addEventListener('pointerup', (event) => {
    if (activePointer !== event.pointerId) return;
    activePointer = null;
    if (dragged) {
      finishGesture(true);
      popFab();
      return;
    }
    finishGesture(false);
    if (menu.hidden) {
      menu.hidden = false;
      placeMenu();
      // Kunci: tekan FAB TIDAK boleh menghantarnya ke menu (mis. "Halaman
      // Bantuan"). Klik sintetis setelah pointerup disupresi sesaat.
      suppressNextClick = true;
      window.setTimeout(() => { suppressNextClick = false; }, 450);
    } else {
      menu.hidden = true;
      restoreWidgetPosition();
    }
    syncExpanded();
    if (!menu.hidden) popFab();
  });
  fab.addEventListener('pointercancel', (event) => {
    if (activePointer !== event.pointerId) return;
    activePointer = null;
    finishGesture(dragged);
  });
  menu.addEventListener('click', (event) => {
    const link = event.target.closest('a');
    if (!link) return;
    popFab();
    if (link.hasAttribute('data-unconfigured')) {
      event.preventDefault();
      event.stopPropagation();
      toastUnconfigured(link.getAttribute('data-unconfigured') || 'kontak');
      return;
    }
    if (link.getAttribute('href') === '#') { event.preventDefault(); return; }
    window.setTimeout(() => { menu.hidden = true; syncExpanded(); }, 150);
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') return;
    if (!menu.hidden) { menu.hidden = true; restoreWidgetPosition(); syncExpanded(); }
  });
  document.addEventListener('click', (event) => {
    if (menu.hidden) return;
    if (widget.contains(event.target)) return;
    menu.hidden = true;
    restoreWidgetPosition();
    syncExpanded();
  });
})();
(() => {
  document.querySelectorAll('.topup-chip').forEach((chip) => {
    chip.addEventListener('click', () => {
      const target = document.getElementById('topupAmount');
      if (target) target.value = chip.dataset.amount || chip.textContent.trim();
      document.querySelectorAll('.topup-chip').forEach((item) => item.classList.remove('selected'));
      chip.classList.add('selected');
    });
  });
  const copyBtn = document.getElementById('copyReferral');
  if (copyBtn) {
    copyBtn.addEventListener('click', async () => {
      const code = document.getElementById('referralCode')?.textContent.trim() || '';
      try {
        await navigator.clipboard.writeText(code);
        copyBtn.textContent = 'Tersalin!';
        setTimeout(() => { copyBtn.textContent = 'Salin'; }, 1800);
      } catch (e) {
        prompt('Salin kode referral kamu:', code);
      }
    });
  }
})();
