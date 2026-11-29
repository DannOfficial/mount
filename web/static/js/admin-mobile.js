// MOUNT STORE — Admin mobile helpers.
// Mengubah tabel admin (.responsive-table table) menjadi kartu bertumpuk
// di layar sempit: setiap <td> diberi data-label dari <th> kolomnya,
// lalu CSS (app.css) menampilkan label tersebut saat mobile.
(() => {
  function labelTables() {
    document.querySelectorAll('.responsive-table table').forEach((table) => {
      const headers = Array.from(table.querySelectorAll('thead th')).map((th) => (th.textContent || '').trim());
      if (!headers.length) return;
      table.querySelectorAll('tbody tr').forEach((tr) => {
        const cells = tr.querySelectorAll('td');
        if (cells.length !== headers.length) return; // colspan rows: biarkan
        cells.forEach((td, index) => {
          if (!headers[index]) return;
          td.setAttribute('data-label', headers[index]);
        });
      });
    });
  }
  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', labelTables, { once: true });
  } else {
    labelTables();
  }
})();
