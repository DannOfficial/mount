/* QRIS Canvas Card v20261202 — kartu QRIS keren digambar penuh di canvas.
   Data dari atribut: data-qr (URL PNG), data-amount-label, data-merchant, data-invoice, data-unique. */
(function () {
  "use strict";
  var canvas = document.getElementById("qrisCardCanvas");
  if (!canvas || !canvas.getContext) return;
  var ctx = canvas.getContext("2d");
  var W = 340, H = 520;
  var dpr = Math.min(window.devicePixelRatio || 1, 2.5);
  canvas.width = W * dpr;
  canvas.height = H * dpr;
  canvas.style.width = "100%";
  canvas.style.maxWidth = W + "px";
  canvas.style.height = "auto";

  var qrImg = new Image();
  var logos = { dana: new Image(), gopay: new Image(), ovo: new Image(), spay: new Image() };
  var loaded = { qr: false, dana: false, gopay: false, ovo: false, spay: false };
  var t0 = performance.now();
  var running = true;

  function roundRect(c, x, y, w, h, r) {
    c.beginPath();
    c.moveTo(x + r, y);
    c.arcTo(x + w, y, x + w, y + h, r);
    c.arcTo(x + w, y + h, x, y + h, r);
    c.arcTo(x, y + h, x, y, r);
    c.arcTo(x, y, x + w, y, r);
    c.closePath();
  }

  function fmtMoney(v) {
    var n = String(v).replace(/[^\d]/g, "");
    if (!n) return "";
    return "Rp " + n.replace(/\B(?=(\d{3})+(?!\d))/g, ".");
  }

  function mark(kind) { return function () { loaded[kind] = true; }; }

  qrImg.onload = mark("qr");
  qrImg.src = canvas.dataset.qr || "";
  [["dana", "/static/images/payments/dana.png"], ["gopay", "/static/images/payments/gopay.png"],
   ["ovo", "/static/images/payments/ovo.png"], ["spay", "/static/images/payments/shopeepay.jpg"]].forEach(function (pair) {
    logos[pair[0]].onload = mark(pair[0]);
    logos[pair[0]].src = pair[1];
  });

  function drawBrackets(x, y, size, color) {
    var L = 16, g = 3;
    ctx.strokeStyle = color;
    ctx.lineWidth = 2.5;
    ctx.lineCap = "round";
    var corners = [[x, y, 1, 1], [x + size, y, -1, 1], [x, y + size, 1, -1], [x + size, y + size, -1, -1]];
    corners.forEach(function (cn) {
      ctx.beginPath();
      ctx.moveTo(cn[0] + cn[2] * (L + g), cn[1]);
      ctx.lineTo(cn[0], cn[1]);
      ctx.lineTo(cn[0], cn[1] + cn[3] * (L + g));
      ctx.stroke();
    });
  }

  function draw(now) {
    var t = (now - t0) / 1000;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, W, H);

    /* kartu */
    var grad = ctx.createLinearGradient(0, 0, W, H);
    grad.addColorStop(0, "#0c1530");
    grad.addColorStop(0.55, "#0a1124");
    grad.addColorStop(1, "#0d1a3a");
    roundRect(ctx, 0, 0, W, H, 22);
    ctx.fillStyle = grad;
    ctx.fill();
    ctx.strokeStyle = "rgba(101,164,255,.35)";
    ctx.lineWidth = 1.4;
    ctx.stroke();

    /* glow ambience */
    var glow = ctx.createRadialGradient(W / 2, 118, 10, W / 2, 118, 190);
    glow.addColorStop(0, "rgba(75,229,255," + (0.10 + 0.05 * Math.sin(t * 1.6)) + ")");
    glow.addColorStop(1, "rgba(75,229,255,0)");
    ctx.fillStyle = glow;
    ctx.fillRect(0, 0, W, 260);

    /* header */
    ctx.fillStyle = "#eaf2ff";
    ctx.font = "700 17px 'Space Grotesk', 'DM Sans', system-ui, sans-serif";
    ctx.textAlign = "left";
    ctx.fillText("MOUNT", 20, 34);
    var mountW = ctx.measureText("MOUNT").width;
    ctx.fillStyle = "#4BE5FF";
    ctx.fillText("STORE", 20 + mountW, 34);
    ctx.textAlign = "right";
    ctx.fillStyle = "rgba(154,183,255,.85)";
    ctx.font = "600 10.5px 'DM Sans', system-ui, sans-serif";
    ctx.fillText("PEMBAYARAN QRIS", W - 20, 33);

    /* subjudul */
    ctx.textAlign = "center";
    ctx.fillStyle = "rgba(154,183,255,.75)";
    ctx.font = "500 11px 'DM Sans', system-ui, sans-serif";
    ctx.fillText("Scan kode di bawah dengan aplikasi bank / e-wallet", W / 2, 56);

    /* tile QR */
    var qrSize = 224, qx = (W - qrSize) / 2, qy = 74;
    roundRect(ctx, qx - 8, qy - 8, qrSize + 16, qrSize + 16, 16);
    ctx.fillStyle = "#f7fbff";
    ctx.fill();
    ctx.strokeStyle = "rgba(75,229,255," + (0.5 + 0.2 * Math.sin(t * 2.2)) + ")";
    ctx.lineWidth = 1.6;
    ctx.stroke();

    drawBrackets(qx - 8, qy - 8, qrSize + 16, "#4BE5FF");

    if (loaded.qr) {
      ctx.drawImage(qrImg, qx, qy, qrSize, qrSize);
      /* shimmer sweep */
      var sweepY = qy + ((qrSize + 40) * ((t * 0.45) % 1)) - 20;
      if (sweepY > qy && sweepY < qy + qrSize) {
        ctx.save();
        roundRect(ctx, qx, qy, qrSize, qrSize, 8);
        ctx.clip();
        var sg = ctx.createLinearGradient(0, sweepY - 12, 0, sweepY + 12);
        sg.addColorStop(0, "rgba(75,229,255,0)");
        sg.addColorStop(0.5, "rgba(75,229,255,.28)");
        sg.addColorStop(1, "rgba(75,229,255,0)");
        ctx.fillStyle = sg;
        ctx.fillRect(qx, sweepY - 12, qrSize, 24);
        ctx.restore();
      }
    } else {
      ctx.fillStyle = "#33415c";
      ctx.font = "600 12px 'DM Sans', system-ui, sans-serif";
      ctx.textAlign = "center";
      ctx.fillText("Memuat QR…", W / 2, qy + qrSize / 2);
    }

    /* nominal */
    var amount = canvas.dataset.amountLabel || fmtMoney(canvas.dataset.amount || "");
    if (amount) {
      ctx.textAlign = "center";
      ctx.fillStyle = "#4BE5FF";
      ctx.font = "800 22px 'Space Grotesk', 'DM Sans', system-ui, sans-serif";
      ctx.fillText(amount, W / 2, qy + qrSize + 42);
    }

    /* merchant + invoice */
    var merchant = (canvas.dataset.merchant || "").replace(/<[^>]*>/g, "").slice(0, 40);
    var invoice = canvas.dataset.invoice || "";
    var uniq = canvas.dataset.unique || "";
    ctx.fillStyle = "#eaf2ff";
    ctx.font = "700 13px 'DM Sans', system-ui, sans-serif";
    ctx.textAlign = "center";
    ctx.fillText(merchant, W / 2, qy + qrSize + 66);
    ctx.fillStyle = "rgba(154,183,255,.85)";
    ctx.font = "500 11px 'DM Sans', system-ui, sans-serif";
    var invLine = "No. " + invoice + (uniq ? "  ·  Kode unik +" + uniq : "");
    ctx.fillText(invLine, W / 2, qy + qrSize + 86);

    /* strip logo pembayaran */
    var stripY = H - 66;
    roundRect(ctx, 16, stripY - 6, W - 32, 56, 14);
    ctx.fillStyle = "rgba(11,18,38,.75)";
    ctx.fill();
    ctx.strokeStyle = "rgba(101,164,255,.22)";
    ctx.lineWidth = 1;
    ctx.stroke();
    ctx.fillStyle = "rgba(154,183,255,.7)";
    ctx.font = "700 9px 'DM Sans', system-ui, sans-serif";
    ctx.fillText("DIDUKUNG SEMUA APLIKASI QRIS", W / 2, stripY + 8);
    var names = ["dana", "gopay", "ovo", "spay"];
    var box = 34, gap = 10;
    var total = names.length * box + (names.length - 1) * gap;
    var sx = (W - total) / 2;
    names.forEach(function (name, i) {
      var x = sx + i * (box + gap);
      roundRect(ctx, x, stripY + 16, box, box, 8);
      ctx.fillStyle = "rgba(247,251,255,.96)";
      ctx.fill();
      if (loaded[name]) {
        ctx.save();
        ctx.drawImage(logos[name], x + 5, stripY + 21, box - 10, box - 10);
        ctx.restore();
      } else {
        ctx.fillStyle = "#64748b";
        ctx.fillRect(x + 8, stripY + 24, box - 16, box - 16);
      }
    });

    if (running) requestAnimationFrame(draw);
  }

  requestAnimationFrame(draw);
  document.addEventListener("visibilitychange", function () {
    if (document.hidden) { running = false; }
    else if (!running) { running = true; t0 = performance.now(); requestAnimationFrame(draw); }
  });
})();
