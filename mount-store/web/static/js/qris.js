(function () {
  "use strict";
  function crc16CCITT(s) {
    var crc = 0xffff;
    for (var i = 0; i < s.length; i++) {
      crc ^= s.charCodeAt(i) << 8;
      for (var j = 0; j < 8; j++) {
        crc = crc & 0x8000 ? ((crc << 1) ^ 0x1021) & 0xffff : (crc << 1) & 0xffff;
      }
    }
    return ("0000" + crc.toString(16).toUpperCase()).slice(-4);
  }
  function crc16Modbus(s) {
    var crc = 0xffff;
    for (var i = 0; i < s.length; i++) {
      crc ^= s.charCodeAt(i);
      for (var j = 0; j < 8; j++) {
        crc = crc & 1 ? ((crc >> 1) ^ 0xa001) & 0xffff : (crc >> 1) & 0xffff;
      }
    }
    return ("0000" + crc.toString(16).toUpperCase()).slice(-4);
  }
  function detectCRC(base) {
    var idx = base.lastIndexOf("6304");
    if (idx < 0) return { fn: crc16CCITT, ok: false };
    var body = base.slice(0, idx + 4);
    var expected = base.slice(idx + 4).toUpperCase();
    if (crc16CCITT(body) === expected) return { fn: crc16CCITT, ok: true };
    if (crc16Modbus(body) === expected) return { fn: crc16Modbus, ok: true };
    return { fn: crc16CCITT, ok: false };
  }
  function parseTLV(raw) {
    var tags = [];
    var i = 0;
    while (i + 4 <= raw.length) {
      var tag = raw.slice(i, i + 2);
      var len = parseInt(raw.slice(i + 2, i + 4), 10);
      if (isNaN(len) || len < 0 || i + 4 + len > raw.length) break;
      tags.push({ tag: tag, value: raw.slice(i + 4, i + 4 + len) });
      i += 4 + len;
    }
    return tags;
  }
  function buildDynamic(base, amount) {
    base = (base || "").trim();
    var detected = detectCRC(base);
    var tags = parseTLV(base);
    var filtered = [];
    var has00 = false;
    tags.forEach(function (t) {
      if (t.tag === "00") has00 = true;
    });
    if (!has00) filtered.push({ tag: "00", value: "01" });
    tags.forEach(function (t) {
      if (t.tag === "63" || t.tag === "54") return;
      filtered.push(t);
    });
    var out = "";
    filtered.forEach(function (t) {
      var len = t.value.length;
      out += t.tag + (len < 10 ? "0" : "") + len + t.value;
    });
    if (amount && amount > 0) {
      var amt = String(Math.floor(amount));
      out += "54" + (amt.length < 10 ? "0" : "") + amt.length + amt;
    }
    out += "6304";
    return out + detected.fn(out);
  }
  var EXP = new Array(512);
  var LOG = new Array(256);
  (function () {
    var x = 1;
    for (var i = 0; i < 255; i++) {
      EXP[i] = x;
      LOG[x] = i;
      x <<= 1;
      if (x & 0x100) x ^= 0x11d;
    }
    for (var j = 255; j < 512; j++) EXP[j] = EXP[j - 255];
  })();
  function gmul(a, b) {
    if (a === 0 || b === 0) return 0;
    return EXP[LOG[a] + LOG[b]];
  }
  function rsGenPoly(degree) {
    var poly = [1];
    for (var i = 0; i < degree; i++) {
      var next = new Array(poly.length + 1).fill(0);
      for (var k = 0; k < poly.length; k++) {
        next[k] ^= poly[k];
        next[k + 1] ^= gmul(poly[k], EXP[i]);
      }
      poly = next;
    }
    return poly;
  }
  function rsEncode(data, ecLen) {
    var gen = rsGenPoly(ecLen);
    var res = data.concat(new Array(ecLen).fill(0));
    for (var i = 0; i < data.length; i++) {
      var factor = res[i];
      if (factor === 0) continue;
      for (var j = 0; j < gen.length; j++) {
        res[i + j] ^= gmul(gen[j], factor);
      }
    }
    return res.slice(data.length);
  }
  function bitBuf() {
    var bits = [];
    return {
      put: function (value, length) {
        for (var i = length - 1; i >= 0; i--) bits.push((value >>> i) & 1);
      },
      bytes: function () {
        var out = [];
        for (var i = 0; i < bits.length; i += 8) {
          var b = 0;
          for (var j = 0; j < 8; j++) b = (b << 1) | (bits[i + j] || 0);
          out.push(b);
        }
        return out;
      },
      length: function () { return bits.length; }
    };
  }
  var EC_BLOCKS_M = {
    1: [[26, 16, 1]],
    2: [[44, 28, 1]],
    3: [[70, 44, 1]],
    4: [[50, 32, 2]],
    5: [[67, 43, 2]],
    6: [[43, 27, 4]],
    7: [[49, 31, 4]],
    8: [[60, 38, 2], [61, 39, 2]],
    9: [[58, 36, 3], [59, 37, 2]],
    10: [[69, 43, 4], [70, 44, 1]]
  };
  var ALIGN = {
    1: [], 2: [6, 18], 3: [6, 22], 4: [6, 26], 5: [6, 30], 6: [6, 34],
    7: [6, 22, 38], 8: [6, 24, 42], 9: [6, 26, 46], 10: [6, 28, 50]
  };
  function makeMatrix(text) {
    var bytes = [];
    for (var i = 0; i < text.length; i++) bytes.push(text.charCodeAt(i) & 0xff);
    var version = 0;
    for (var v = 1; v <= 10; v++) {
      var capacity = 0;
      EC_BLOCKS_M[v].forEach(function (b) { capacity += b[1] * b[2]; });
      var lenBits = v >= 10 ? 16 : 8;
      if (4 + lenBits + bytes.length * 8 <= capacity * 8) { version = v; break; }
    }
    if (!version) throw new Error("String QRIS terlalu panjang untuk pratinjau (maks 213 karakter)");
    var lenBits = version >= 10 ? 16 : 8;
    var buf = bitBuf();
    buf.put(4, 4);
    buf.put(bytes.length, lenBits);
    bytes.forEach(function (b) { buf.put(b, 8); });
    var blocks = [];
    EC_BLOCKS_M[version].forEach(function (spec) {
      for (var b = 0; b < spec[2]; b++) blocks.push({ total: spec[0], data: spec[1] });
    });
    var dataCapacity = 0;
    blocks.forEach(function (b) { dataCapacity += b.data; });
    var padBytes = buf.bytes();
    var terminator = Math.min(4, dataCapacity * 8 - buf.length());
    for (var t = 0; t < terminator; t++) buf.put(0, 1);
    while (buf.length() % 8 !== 0) buf.put(0, 1);
    padBytes = buf.bytes();
    var padFlip = true;
    while (padBytes.length < dataCapacity) {
      padBytes.push(padFlip ? 0xec : 0x11);
      padFlip = !padFlip;
    }
    var dataBlocks = [];
    var offset = 0;
    blocks.forEach(function (b) {
      dataBlocks.push(padBytes.slice(offset, offset + b.data));
      offset += b.data;
    });
    var ecBlocks = dataBlocks.map(function (d, idx) {
      return rsEncode(d, blocks[idx].total - blocks[idx].data);
    });
    var sequence = [];
    var maxLen = 0;
    dataBlocks.forEach(function (d) { maxLen = Math.max(maxLen, d.length); });
    for (var i2 = 0; i2 < maxLen; i2++) {
      dataBlocks.forEach(function (d) { if (i2 < d.length) sequence.push(d[i2]); });
    }
    var ecMax = 0;
    ecBlocks.forEach(function (e) { ecMax = Math.max(ecMax, e.length); });
    for (var j2 = 0; j2 < ecMax; j2++) {
      ecBlocks.forEach(function (e) { if (j2 < e.length) sequence.push(e[j2]); });
    }
    var size = 17 + version * 4;
    var matrix = [];
    for (var r = 0; r < size; r++) matrix.push(new Array(size).fill(null));
    function setFn(row, col, dark) { matrix[row][col] = dark ? 1 : 0; }
    function placeFinder(row, col) {
      for (var dr = -1; dr <= 7; dr++) {
        for (var dc = -1; dc <= 7; dc++) {
          var rr = row + dr, cc = col + dc;
          if (rr < 0 || rr >= size || cc < 0 || cc >= size) continue;
          var dark = (dr >= 0 && dr <= 6 && (dc === 0 || dc === 6)) || (dc >= 0 && dc <= 6 && (dr === 0 || dr === 6)) || (dr >= 2 && dr <= 4 && dc >= 2 && dc <= 4);
          setFn(rr, cc, dark);
        }
      }
    }
    placeFinder(0, 0);
    placeFinder(0, size - 7);
    placeFinder(size - 7, 0);
    for (var c = 8; c < size - 8; c++) { if (matrix[6][c] === null) setFn(6, c, c % 2 === 0); if (matrix[c][6] === null) setFn(c, 6, c % 2 === 0); }
    var alignPos = ALIGN[version];
    alignPos.forEach(function (ar) {
      alignPos.forEach(function (ac) {
        if ((ar < 8 && ac < 8) || (ar < 8 && ac > size - 9) || (ar > size - 9 && ac < 8)) return;
        for (var dr = -2; dr <= 2; dr++) {
          for (var dc = -2; dc <= 2; dc++) {
            var dark = Math.max(Math.abs(dr), Math.abs(dc)) !== 1;
            setFn(ar + dr, ac + dc, dark);
          }
        }
      });
    });
    for (var i3 = 0; i3 < 9; i3++) { if (matrix[8][i3] === null) setFn(8, i3, false); if (matrix[i3][8] === null) setFn(i3, 8, false); }
    for (var i4 = 0; i4 < 8; i4++) { if (matrix[8][size - 1 - i4] === null) setFn(8, size - 1 - i4, i4 === 7); if (matrix[size - 1 - i4][8] === null) setFn(size - 1 - i4, 8, i4 === 7); }
    setFn(size - 8, 8, true);
    if (version >= 7) {
      for (var vr = 0; vr < 6; vr++) {
        for (var vc = 0; vc < 3; vc++) {
          setFn(vr, size - 11 + vc, false);
          setFn(size - 11 + vc, vr, false);
        }
      }
    }
    function bchDigit(data) {
      var digit = 0;
      while (data !== 0) { digit++; data >>>= 1; }
      return digit;
    }
    function bchFormat(data) {
      var d = data << 10;
      while (bchDigit(d) - bchDigit(0x537) >= 0) {
        d ^= 0x537 << (bchDigit(d) - bchDigit(0x537));
      }
      return ((data << 10) | d) ^ 0x5412;
    }
    var FORMAT_M = 0;
    var formatCache = {};
    function formatBits(mask) {
      if (formatCache[mask] === undefined) {
        var data = (FORMAT_M << 3) | mask;
        var bits = bchFormat(data);
        formatCache[mask] = bits;
      }
      return formatCache[mask];
    }
    var versionBits = null;
    if (version >= 7) {
      var d = version << 12;
      while (bchDigit(d) - bchDigit(0x1f25) >= 0) {
        d ^= 0x1f25 << (bchDigit(d) - bchDigit(0x1f25));
      }
      versionBits = (version << 12) | d;
    }
    function penalty(matrix) {
      var score = 0;
      var size = matrix.length;
      for (var r = 0; r < size; r++) {
        var runColor = matrix[r][0], runLen = 1;
        for (var c = 1; c < size; c++) {
          if (matrix[r][c] === runColor) {
            runLen++;
            if (runLen === 5) score += 3;
            else if (runLen > 5) score += 1;
          }
          else { runColor = matrix[r][c]; runLen = 1; }
        }
      }
      for (var c2 = 0; c2 < size; c2++) {
        var runColor2 = matrix[0][c2], runLen2 = 1;
        for (var r2 = 1; r2 < size; r2++) {
          if (matrix[r2][c2] === runColor2) {
            runLen2++;
            if (runLen2 === 5) score += 3;
            else if (runLen2 > 5) score += 1;
          }
          else { runColor2 = matrix[r2][c2]; runLen2 = 1; }
        }
      }
      for (var r3 = 0; r3 < size - 1; r3++) {
        for (var c3 = 0; c3 < size - 1; c3++) {
          var v = matrix[r3][c3];
          if (v === matrix[r3][c3 + 1] && v === matrix[r3 + 1][c3] && v === matrix[r3 + 1][c3 + 1]) score += 3;
        }
      }
      var pattern = [true, false, true, true, true, false, true];
      function scanLine(get) {
        for (var i = 0; i < size; i++) {
          for (var start = 0; start + 7 <= size; start++) {
            var m = true;
            for (var k = 0; k < 7; k++) {
              if ((get(i, start + k) === 1) !== pattern[k]) { m = false; break; }
            }
            if (!m) continue;
            var ok = false;
            if (start - 4 >= 0) {
              ok = true;
              for (var b = 1; b <= 4; b++) { if (get(i, start - b) === 1) { ok = false; break; } }
            }
            if (!ok && start + 11 <= size) {
              ok = true;
              for (var a = 0; a < 4; a++) { if (get(i, start + 7 + a) === 1) { ok = false; break; } }
            }
            if (ok) score += 40;
          }
        }
      }
      scanLine(function (i, c) { return matrix[i][c]; });
      scanLine(function (i, r) { return matrix[r][i]; });
      var dark = 0;
      for (var r4 = 0; r4 < size; r4++) for (var c4 = 0; c4 < size; c4++) dark += matrix[r4][c4];
      score += 10 * Math.floor(Math.abs((dark * 100) / (size * size) - 50) / 5);
      return score;
    }
    var best = null, bestScore = Infinity, bestMask = 0;
    for (var mask = 0; mask < 8; mask++) {
      var work = matrix.map(function (row) { return row.slice(); });
      function maskFn(row, col) {
        switch (mask) {
          case 0: return (row + col) % 2 === 0;
          case 1: return row % 2 === 0;
          case 2: return col % 3 === 0;
          case 3: return (row + col) % 3 === 0;
          case 4: return (Math.floor(row / 2) + Math.floor(col / 3)) % 2 === 0;
          case 5: return ((row * col) % 2) + ((row * col) % 3) === 0;
          case 6: return (((row * col) % 2) + ((row * col) % 3)) % 2 === 0;
          default: return (((row + col) % 2) + ((row * col) % 3)) % 2 === 0;
        }
      }
      var bitIndex = 0;
      var upward = true;
      for (var col = size - 1; col > 0; col -= 2) {
        if (col === 6) col--;
        for (var step = 0; step < size; step++) {
          var row = upward ? size - 1 - step : step;
          for (var dc = 0; dc < 2; dc++) {
            var cc = col - dc;
            if (work[row][cc] !== null) continue;
            var bit = 0;
            if (bitIndex < sequence.length * 8) {
              bit = (sequence[bitIndex >> 3] >>> (7 - (bitIndex & 7))) & 1;
            }
            if (maskFn(row, cc)) bit ^= 1;
            work[row][cc] = bit;
            bitIndex++;
          }
        }
        upward = !upward;
      }
      var fb = formatBits(mask);
      for (var f = 0; f < 15; f++) {
        var bit = (fb >>> f) & 1;
        if (f < 6) work[f][8] = bit;
        else if (f < 8) work[f + 1][8] = bit;
        else work[size - 15 + f][8] = bit;
        if (f < 8) work[8][size - 1 - f] = bit;
        else if (f < 9) work[8][7] = bit;
        else work[8][14 - f] = bit;
      }
      work[size - 8][8] = true;
      if (versionBits !== null) {
        var vi = 0;
        for (var vrow = 0; vrow < 6; vrow++) {
          for (var vcol = 0; vcol < 3; vcol++) {
            var vbit = (versionBits >>> vi) & 1;
            work[vrow][size - 11 + vcol] = vbit;
            work[size - 11 + vcol][vrow] = vbit;
            vi++;
          }
        }
      }
      var score = penalty(work);
      if (score < bestScore) { bestScore = score; best = work; bestMask = mask; }
    }
    return { matrix: best, version: version, size: size, mask: bestMask };
  }
  function drawQR(canvas, matrixResult) {
    var size = matrixResult.size;
    var quiet = 4;
    var scale = Math.max(4, Math.floor(560 / (size + quiet * 2)));
    var total = (size + quiet * 2) * scale;
    var dpr = window.devicePixelRatio || 1;
    canvas.width = total * dpr;
    canvas.height = total * dpr;
    canvas.style.width = total + "px";
    canvas.style.maxWidth = "100%";
    var ctx = canvas.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, total, total);
    ctx.fillStyle = "#0b1120";
    for (var r = 0; r < size; r++) {
      for (var c = 0; c < size; c++) {
        if (matrixResult.matrix[r][c] === 1) {
          ctx.fillRect((c + quiet) * scale, (r + quiet) * scale, scale, scale);
        }
      }
    }
  }
  var CURRENCIES = { "360": "IDR — Rupiah", "840": "USD — Dolar AS", "978": "EUR — Euro", "036": "AUD — Dolar Australia", "392": "JPY — Yen", "458": "MYR — Ringgit", "764": "THB — Baht" };
  function parseQRISInfo(raw) {
    var tags = parseTLV((raw || "").trim());
    var info = {};
    tags.forEach(function (t) {
      if (t.tag === "01") info.initiation = t.value === "12" ? "Dinamis (12)" : "Statis (11)";
      if (t.tag === "52") info.mcc = t.value;
      if (t.tag === "53") info.currency = CURRENCIES[t.value] || t.value;
      if (t.tag === "54") info.amount = t.value;
      if (t.tag === "58") info.country = t.value;
      if (t.tag === "59") info.merchant = t.value;
      if (t.tag === "60") info.city = t.value;
      if (t.tag === "61") info.postal = t.value;
      if (t.tag === "62") info.additional = t.value;
    });
    return info;
  }
  window.MSQRIS = {
    buildDynamic: buildDynamic,
    parseQRISInfo: parseQRISInfo,
    detectCRC: detectCRC,
    makeMatrix: makeMatrix,
    drawQR: drawQR
  };
  document.addEventListener("DOMContentLoaded", function () {
    var input = document.getElementById("qrisBaseInput");
    var amount = document.getElementById("qrisAmountInput");
    var btn = document.getElementById("qrisGenerateBtn");
    var canvas = document.getElementById("qrisPreviewCanvas");
    var status = document.getElementById("qrisToolStatus");
    var rows = document.getElementById("qrisDataRows");
    var stringBox = document.getElementById("qrisGeneratedString");
    var copyBtn = document.getElementById("qrisCopyBtn");
    var saveBtn = document.getElementById("qrisSaveFormBtn");
    if (!input || !btn || !canvas) return;
    function fmt(n) {
      return "Rp " + String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ".");
    }
    function run() {
      status.textContent = "";
      status.className = "qris-status";
      rows.innerHTML = "";
      stringBox.textContent = "";
      var base = input.value.trim();
      if (base.length < 20) {
        status.textContent = "Tempel string QRIS dulu untuk generate pratinjau.";
        return;
      }
      var detected = detectCRC(base);
      if (!detected.ok) {
        status.textContent = "Peringatan: CRC tag 63 pada string dasar tidak cocok — QR tetap dibuat memakai CRC16-CCITT.";
      }
      var amt = parseInt((amount.value || "0"), 10);
      if (isNaN(amt) || amt < 0) amt = 0;
      var dynamic;
      try {
        dynamic = buildDynamic(base, amt);
      } catch (err) {
        status.textContent = err.message;
        status.className = "qris-status err";
        return;
      }
      var info = parseQRISInfo(dynamic);
      try {
        var result = makeMatrix(dynamic);
        drawQR(canvas, result);
      } catch (err) {
        status.textContent = err.message;
        status.className = "qris-status err";
        return;
      }
      var data = [
        ["Nama merchant", info.merchant || "(tidak ada di tag 59)"],
        ["Kota merchant", info.city || "-"],
        ["Kode pos", info.postal || "-"],
        ["Negara", info.country || "ID"],
        ["Mata uang", info.currency || "IDR"],
        ["Nominal", amt > 0 ? fmt(amt) : "Tidak tertanam (QR statis)"],
        ["Tipe QRIS", info.initiation || "-"],
        ["MCC", info.mcc || "-"],
        ["Panjang string", dynamic.length + " karakter"]
      ];
      data.forEach(function (pair) {
        var row = document.createElement("div");
        row.className = "qris-data-row";
        var label = document.createElement("span");
        label.textContent = pair[0];
        var value = document.createElement("strong");
        value.textContent = pair[1];
        row.appendChild(label);
        row.appendChild(value);
        rows.appendChild(row);
      });
      stringBox.textContent = dynamic;
      if (!status.textContent) {
        status.textContent = "QRIS dinamis berhasil digenerate. Pratinjau digambar di canvas di samping.";
        status.className = "qris-status ok";
      }
      if (saveBtn) {
        saveBtn.disabled = base.length < 20;
      }
    }
    btn.addEventListener("click", function (e) { e.preventDefault(); run(); });
    input.addEventListener("change", run);
    if (copyBtn) {
      copyBtn.addEventListener("click", function (e) {
        e.preventDefault();
        var text = stringBox.textContent;
        if (!text) return;
        if (navigator.clipboard) {
          navigator.clipboard.writeText(text).then(function () {
            copyBtn.textContent = "Tersalin!";
            setTimeout(function () { copyBtn.textContent = "Salin String"; }, 1600);
          }).catch(function () {});
        }
      });
    }
    if (input.value.trim().length >= 20) run();
  });
})();
