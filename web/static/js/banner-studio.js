(() => {
  const canvas = document.getElementById('bannerCanvas');
  if (!canvas) return;
  const ctx = canvas.getContext('2d');
  const $ = (id) => document.getElementById(id);
  const DEFAULT_CONFIG = {
    width: 1200,
    height: 630,
    background: { color1: '#0b1226', color2: '#1c3aa9', angle: 24 },
    deco: 'glow',
    accent: '#4be5ff',
    textColor: '#f4f7ff',
    align: 'left',
    badge: 'PROMO SPESIAL',
    title: 'Top Up Game Termurah',
    subtitle: 'Proses otomatis 24 jam · pembayaran terverifikasi',
    price: 'Mulai Rp1.000',
    logo: '/static/images/ant-happy.svg',
    brand: 'MOUNT STORE'
  };
  let config = deepClone(DEFAULT_CONFIG);
  let logoCache = { url: '', img: null };
  let bgImageCache = { url: '', img: null };
  function deepClone(value) {
    return JSON.parse(JSON.stringify(value));
  }
  function mergeConfig(base, extra) {
    const out = deepClone(base);
    if (!extra || typeof extra !== 'object') return out;
    for (const key of Object.keys(extra)) {
      if (extra[key] !== null && typeof extra[key] === 'object' && !Array.isArray(extra[key]) && typeof out[key] === 'object' && !Array.isArray(out[key])) {
        out[key] = mergeConfig(out[key], extra[key]);
      } else if (extra[key] !== undefined && extra[key] !== null) {
        out[key] = extra[key];
      }
    }
    return out;
  }
  function font(weight, size, family) {
    return `${weight} ${size}px ${family || "'Space Grotesk','DM Sans',sans-serif"}`;
  }
  function drawBackground() {
    const { width, height } = config;
    if (config.image && bgImageCache.url === config.image && bgImageCache.img && bgImageCache.img.complete && bgImageCache.img.naturalWidth > 0) {
      // Latar dari banner yang dimuat ("Muat ke kanvas"): gambar cover-fit,
      // tanpa gradien/dekorasi — teks overlay tetap digambar di atasnya.
      const img = bgImageCache.img;
      const scale = Math.max(width / img.naturalWidth, height / img.naturalHeight);
      const dw = img.naturalWidth * scale;
      const dh = img.naturalHeight * scale;
      ctx.fillStyle = '#0b1226';
      ctx.fillRect(0, 0, width, height);
      ctx.drawImage(img, (width - dw) / 2, (height - dh) / 2, dw, dh);
      return;
    }
    const rad = ((config.background.angle || 0) * Math.PI) / 180;
    const cx = width / 2;
    const cy = height / 2;
    const len = Math.abs(width * Math.cos(rad)) + Math.abs(height * Math.sin(rad));
    const dx = (Math.cos(rad) * len) / 2;
    const dy = (Math.sin(rad) * len) / 2;
    const grad = ctx.createLinearGradient(cx - dx, cy - dy, cx + dx, cy + dy);
    grad.addColorStop(0, config.background.color1 || '#0b1226');
    grad.addColorStop(1, config.background.color2 || '#1c3aa9');
    ctx.fillStyle = grad;
    ctx.fillRect(0, 0, width, height);
    const { width: w, height: h } = config;
    if (config.deco === 'grid') {
      ctx.save();
      ctx.strokeStyle = 'rgba(255,255,255,.06)';
      ctx.lineWidth = Math.max(1, w / 800);
      const step = w / 12;
      for (let x = 0; x <= w; x += step) {
        ctx.beginPath(); ctx.moveTo(x, 0); ctx.lineTo(x, h); ctx.stroke();
      }
      for (let y = 0; y <= h; y += step) {
        ctx.beginPath(); ctx.moveTo(0, y); ctx.lineTo(w, y); ctx.stroke();
      }
      ctx.restore();
    } else if (config.deco === 'dots') {
      ctx.save();
      ctx.fillStyle = 'rgba(255,255,255,.10)';
      const gap = w / 22;
      const r = Math.max(2, w / 420);
      for (let x = gap / 2; x < w; x += gap) {
        for (let y = gap / 2; y < h; y += gap) {
          ctx.beginPath(); ctx.arc(x, y, r, 0, Math.PI * 2); ctx.fill();
        }
      }
      ctx.restore();
    } else if (config.deco === 'glow') {
      ctx.save();
      const g1 = ctx.createRadialGradient(w * 0.82, h * 0.18, 10, w * 0.82, h * 0.18, w * 0.34);
      g1.addColorStop(0, hexA(config.accent || '#4be5ff', 0.35));
      g1.addColorStop(1, 'rgba(0,0,0,0)');
      ctx.fillStyle = g1;
      ctx.fillRect(0, 0, w, h);
      const g2 = ctx.createRadialGradient(w * 0.12, h * 0.9, 10, w * 0.12, h * 0.9, w * 0.3);
      g2.addColorStop(0, 'rgba(255,255,255,.14)');
      g2.addColorStop(1, 'rgba(0,0,0,0)');
      ctx.fillStyle = g2;
      ctx.fillRect(0, 0, w, h);
      ctx.restore();
    }
    ctx.save();
    const line = ctx.createLinearGradient(0, 0, w, 0);
    line.addColorStop(0, hexA(config.accent || '#4be5ff', 0));
    line.addColorStop(0.5, hexA(config.accent || '#4be5ff', 0.9));
    line.addColorStop(1, hexA(config.accent || '#4be5ff', 0));
    ctx.fillStyle = line;
    ctx.fillRect(0, h - Math.max(4, h / 90), w, Math.max(4, h / 90));
    ctx.restore();
  }
  function hexA(hex, alpha) {
    const clean = String(hex || '#ffffff').replace('#', '');
    const full = clean.length === 3 ? clean.split('').map((c) => c + c).join('') : clean;
    const r = parseInt(full.slice(0, 2), 16) || 0;
    const g = parseInt(full.slice(2, 4), 16) || 0;
    const b = parseInt(full.slice(4, 6), 16) || 0;
    return `rgba(${r},${g},${b},${alpha})`;
  }
  function loadLogo(url) {
    return new Promise((resolve) => {
      if (!url) return resolve(null);
      if (logoCache.url === url && logoCache.img) return resolve(logoCache.img);
      const img = new Image();
      img.crossOrigin = 'anonymous';
      img.onload = () => {
        logoCache = { url, img };
        resolve(img);
      };
      img.onerror = () => resolve(null);
      img.src = url;
    });
  }
  function wrapText(text, maxWidth) {
    const words = String(text || '').split(/\s+/);
    const lines = [];
    let line = '';
    for (const word of words) {
      const test = line ? line + ' ' + word : word;
      if (ctx.measureText(test).width > maxWidth && line) {
        lines.push(line);
        line = word;
      } else {
        line = test;
      }
    }
    if (line) lines.push(line);
    return lines;
  }
  async function render() {
    const { width: w, height: h } = config;
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w;
      canvas.height = h;
    }
    ctx.clearRect(0, 0, w, h);
    drawBackground();
    const pad = w * 0.06;
    const square = w <= h;
    const story = h > w * 1.4;
    const center = config.align === 'center' || square || story;
    const right = !center && config.align === 'right';
    const tx = center ? w / 2 : right ? w - pad : pad;
    ctx.textAlign = center ? 'center' : right ? 'right' : 'left';
    ctx.textBaseline = 'alphabetic';
    const logo = await loadLogo(config.logo);
    const logoSize = logo ? (square ? h * 0.2 : story ? h * 0.14 : h * 0.36) : 0;
    let textMaxWidth = w - pad * 2.4;
    if (logo && !center && w > h) textMaxWidth = w - pad * 2.4 - logoSize;
    let y = h * (square ? (config.badge ? 0.12 : 0.16) : story ? (config.badge ? 0.1 : 0.14) : (config.badge ? 0.26 : 0.3));
    if (config.badge) {
      ctx.font = font(700, Math.round(h * (square ? 0.038 : story ? 0.03 : 0.052)));
      const label = String(config.badge).toUpperCase();
      const tw = ctx.measureText(label).width;
      const bh = h * (square ? 0.072 : story ? 0.055 : 0.095);
      const bw = tw + bh * 0.95;
      const bx = center ? tx - bw / 2 : right ? tx - bw : tx;
      roundRect(bx, y, bw, bh, bh / 2);
      ctx.fillStyle = 'rgba(8,14,30,.62)';
      ctx.fill();
      ctx.strokeStyle = hexA(config.accent || '#4be5ff', 0.85);
      ctx.lineWidth = Math.max(2, h / 300);
      ctx.stroke();
      ctx.textAlign = 'center';
      ctx.fillStyle = config.accent || '#4be5ff';
      ctx.fillText(label, bx + bw / 2, y + bh * 0.68);
      ctx.textAlign = center ? 'center' : right ? 'right' : 'left';
      y += bh + h * (square ? 0.055 : story ? 0.045 : 0.07);
    }
    ctx.font = font(700, Math.round(h * (square ? 0.09 : story ? 0.065 : 0.135)));
    ctx.fillStyle = config.textColor || '#fff';
    ctx.shadowColor = 'rgba(0,0,0,.45)';
    ctx.shadowBlur = h / 30;
    ctx.shadowOffsetY = h / 120;
    const titleLines = wrapText(config.title || '', textMaxWidth);
    for (const line of titleLines.slice(0, square || story ? 3 : 2)) {
      ctx.fillText(line, tx, y);
      y += h * (square ? 0.108 : story ? 0.082 : 0.155);
    }
    ctx.shadowColor = 'transparent';
    ctx.shadowBlur = 0;
    ctx.shadowOffsetY = 0;
    if (config.subtitle) {
      ctx.font = font(500, Math.round(h * (square ? 0.045 : story ? 0.034 : 0.062)));
      ctx.fillStyle = 'rgba(244,247,255,.85)';
      const subLines = wrapText(config.subtitle, textMaxWidth);
      for (const line of subLines.slice(0, square || story ? 3 : 2)) {
        ctx.fillText(line, tx, y);
        y += h * (square ? 0.062 : story ? 0.048 : 0.085);
      }
      y += h * 0.02;
    }
    if (config.price) {
      ctx.font = font(700, Math.round(h * (square ? 0.05 : story ? 0.04 : 0.068)));
      const label = String(config.price);
      const tw = ctx.measureText(label).width;
      const bh = h * (square ? 0.09 : story ? 0.07 : 0.12);
      const bw = tw + bh * 1.4;
      const by = y + h * 0.045;
      const bx = center ? tx - bw / 2 : right ? tx - bw : tx;
      roundRect(bx, by, bw, bh, bh / 2);
      const chipGrad = ctx.createLinearGradient(bx, by, bx + bw, by + bh);
      chipGrad.addColorStop(0, config.accent || '#4be5ff');
      chipGrad.addColorStop(1, '#357cff');
      ctx.fillStyle = chipGrad;
      ctx.fill();
      ctx.textAlign = 'center';
      ctx.fillStyle = '#08101f';
      ctx.fillText(label, bx + bw / 2, by + bh * 0.68);
      ctx.textAlign = center ? 'center' : right ? 'right' : 'left';
      y = by + bh;
    }
    if (logo) {
      let size = logoSize;
      let lx, ly;
      if (square || story) {
        lx = w / 2 - size / 2;
        ly = Math.min(Math.max(y + h * 0.05, h - size - h * 0.06), h - size - h * 0.06);
        if (ly < y + h * 0.04) ly = y + h * 0.04;
      } else if (center) {
        if (y + h * 0.05 + size <= h - h * 0.05) {
          lx = w / 2 - size / 2;
          ly = y + h * 0.05;
        } else {
          size *= 0.6;
          lx = w - pad - size;
          ly = h * 0.09;
        }
      } else if (right) {
        lx = pad * 0.7;
        ly = (h - size) / 2;
      } else {
        lx = w - pad - size;
        ly = (h - size) / 2;
      }
      ctx.save();
      ctx.shadowColor = 'rgba(0,0,0,.5)';
      ctx.shadowBlur = h / 18;
      drawImageContain(logo, lx, ly, size, size);
      ctx.restore();
    }
    if (config.brand) {
      ctx.font = font(700, Math.round(h * 0.048));
      ctx.fillStyle = 'rgba(244,247,255,.9)';
      ctx.textAlign = 'left';
      ctx.save();
      ctx.translate(pad, h * 0.095);
      ctx.fillText(String(config.brand).toUpperCase(), 0, 0);
      const tw = ctx.measureText(String(config.brand).toUpperCase()).width;
      ctx.fillStyle = config.accent || '#4be5ff';
      ctx.fillRect(0, h * 0.02, tw, Math.max(3, h / 240));
      ctx.restore();
    }
    const meta = $('studioMeta');
    if (meta) meta.textContent = `${w} x ${h} px · hasil ekspor identik dengan pratinjau`;
  }
  function roundRect(x, y, w, h, r) {
    ctx.beginPath();
    ctx.moveTo(x + r, y);
    ctx.arcTo(x + w, y, x + w, y + h, r);
    ctx.arcTo(x + w, y + h, x, y + h, r);
    ctx.arcTo(x, y + h, x, y, r);
    ctx.arcTo(x, y, x + w, y, r);
    ctx.closePath();
  }
  function drawImageContain(img, x, y, w, h) {
    const scale = Math.min(w / img.width, h / img.height);
    const dw = img.width * scale;
    const dh = img.height * scale;
    ctx.drawImage(img, x + (w - dw) / 2, y + (h - dh) / 2, dw, dh);
  }
  const CONTROL_MAP = [
    ['bgColor1', 'background.color1'], ['bgColor2', 'background.color2'], ['bgAngle', 'background.angle'],
    ['decoStyle', 'deco'], ['accentColor', 'accent'], ['textAlign', 'align'], ['textColor', 'textColor'],
    ['badgeText', 'badge'], ['titleText', 'title'], ['subtitleText', 'subtitle'], ['priceText', 'price'],
    ['logoURL', 'logo'], ['brandText', 'brand']
  ];
  function setPath(obj, path, value) {
    const parts = path.split('.');
    let cur = obj;
    for (let i = 0; i < parts.length - 1; i++) cur = cur[parts[i]] = cur[parts[i]] || {};
    cur[parts[parts.length - 1]] = value;
  }
  function getPath(obj, path) {
    return path.split('.').reduce((acc, key) => (acc == null ? acc : acc[key]), obj);
  }
  function bindControls() {
    for (const [id, path] of CONTROL_MAP) {
      const el = $(id);
      if (!el) continue;
      el.addEventListener('input', () => {
        setPath(config, path, el.value);
        render();
      });
    }
  }
  function syncControls() {
    for (const [id, path] of CONTROL_MAP) {
      const el = $(id);
      const value = getPath(config, path);
      if (el && value !== undefined && value !== null) el.value = value;
    }
  }
  document.querySelectorAll('.studio-preset button').forEach((btn) => {
    btn.addEventListener('click', () => {
      document.querySelectorAll('.studio-preset button').forEach((b) => b.classList.remove('is-active'));
      btn.classList.add('is-active');
      config.width = parseInt(btn.dataset.w, 10);
      config.height = parseInt(btn.dataset.h, 10);
      render();
    });
  });
  document.querySelectorAll('.studio-tab').forEach((tab) => {
    tab.addEventListener('click', () => {
      document.querySelectorAll('.studio-tab').forEach((t) => t.classList.remove('is-active'));
      tab.classList.add('is-active');
      ['design', 'script', 'save'].forEach((name) => {
        const panel = $(`tab-${name}`);
        if (panel) panel.hidden = name !== tab.dataset.tab;
      });
    });
  });
  const dl = $('studioDownload');
  if (dl) dl.addEventListener('click', () => {
    canvas.toBlob((blob) => {
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `mountstore-banner-${config.width}x${config.height}.png`;
      a.click();
      URL.revokeObjectURL(url);
    }, 'image/png');
  });
  const rand = $('studioRandomize');
  if (rand) rand.addEventListener('click', () => {
    const palettes = [
      ['#0b1226', '#1c3aa9', '#4be5ff'], ['#12082a', '#7a2ff0', '#c9a7ff'], ['#02120e', '#0d7a55', '#46dca0'],
      ['#1a0a0a', '#c22b4a', '#ff8ca3'], ['#101005', '#a97a06', '#ffd166'], ['#06121c', '#0a5f8f', '#65a4ff']
    ];
    const pick = palettes[Math.floor(Math.random() * palettes.length)];
    config.background.color1 = pick[0];
    config.background.color2 = pick[1];
    config.accent = pick[2];
    config.background.angle = Math.floor(Math.random() * 360);
    const decos = ['glow', 'grid', 'dots'];
    config.deco = decos[Math.floor(Math.random() * decos.length)];
    syncControls();
    render();
  });
  const saveForm = $('studioSaveForm');
  if (saveForm) saveForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    const submitButton = saveForm.querySelector('button[type="submit"]');
    if (submitButton) submitButton.disabled = true;
    try {
      
      
      await render();
      const imageData = canvas.toDataURL('image/png');
      if (!imageData.startsWith('data:image/png;base64,') || imageData.length < 100) {
        throw new Error('Hasil gambar banner kosong atau tidak valid.');
      }
      $('studioImageData').value = imageData;
      HTMLFormElement.prototype.submit.call(saveForm);
    } catch (error) {
      if (submitButton) submitButton.disabled = false;
      window.alert(error && error.message ? error.message : 'Gagal menyiapkan gambar banner.');
    }
  });
  const PY_CODE = `judul = "PROMO TOP UP MLBB"
sub = "Diamond langsung masuk 24 jam"
harga = "Mulai Rp1.000"
config = {
    "background": {"color1": "#12082a", "color2": "#7a2ff0", "angle": 30},
    "deco": "glow",
    "accent": "#c9a7ff",
    "align": "center",
    "badge": "PROMO HARI INI",
    "title": judul.upper(),
    "subtitle": sub,
    "price": harga,
    "brand": "MOUNT STORE",
    "logo": "/static/images/ant-happy.svg"
}
config`;
  const RS_CODE = `fn main() {
    let judul = "EVENT KOLEKSI SKIN";
    let harga = "Mulai Rp5.000";
    let config = serde_json::json!({
        "background": {"color1": "#06121c", "color2": "#0a5f8f", "angle": 45},
        "deco": "grid",
        "accent": "#65a4ff",
        "align": "left",
        "badge": "EVENT TERBATAS",
        "title": judul,
        "subtitle": "Skin epik langsung terkirim ke akunmu",
        "price": harga,
        "brand": "MOUNT STORE",
        "logo": "/static/images/ant-happy.svg"
    });
    config
}`;
  const JS_CODE = `const judul = "FLASH SALE DIAMOND";
const harga = "Mulai Rp1.500";
({
  background: { color1: "#02120e", color2: "#0d7a55", angle: 18 },
  deco: "dots",
  accent: "#46dca0",
  align: "right",
  badge: "FLASH SALE",
  title: judul.toUpperCase(),
  subtitle: "Pembayaran terverifikasi · proses instan",
  price: harga,
  brand: "MOUNT STORE",
  logo: "/static/images/ant-happy.svg"
})`;
  const codeBox = $('scriptCode');
  const langSel = $('scriptLang');
  function currentTemplate(lang) {
    if (lang === 'python') return PY_CODE;
    if (lang === 'rust') return RS_CODE;
    return JS_CODE;
  }
  if (codeBox && langSel) {
    codeBox.value = currentTemplate(langSel.value);
    langSel.addEventListener('change', () => {
      codeBox.value = currentTemplate(langSel.value);
      setConsole('Skrip ' + langSel.value.toUpperCase() + ' siap dijalankan.', '');
    });
  }
  function setConsole(text, tone) {
    const box = $('scriptConsole');
    if (!box) return;
    box.textContent = text;
    box.className = 'studio-console' + (tone ? ' ' + tone : '');
  }
  function runJavaScript(code) {
    const tokens = tokenize(code);
    const p = makeParser(tokens);
    const vars = {};
    let lastValue = null;
    function parsePrimary() {
      const token = p.peek();
      if (!token) throw new Error('Ekspresi tidak lengkap');
      if (token.type === 'number') { p.next(); return token.value; }
      if (token.type === 'string') { p.next(); return token.value; }
      if (token.value === '(') { p.next(); const value = parseExpr(); expectOp(p, ')'); return value; }
      if (token.value === '[') {
        p.next();
        const list = [];
        while (p.peek() && p.peek().value !== ']') {
          list.push(parseExpr());
          if (p.peek() && p.peek().value === ',') p.next();
        }
        expectOp(p, ']');
        return list;
      }
      if (token.value === '{') {
        p.next();
        const dict = {};
        while (p.peek() && p.peek().value !== '}') {
          const keyToken = p.peek();
          if (keyToken.type !== 'ident' && keyToken.type !== 'string') throw new Error('Key objek tidak valid');
          p.next();
          expectOp(p, ':');
          dict[String(keyToken.value)] = parseExpr();
          if (p.peek() && p.peek().value === ',') p.next();
        }
        expectOp(p, '}');
        return dict;
      }
      if (token.type === 'ident') {
        p.next();
        const name = token.value;
        if (name === 'true') return true;
        if (name === 'false') return false;
        if (name === 'null' || name === 'undefined') return null;
        if (name === 'Math') {
          expectOp(p, '.');
          const fn = p.next().value;
          expectOp(p, '(');
          const args = [parseExpr()];
          while (p.peek() && p.peek().value === ',') { p.next(); args.push(parseExpr()); }
          expectOp(p, ')');
          if (fn === 'round') return Math.round(args[0]);
          if (fn === 'floor') return Math.floor(args[0]);
          if (fn === 'ceil') return Math.ceil(args[0]);
          if (fn === 'min') return Math.min(...args);
          if (fn === 'max') return Math.max(...args);
          if (fn === 'abs') return Math.abs(args[0]);
          throw new Error(`Math.${fn} tidak didukung`);
        }
        if (name === 'String') { expectOp(p, '('); const value = parseExpr(); expectOp(p, ')'); return String(value); }
        if (name === 'Number') { expectOp(p, '('); const value = parseExpr(); expectOp(p, ')'); return Number(value); }
        if (p.peek() && p.peek().value === '(') {
          p.next();
          const args = [];
          while (p.peek() && p.peek().value !== ')') {
            args.push(parseExpr());
            if (p.peek() && p.peek().value === ',') p.next();
          }
          expectOp(p, ')');
          const base = vars[name];
          if (typeof base === 'function') return base(...args);
          throw new Error(`Fungsi "${name}" tidak dikenal`);
        }
        let value = vars[name];
        while (p.peek() && p.peek().value === '.') {
          p.next();
          const method = p.next();
          if (!method || method.type !== 'ident') throw new Error('Metode tidak valid');
          if (method.value === 'toUpperCase') { expectOp(p, '('); expectOp(p, ')'); value = String(value).toUpperCase(); }
          else if (method.value === 'toLowerCase') { expectOp(p, '('); expectOp(p, ')'); value = String(value).toLowerCase(); }
          else if (method.value === 'trim') { expectOp(p, '('); expectOp(p, ')'); value = String(value).trim(); }
          else if (method.value === 'toString') { expectOp(p, '('); expectOp(p, ')'); value = String(value); }
          else throw new Error(`Metode .${method.value}() tidak didukung`);
        }
        if (value === undefined) throw new Error(`Variabel "${name}" belum didefinisikan`);
        return value;
      }
      throw new Error(`Token tidak terduga: ${token.value}`);
    }
    function parseExpr() {
      let left = parsePrimary();
      while (p.peek() && p.peek().type === 'op' && '+-*/%'.includes(p.peek().value)) {
        const op = p.next().value;
        const right = parsePrimary();
        if (op === '+') left = typeof left === 'string' || typeof right === 'string' ? String(left) + String(right) : left + right;
        else if (op === '-') left = Number(left) - Number(right);
        else if (op === '*') left = Number(left) * Number(right);
        else if (op === '/') left = Number(left) / Number(right);
        else if (op === '%') left = Number(left) % Number(right);
      }
      return left;
    }
    while (!p.eof()) {
      const token = p.peek();
      if (token.type === 'ident' && token.value === 'return') {
        p.next();
        lastValue = parseExpr();
        break;
      }
      if (token.type === 'ident' && ['const', 'let', 'var'].includes(token.value)) {
        p.next();
        const name = p.next();
        if (!name || name.type !== 'ident') throw new Error('Nama variabel tidak valid');
        expectOp(p, '=');
        vars[name.value] = parseExpr();
        lastValue = vars[name.value];
        if (p.peek() && p.peek().value === ';') p.next();
        continue;
      }
      const ahead = p.peekAhead(1);
      if (token.type === 'ident' && ahead && ahead.value === '=') {
        p.next();
        p.next();
        vars[token.value] = parseExpr();
        lastValue = vars[token.value];
        if (p.peek() && p.peek().value === ';') p.next();
        continue;
      }
      lastValue = parseExpr();
      if (p.peek() && p.peek().value === ';') p.next();
    }
    return lastValue;
  }
  function tokenize(code) {
    const tokens = [];
    let i = 0;
    const isDigit = (c) => c >= '0' && c <= '9';
    const isIdentStart = (c) => /[A-Za-z_]/.test(c);
    const isIdent = (c) => /[A-Za-z0-9_]/.test(c);
    while (i < code.length) {
      const c = code[i];
      if (c === ' ' || c === '\t' || c === '\r' || c === '\n') { i++; continue; }
      if (c === '#') { while (i < code.length && code[i] !== '\n') i++; continue; }
      if (c === '/' && code[i + 1] === '/') { while (i < code.length && code[i] !== '\n') i++; continue; }
      if (c === '"' || c === "'" || (c === 'f' && (code[i + 1] === '"' || code[i + 1] === "'") && (code[i - 1] === undefined || /[\s(\[{=,]/.test(code[i - 1])))) {
        let isFString = false;
        if (c === 'f') { isFString = true; i++; }
        const quote = code[i];
        i++;
        let value = '';
        while (i < code.length && code[i] !== quote) {
          if (code[i] === '\\') {
            const next = code[i + 1];
            if (next === 'n') value += '\n';
            else if (next === 't') value += '\t';
            else value += next;
            i += 2;
            continue;
          }
          value += code[i];
          i++;
        }
        if (i >= code.length) throw new Error('String tidak ditutup: ' + value.slice(0, 30));
        i++;
        tokens.push({ type: 'string', value, fstring: isFString });
        continue;
      }
      if (isDigit(c) || (c === '.' && isDigit(code[i + 1]))) {
        let num = '';
        while (i < code.length && (isDigit(code[i]) || code[i] === '.')) { num += code[i]; i++; }
        tokens.push({ type: 'number', value: parseFloat(num) });
        continue;
      }
      if (isIdentStart(c)) {
        let ident = '';
        while (i < code.length && isIdent(code[i])) { ident += code[i]; i++; }
        if (i < code.length && code[i] === ':' && code[i + 1] === ':') { i += 2; continue; }
        tokens.push({ type: 'ident', value: ident });
        continue;
      }
      const two = code.slice(i, i + 2);
      if (two === '==' || two === '!=' || two === '<=' || two === '>=') { tokens.push({ type: 'op', value: two }); i += 2; continue; }
      if ('+-*/%<>(){}[],:;=!.'.includes(c)) { tokens.push({ type: 'op', value: c }); i++; continue; }
      if (c === '!') { tokens.push({ type: 'op', value: '!'}); i++; continue; }
      throw new Error(`Karakter tidak dikenal: "${c}"`);
    }
    return tokens;
  }
  function makeParser(tokens) {
    let pos = 0;
    const peek = () => tokens[pos];
    const peekAhead = (n) => tokens[pos + (n || 1)];
    const next = () => tokens[pos++];
    const expect = (value) => {
      const token = next();
      if (!token || token.value !== value) throw new Error(`Diharapkan "${value}"`);
      return token;
    };
    const eof = () => pos >= tokens.length;
    return { peek, peekAhead, next, expect, eof };
  }
  function runPython(code) {
    const tokens = tokenize(code);
    const p = makeParser(tokens);
    const vars = {};
    let lastValue = null;
    function parsePrimary() {
      const token = p.peek();
      if (!token) throw new Error('Ekspresi tidak lengkap');
      if (token.type === 'number') { p.next(); return token.value; }
      if (token.type === 'string') {
        p.next();
        if (token.fstring) return interpolate(token.value, vars);
        return token.value;
      }
      if (token.value === '(') { p.next(); const value = parseExpr(); expectOp(p, ')'); return value; }
      if (token.value === '[') {
        p.next();
        const list = [];
        while (p.peek() && p.peek().value !== ']') {
          list.push(parseExpr());
          if (p.peek() && p.peek().value === ',') p.next();
        }
        expectOp(p, ']');
        return list;
      }
      if (token.value === '{') {
        p.next();
        const dict = {};
        while (p.peek() && p.peek().value !== '}') {
          const key = parseExpr();
          expectOp(p, ':');
          dict[String(key)] = parseExpr();
          if (p.peek() && p.peek().value === ',') p.next();
        }
        expectOp(p, '}');
        return dict;
      }
      if (token.type === 'ident') {
        p.next();
        if (token.value === 'True') return true;
        if (token.value === 'False') return false;
        if (token.value === 'None') return null;
        if (token.value === 'str') { expectOp(p, '('); const value = parseExpr(); expectOp(p, ')'); return String(value); }
        if (token.value === 'int') { expectOp(p, '('); const value = parseExpr(); expectOp(p, ')'); return parseInt(value, 10) || 0; }
        if (token.value === 'len') { expectOp(p, '('); const value = parseExpr(); expectOp(p, ')'); return String(value).length; }
        if (p.peek() && p.peek().value === '(') {
          p.next();
          const args = [];
          while (p.peek() && p.peek().value !== ')') {
            args.push(parseExpr());
            if (p.peek() && p.peek().value === ',') p.next();
          }
          expectOp(p, ')');
          const base = vars[token.value];
          if (typeof base === 'function') return base(...args);
          throw new Error(`Fungsi "${token.value}" tidak dikenal`);
        }
        if (p.peek() && p.peek().value === '[') {
          p.next();
          const index = parseExpr();
          expectOp(p, ']');
          return (vars[token.value] || {})[index];
        }
        let value = vars[token.value];
        while (p.peek() && p.peek().value === '.') {
          p.next();
          const method = p.next();
          if (!method || method.type !== 'ident') throw new Error('Metode tidak valid');
          if (method.value === 'upper') { expectOp(p, '('); expectOp(p, ')'); value = String(value).toUpperCase(); }
          else if (method.value === 'lower') { expectOp(p, '('); expectOp(p, ')'); value = String(value).toLowerCase(); }
          else if (method.value === 'format') {
            p.next();
            const args = [];
            while (p.peek() && p.peek().value !== ')') { args.push(parseExpr()); if (p.peek() && p.peek().value === ',') p.next(); }
            expectOp(p, ')');
            value = String(value).replace(/\{\}/g, () => String(args.shift()));
          } else if (method.value === 'strip') { expectOp(p, '('); expectOp(p, ')'); value = String(value).trim(); }
          else throw new Error(`Metode .${method.value}() tidak didukung`);
        }
        if (value === undefined) throw new Error(`Variabel "${token.value}" belum didefinisikan`);
        return value;
      }
      throw new Error(`Token tidak terduga: ${token.value}`);
    }
    function parseExpr() {
      let left = parsePrimary();
      while (p.peek() && p.peek().type === 'op' && '+-*/%'.includes(p.peek().value)) {
        const op = p.next().value;
        const right = parsePrimary();
        if (op === '+') left = typeof left === 'string' || typeof right === 'string' ? String(left) + String(right) : left + right;
        else if (op === '-') left = Number(left) - Number(right);
        else if (op === '*') left = Number(left) * Number(right);
        else if (op === '/') left = Number(left) / Number(right);
        else if (op === '%') left = Number(left) % Number(right);
      }
      return left;
    }
    while (!p.eof()) {
      const token = p.peek();
      if (token.type === 'ident' && token.value === 'return') {
        p.next();
        lastValue = parseExpr();
        break;
      }
      const ahead = p.peekAhead(1);
      if (token.type === 'ident' && ahead && ahead.value === '=') {
        p.next();
        p.next();
        vars[token.value] = parseExpr();
        lastValue = vars[token.value];
        continue;
      }
      lastValue = parseExpr();
      if (p.peek() && p.peek().value === ';') p.next();
    }
    return lastValue;
  }
  function runRust(code) {
    let src = code;
    src = src.replace(/fn\s+main\s*\(\s*\)\s*\{/g, '');
    src = src.replace(/\}\s*$/g, '');
    const tokens = tokenize(src);
    const p = makeParser(tokens);
    const vars = {};
    let lastValue = null;
    function parsePrimary() {
      const token = p.peek();
      if (!token) throw new Error('Ekspresi tidak lengkap');
      if (token.type === 'number') { p.next(); return token.value; }
      if (token.type === 'string') { p.next(); return token.value; }
      if (token.value === '(') { p.next(); const value = parseExpr(); expectOp(p, ')'); return value; }
      if (token.value === '[') {
        p.next();
        const list = [];
        while (p.peek() && p.peek().value !== ']') {
          list.push(parseExpr());
          if (p.peek() && p.peek().value === ',') p.next();
        }
        expectOp(p, ']');
        return list;
      }
      if (token.value === '{') {
        p.next();
        const dict = {};
        while (p.peek() && p.peek().value !== '}') {
          const key = parsePrimary();
          expectOp(p, ':');
          dict[String(key)] = parseExpr();
          if (p.peek() && p.peek().value === ',') p.next();
        }
        expectOp(p, '}');
        return dict;
      }
      if (token.type === 'ident') {
        p.next();
        const name = token.value;
        if (name === 'true') return true;
        if (name === 'false') return false;
        if (name === 'String') { expectOp(p, ':'); expectOp(p, ':'); const fn = p.next(); if (fn.value !== 'from') throw new Error('Hanya String::from didukung'); expectOp(p, '('); const value = parseExpr(); expectOp(p, ')'); return String(value); }
        if (name === 'serde_json' || name === 'json') {
          if (name === 'serde_json') { expectOp(p, ':'); expectOp(p, ':'); const fn = p.next(); if (fn.value !== 'json') throw new Error('Hanya serde_json::json! didukung'); }
          expectOp(p, '!');
          expectOp(p, '(');
          const value = parseExpr();
          expectOp(p, ')');
          return value;
        }
        if (name === 'vec') {
          expectOp(p, '!');
          expectOp(p, '[');
          const list = [];
          while (p.peek() && p.peek().value !== ']') {
            list.push(parseExpr());
            if (p.peek() && p.peek().value === ',') p.next();
          }
          expectOp(p, ']');
          return list;
        }
        if (name === 'format') {
          expectOp(p, '!');
          expectOp(p, '(');
          const pattern = parsePrimary();
          const args = [];
          if (p.peek() && p.peek().value === ',') {
            p.next();
            while (p.peek() && p.peek().value !== ')') {
              args.push(parseExpr());
              if (p.peek() && p.peek().value === ',') p.next();
            }
          }
          expectOp(p, ')');
          let index = 0;
          return String(pattern).replace(/\{\}/g, () => String(args[index++]));
        }
        if (p.peek() && p.peek().value === '(') {
          p.next();
          const args = [];
          while (p.peek() && p.peek().value !== ')') {
            args.push(parseExpr());
            if (p.peek() && p.peek().value === ',') p.next();
          }
          expectOp(p, ')');
          const base = vars[name];
          if (typeof base === 'function') return base(...args);
          throw new Error(`Fungsi "${name}" tidak dikenal`);
        }
        let value = vars[name];
        while (p.peek() && p.peek().value === '.') {
          p.next();
          const method = p.next();
          if (!method || method.type !== 'ident') throw new Error('Metode tidak valid');
          if (method.value === 'to_uppercase') { expectOp(p, '('); expectOp(p, ')'); value = String(value).toUpperCase(); }
          else if (method.value === 'to_lowercase') { expectOp(p, '('); expectOp(p, ')'); value = String(value).toLowerCase(); }
          else if (method.value === 'to_string') { expectOp(p, '('); expectOp(p, ')'); value = String(value); }
          else throw new Error(`Metode .${method.value}() tidak didukung`);
        }
        if (value === undefined) throw new Error(`Variabel "${name}" belum didefinisikan`);
        return value;
      }
      throw new Error(`Token tidak terduga: ${token.value}`);
    }
    function parseExpr() {
      let left = parsePrimary();
      while (p.peek() && p.peek().type === 'op' && '+-*/%'.includes(p.peek().value)) {
        const op = p.next().value;
        const right = parsePrimary();
        if (op === '+') left = typeof left === 'string' || typeof right === 'string' ? String(left) + String(right) : left + right;
        else if (op === '-') left = Number(left) - Number(right);
        else if (op === '*') left = Number(left) * Number(right);
        else if (op === '/') left = Number(left) / Number(right);
        else if (op === '%') left = Number(left) % Number(right);
      }
      return left;
    }
    while (!p.eof()) {
      const token = p.peek();
      if (token.type === 'ident' && (token.value === 'let' || token.value === 'mut')) {
        p.next();
        if (p.peek() && p.peek().value === 'mut') p.next();
        const name = p.next();
        if (!name || name.type !== 'ident') throw new Error('Nama variabel tidak valid');
        expectOp(p, '=');
        vars[name.value] = parseExpr();
        lastValue = vars[name.value];
        if (p.peek() && p.peek().value === ';') p.next();
        continue;
      }
      if (token.type === 'ident' && token.value === 'return') {
        p.next();
        lastValue = parseExpr();
        if (p.peek() && p.peek().value === ';') p.next();
        break;
      }
      lastValue = parseExpr();
      if (p.peek() && p.peek().value === ';') p.next();
    }
    return lastValue;
  }
  function expectOp(p, value) {
    const token = p.next();
    if (!token || token.value !== value) throw new Error(`Diharapkan "${value}" tetapi ditemukan "${token ? token.value : 'akhir kode'}"`);
  }
  function interpolate(pattern, vars) {
    return String(pattern).replace(/\{([A-Za-z_][A-Za-z0-9_]*)\}/g, (_, name) => {
      if (vars[name] === undefined) throw new Error(`Variabel f-string "{${name}}" belum didefinisikan`);
      return String(vars[name]);
    });
  }
  const runBtn = $('scriptRun');
  if (runBtn) runBtn.addEventListener('click', () => {
    const lang = langSel ? langSel.value : 'js';
    const code = codeBox ? codeBox.value : '';
    try {
      let result;
      if (lang === 'python') result = runPython(code);
      else if (lang === 'rust') result = runRust(code);
      else result = runJavaScript(code);
      if (!result || typeof result !== 'object' || Array.isArray(result)) {
        throw new Error('Skrip harus menghasilkan objek konfigurasi { ... }');
      }
      config = mergeConfig(DEFAULT_CONFIG, result);
      syncControls();
      render();
      const keys = Object.keys(result).length;
      setConsole(`Berhasil: ${keys} field konfigurasi diterapkan ke canvas (${lang.toUpperCase()}).`, 'ok');
    } catch (err) {
      setConsole(`Error ${lang.toUpperCase()}: ${err.message}`, 'err');
    }
  });
  // "Muat ke kanvas": muat gambar banner yang sudah ada sebagai latar kanvas
  // (cover-fit) supaya bisa diedit ulang — teks overlay tetap dikendalikan
  // panel Desain Visual, lalu hasilnya bisa diekspor/di-save ulang.
  async function studioLoadImage(url) {
    try {
      const img = await new Promise((resolve, reject) => {
        const el = new Image();
        el.onload = () => resolve(el);
        el.onerror = () => reject(new Error('gambar tidak dapat dimuat'));
        el.src = url;
      });
      bgImageCache = { url, img };
      config.image = url;
      const meta = $('studioMeta');
      if (meta) meta.textContent = `${img.naturalWidth} x ${img.naturalHeight} px dimuat sebagai latar · ubah teks di panel Desain Visual`;
      render();
    } catch (err) {
      const meta = $('studioMeta');
      if (meta) meta.textContent = 'Gagal memuat gambar: ' + err.message;
    }
  }
  document.querySelectorAll('[data-studio-load]').forEach((btn) => {
    btn.addEventListener('click', () => {
      const url = btn.getAttribute('data-studio-load');
      if (url) studioLoadImage(url);
    });
  });
  bindControls();
  syncControls();
  render();
})();
