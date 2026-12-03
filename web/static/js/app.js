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
  // ===== Marquee running text (model rangkaian / train) =====
  // Server merender setiap item SATU kali. JS memastikan setiap item hanya
  // tampil SEKALI pada satu waktu:
  //  - Rangkaian item >= lebar bar  -> [T][T], loop mulus tanpa jeda: salinan
  //    item berikutnya masuk viewport hanya setelah salinan sebelumnya keluar.
  //  - Rangkaian item < lebar bar   -> satu sweep per siklus (masuk kanan,
  //    keluar kiri) TANPA duplikat — inilah perbaikan bug "teks dobel".
  // Kecepatan admin = detik untuk satu lebar layar melintas.
  const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');

  function speedPerSetOf(track) {
    const raw = parseFloat(getComputedStyle(track).getPropertyValue('--speed'));
    return isFinite(raw) && raw >= 5 ? raw : 28;
  }

  function buildMarquee(track) {
    if (track.dataset.marqueeReady === '1') return;
    const original = Array.from(track.children).filter((n) => !n.dataset.marqueeClone);
    if (!original.length) return;

    const bar = track.parentElement;
    if (!bar) return;
    if (reducedMotion.matches) return; // tanpa animasi -> tanpa penggandaan

    // Ukur lebar rangkaian dari layout ASLI track (offsetLeft/offsetWidth) —
    // bebas dari tipuan min-width:100% dan tetap benar setelah webfont aktif
    // karena posisi dihitung ulang saat rebuild (fonts.ready).
    const first = original[0];
    const last = original[original.length - 1];
    const trainW = Math.max(1, last.offsetLeft + last.offsetWidth - first.offsetLeft);
    const barW = bar.clientWidth || window.innerWidth;
    const gap = 28; // harus sama dengan gap CSS .marquee-track

    const core = window.MSMarqueeCore;
    const speed = speedPerSetOf(track);
    const pxPerSec = Math.max(20, barW / speed);

    track.dataset.marqueeReady = '1';
    track.style.animation = 'none';
    if (trainW >= barW) {
      // Rangkaian penuh: gandakan SEMUA anak tepat sekali -> [T][T].
      Array.from(track.children).forEach((node) => {
        const clone = node.cloneNode(true);
        clone.dataset.marqueeClone = '1';
        track.appendChild(clone);
      });
      // Shift presisi: jarak node ke pertama ke awal salinan (mencakup gap).
      const kids = Array.from(track.children);
      const shift = Math.max(1, kids[kids.length] && kids[original.length] ? kids[original.length].offsetLeft - kids[0].offsetLeft : trainW + gap);
      const duration = core ? core.durationSeconds(speed, shift / barW) : (shift / pxPerSec);
      track._marqueeAnim = track.animate(
        [{ transform: 'translateX(0)' }, { transform: 'translateX(-' + shift + 'px)' }],
        { duration: duration * 1000, iterations: Infinity, easing: 'linear' }
      );
    } else {
      // Rangkaian pendek: satu sweep per siklus, kedua ujung kosong sehingga
      // lompatan antar siklus tak terlihat. Tidak ada duplikat teks.
      const shift = trainW + gap;
      const travel = barW + shift;
      const duration = core ? core.durationSeconds(speed, travel / barW) : (travel / pxPerSec);
      track._marqueeAnim = track.animate(
        [{ transform: 'translateX(' + barW + 'px)' }, { transform: 'translateX(-' + shift + 'px)' }],
        { duration: duration * 1000, iterations: Infinity, easing: 'linear' }
      );
    }
    track._marqueeTrainW = trainW;
  }

  function resetMarquee(track) {
    if (track._marqueeAnim) { track._marqueeAnim.cancel(); track._marqueeAnim = null; }
    track.style.animation = '';
    Array.from(track.children).forEach((n) => { if (n.dataset.marqueeClone) n.remove(); });
    delete track.dataset.marqueeReady;
    delete track._marqueeTrainW;
  }

  const rebuildAll = () => {
    document.querySelectorAll('.marquee-track').forEach((track) => {
      resetMarquee(track);
      buildMarquee(track);
    });
  };
  rebuildAll();
  // Webfont (Google Fonts) bisa aktif SETELAH fonts.ready resolve — lebar teks
  // berubah dan mode rangkaian bisa bergeser. rebuildIfChanged hanya bekerja
  // bila lebar rangkaian benar-benar berubah (aman dipanggil berulang).
  const rebuildIfChanged = () => {
    document.querySelectorAll('.marquee-track').forEach((track) => {
      const originals = Array.from(track.children).filter((n) => !n.dataset.marqueeClone);
      if (!originals.length) return;
      const first = originals[0];
      const last = originals[originals.length - 1];
      const trainW = Math.max(1, last.offsetLeft + last.offsetWidth - first.offsetLeft);
      if (trainW !== track._marqueeTrainW) {
        resetMarquee(track);
        buildMarquee(track);
      }
    });
  };
  if (document.fonts && document.fonts.load) {
    // Muat font marquee secara EKSPLISIT — fonts.load menunggu font benar-benar
    // tersedia berapa pun lamanya, jadi rebuild pasti terjadi setelah font aktif.
    Promise.all([
      document.fonts.load('400 11px "DM Sans"'),
      document.fonts.load('700 11px "DM Sans"'),
    ]).catch(() => {}).then(() => setTimeout(rebuildIfChanged, 60));
  }
  [600, 1500, 3200, 6000].forEach((delay) => setTimeout(rebuildIfChanged, delay));

  // Rebuild saat resize mengubah mode penuh<->pendek (debounce).
  let resizeTimer = null;
  window.addEventListener('resize', () => {
    window.clearTimeout(resizeTimer);
    resizeTimer = window.setTimeout(() => {
      document.querySelectorAll('.marquee-track').forEach((track) => {
        if (!track.dataset.marqueeReady) { buildMarquee(track); return; }
        const bar = track.parentElement;
        if (!bar) return;
        const originals = Array.from(track.children).filter((n) => !n.dataset.marqueeClone);
        if (!originals.length) return;
        const first = originals[0];
        const last = originals[originals.length - 1];
        const trainW = Math.max(1, last.offsetLeft + last.offsetWidth - first.offsetLeft);
        if (trainW !== track._marqueeTrainW) { resetMarquee(track); buildMarquee(track); }
      });
    }, 250);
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

(() => {
  // Salin nomor telepon pelanggan di detail pesanan admin.
  document.addEventListener('click', async (event) => {
    const button = event.target.closest('.copy-phone');
    if (!button) return;
    const phone = button.dataset.phone || '';
    if (!phone) return;
    const original = button.textContent;
    try {
      await navigator.clipboard.writeText(phone);
      button.textContent = 'Tersalin!';
    } catch (e) {
      prompt('Salin nomor ini:', phone);
    }
    window.setTimeout(() => { button.textContent = original; }, 1600);
  });
})();

/* Kategori dropdown di navbar (storefront) — toggle klik, tutup saat klik luar/Escape. */
(function () {
  "use strict";
  var dropdown = document.getElementById("navCategories");
  if (!dropdown) return;
  var toggle = dropdown.querySelector(".nav-dropdown-toggle");
  var menu = dropdown.querySelector(".nav-dropdown-menu");
  if (!toggle || !menu) return;
  function setOpen(open) {
    dropdown.classList.toggle("is-open", open);
    menu.hidden = !open;
    toggle.setAttribute("aria-expanded", open ? "true" : "false");
  }
  toggle.addEventListener("click", function (event) {
    event.stopPropagation();
    setOpen(menu.hidden);
  });
  document.addEventListener("click", function (event) {
    if (!dropdown.contains(event.target)) setOpen(false);
  });
  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape") setOpen(false);
  });
})();
