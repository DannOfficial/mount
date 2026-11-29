// MOUNT STORE — Dashboard charts (vanilla, tanpa library eksternal).
// Membaca data dari elemen <script type="application/json" id="...">
// dan menggambar grafik SVG ringan: tren garis/area, batang horizontal,
// dan donut. Aman terhadap CSP (self) karena tanpa CDN.
(() => {
  const PALETTE = ['#357cff', '#4be5ff', '#46dca0', '#f6c760', '#ff7089', '#a78bfa'];

  function el(tag, attrs) {
    const node = document.createElementNS('http://www.w3.org/2000/svg', tag);
    for (const key in attrs) node.setAttribute(key, attrs[key]);
    return node;
  }

  function fmtMoney(n) {
    const num = Number(n || 0);
    if (num >= 1e9) return 'Rp' + (num / 1e9).toFixed(1).replace('.0', '') + ' M';
    if (num >= 1e6) return 'Rp' + (num / 1e6).toFixed(1).replace('.0', '') + ' jt';
    if (num >= 1e3) return 'Rp' + Math.round(num / 1e3) + ' rb';
    return 'Rp' + num;
  }

  // ---- Tren harian: area + garis + sumbu ----
  function drawTrend(container, points) {
    const w = 640, h = 220, pad = { t: 16, r: 14, b: 30, l: 52 };
    const svg = el('svg', { viewBox: `0 0 ${w} ${h}`, class: 'chart-svg', role: 'img', 'aria-label': 'Grafik pendapatan 14 hari' });
    const innerW = w - pad.l - pad.r, innerH = h - pad.t - pad.b;
    const max = Math.max(...points.map((p) => Math.max(p.revenue, 0)), 1);
    const stepX = innerW / Math.max(points.length - 1, 1);
    const y = (v) => pad.t + innerH - (v / max) * innerH;
    const x = (i) => pad.l + i * stepX;

    // garis bantu horizontal (4 level)
    for (let g = 0; g <= 4; g++) {
      const gy = pad.t + (innerH / 4) * g;
      svg.appendChild(el('line', { x1: pad.l, x2: w - pad.r, y1: gy, y2: gy, class: 'chart-grid' }));
      svg.appendChild(Object.assign(el('text', { x: pad.l - 8, y: gy + 4, class: 'chart-axis-text', 'text-anchor': 'end' }), { textContent: fmtMoney(max - (max / 4) * g) }));
    }
    // area + garis
    const line = points.map((p, i) => `${x(i).toFixed(1)},${y(p.revenue).toFixed(1)}`).join(' ');
    const area = `${pad.l},${pad.t + innerH} ${line} ${x(points.length - 1)},${pad.t + innerH}`;
    svg.appendChild(el('polygon', { points: area, class: 'chart-area' }));
    svg.appendChild(el('polyline', { points: line, class: 'chart-line' }));
    // titik + label tanggal (tiap 2 hari)
    points.forEach((p, i) => {
      svg.appendChild(el('circle', { cx: x(i), cy: y(p.revenue), r: 3, class: 'chart-dot' }));
      if (i % 2 === 0) {
        const label = p.day.slice(5).replace('-', '/');
        svg.appendChild(Object.assign(el('text', { x: x(i), y: h - 8, class: 'chart-axis-text', 'text-anchor': 'middle' }), { textContent: label }));
      }
    });
    container.appendChild(svg);
  }

  // ---- Batang horizontal (produk/kategori terlaris) ----
  function drawBars(container, slices, valueFmt) {
    const w = 640, rowH = 34, pad = { t: 6, r: 90, b: 6, l: 8 };
    const h = pad.t + pad.b + Math.max(slices.length, 1) * rowH;
    const svg = el('svg', { viewBox: `0 0 ${w} ${h}`, class: 'chart-svg', role: 'img' });
    const max = Math.max(...slices.map((s) => s.value), 1);
    slices.forEach((slice, index) => {
      const gy = pad.t + index * rowH;
      const barW = Math.max(((w - pad.l - pad.r) * slice.value) / max, 3);
      svg.appendChild(el('rect', { x: pad.l, y: gy + 6, width: w - pad.l - pad.r, height: 18, rx: 9, class: 'chart-bar-track' }));
      svg.appendChild(el('rect', { x: pad.l, y: gy + 6, width: barW, height: 18, rx: 9, class: 'chart-bar', style: `fill:${PALETTE[index % PALETTE.length]}` }));
      const label = String(slice.label || '').slice(0, 22);
      svg.appendChild(Object.assign(el('text', { x: pad.l + barW + 10, y: gy + 20, class: 'chart-bar-label' }), { textContent: `${label} (${valueFmt(slice.value)})` }));
    });
    container.appendChild(svg);
  }

  // ---- Donut (status pesanan) ----
  function drawDonut(container, slices) {
    const size = 200, r = 74, cx = size / 2, cy = size / 2, stroke = 26;
    const total = slices.reduce((sum, s) => sum + s.value, 0) || 1;
    const svg = el('svg', { viewBox: `0 0 ${size} ${size}`, class: 'chart-donut', role: 'img' });
    const circumference = 2 * Math.PI * r;
    let offset = 0;
    slices.forEach((slice, index) => {
      const portion = (slice.value / total) * circumference;
      const ring = el('circle', {
        cx, cy, r, fill: 'none', 'stroke-width': stroke,
        stroke: PALETTE[index % PALETTE.length],
        'stroke-dasharray': `${portion} ${circumference - portion}`,
        'stroke-dashoffset': -offset,
        transform: `rotate(-90 ${cx} ${cy})`,
      });
      svg.appendChild(ring);
      offset += portion;
    });
    const totalText = Object.assign(el('text', { x: cx, y: cy - 2, class: 'chart-donut-total', 'text-anchor': 'middle' }), { textContent: String(total) });
    const subText = Object.assign(el('text', { x: cx, y: cy + 16, class: 'chart-axis-text', 'text-anchor': 'middle' }), { textContent: 'pesanan' });
    svg.appendChild(totalText);
    svg.appendChild(subText);
    container.appendChild(svg);
    // legenda
    const legend = document.createElement('div');
    legend.className = 'chart-legend';
    slices.forEach((slice, index) => {
      const item = document.createElement('span');
      const dot = document.createElement('i');
      dot.style.background = PALETTE[index % PALETTE.length];
      item.appendChild(dot);
      item.appendChild(document.createTextNode(`${slice.label} (${slice.value})`));
      legend.appendChild(item);
    });
    container.appendChild(legend);
  }

  function readJSON(id) {
    const node = document.getElementById(id);
    if (!node) return null;
    let text = (node.textContent || '').trim();
    if (!text) return null;
    try {
      // html/template menyisipkan string JSON sebagai literal JS (terkutip)
      // — parse dua kali bila hasil pertama masih string.
      let data = JSON.parse(text);
      if (typeof data === 'string') data = JSON.parse(data);
      return data;
    } catch { return null; }
  }

  function init() {
    const daily = readJSON('chartDailyData');
    const trendHost = document.getElementById('chartTrend');
    if (trendHost && Array.isArray(daily) && daily.length) {
      drawTrend(trendHost, daily);
      // Ringkasan 7 hari vs 7 hari sebelumnya
      const last7 = daily.slice(-7).reduce((sum, p) => sum + p.revenue, 0);
      const prev7 = daily.slice(-14, -7).reduce((sum, p) => sum + p.revenue, 0);
      const deltaHost = document.getElementById('chartTrendDelta');
      if (deltaHost) {
        if (prev7 === 0) deltaHost.textContent = last7 > 0 ? '7 hari terakhir: ' + fmtMoney(last7) : 'Belum ada transaksi';
        else {
          const pct = Math.round(((last7 - prev7) / prev7) * 100);
          deltaHost.textContent = `7 hari terakhir ${fmtMoney(last7)} (${pct >= 0 ? '+' : ''}${pct}% vs minggu lalu)`;
          deltaHost.classList.add(pct >= 0 ? 'chart-up' : 'chart-down');
        }
      }
    }
    const statuses = readJSON('chartStatusData');
    const donutHost = document.getElementById('chartStatusDonut');
    if (donutHost && Array.isArray(statuses) && statuses.length) drawDonut(donutHost, statuses);

    const products = readJSON('chartTopProductsData');
    const productsHost = document.getElementById('chartTopProducts');
    if (productsHost && Array.isArray(products) && products.length) {
      drawBars(productsHost, products, (v) => v + 'x');
      const revenueHost = document.getElementById('chartTopProductsRevenue');
      if (revenueHost) {
        const total = products.reduce((sum, s) => sum + (s.revenue || 0), 0);
        revenueHost.textContent = 'Nilai transaksi terlaris: ' + fmtMoney(total);
      }
    }
    const categories = readJSON('chartTopCategoriesData');
    const catHost = document.getElementById('chartTopCategories');
    if (catHost && Array.isArray(categories) && categories.length) {
      drawBars(catHost, categories, (v) => v + 'x');
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init, { once: true });
  } else {
    init();
  }
})();
