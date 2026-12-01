(() => {
  function labelTables() {
    document.querySelectorAll('.responsive-table table').forEach((table) => {
      const headers = Array.from(table.querySelectorAll('thead th')).map((th) => (th.textContent || '').trim());
      if (!headers.length) return;
      table.querySelectorAll('tbody tr').forEach((tr) => {
        const cells = tr.querySelectorAll('td');
        if (cells.length !== headers.length) return;
        cells.forEach((td, index) => {
          if (!headers[index]) return;
          td.setAttribute('data-label', headers[index]);
        });
      });
    });
  }
  function markActiveNav() {
    const path = window.location.pathname;
    document.querySelectorAll('.admin-mobile-nav, .admin-sidebar').forEach((nav) => {
      let best = null;
      nav.querySelectorAll('a').forEach((link) => {
        const href = link.getAttribute('href');
        if (!href || !href.startsWith('/admin')) return;
        if (href === path || (href !== '/admin' && path.startsWith(href + ''))) {
          if (!best || href.length > best.getAttribute('href').length) best = link;
        }
      });
      if (best) {
        best.classList.add('is-active');
        best.setAttribute('aria-current', 'page');
        // Strip pill fixed: pastikan pill aktif terlihat (scroll horizontal internal).
        if (nav.classList.contains('admin-mobile-nav')) {
          window.setTimeout(() => {
            try { best.scrollIntoView({ block: 'nearest', inline: 'center', behavior: 'smooth' }); } catch (e) { nav.scrollLeft = best.offsetLeft - 14; }
          }, 60);
        }
      }
    });
  }
  function confirmForms() {
    document.querySelectorAll('form[data-confirm]').forEach((form) => {
      form.addEventListener('submit', (event) => {
        if (!window.confirm(form.getAttribute('data-confirm'))) event.preventDefault();
      });
    });
  }
  function boot() {
    labelTables();
    markActiveNav();
    confirmForms();
  }
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', boot, { once: true });
  } else {
    boot();
  }
})();
