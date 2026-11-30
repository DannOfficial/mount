(function () {
  "use strict";
  document.addEventListener("click", function (event) {
    var button = event.target.closest(".copy-button");
    if (!button) return;
    var value = button.getAttribute("data-copy") || "";
    if (!value || !navigator.clipboard) return;
    navigator.clipboard.writeText(value).then(function () {
      var label = button.getAttribute("data-label") || "Salin";
      button.classList.add("copied");
      button.textContent = "Tersalin!";
      setTimeout(function () {
        button.classList.remove("copied");
        button.textContent = label;
      }, 1600);
    }).catch(function () {});
  });
})();
(function () {
  var el = document.getElementById('payCountdown');
  if (!el) return;
  var raw = el.dataset.expires;
  // Terima singkatan bulan Inggris (Dec) maupun Indonesia (Des) supaya
  // countdown tidak pernah salah parse menjadi tanggal di masa lalu.
  var monthMap = { Jan:0, Feb:1, Mar:2, Apr:3, May:4, Mei:4, Jun:5, Jul:6, Aug:7, Agu:7, Sep:8, Oct:9, Okt:9, Nov:10, Dec:11, Des:11 };
  var m = raw.match(/(\d{2}) (\w{3}) (\d{4}), (\d{2}):(\d{2})/);
  var target;
  if (m && monthMap[m[2]] !== undefined) {
    target = new Date(Number(m[3]), monthMap[m[2]], Number(m[1]), Number(m[4]), Number(m[5])).getTime();
  } else {
    target = new Date(raw.replace(' ', 'T')).getTime();
  }
  if (isNaN(target)) return;
  function tick() {
    var left = Math.floor((target - Date.now()) / 1000);
    if (left <= 0) { el.textContent = 'Kedaluwarsa'; clearInterval(timer); return; }
    var h = Math.floor(left / 3600), m = Math.floor((left % 3600) / 60), s = left % 60;
    el.textContent = (h > 0 ? h + 'j ' : '') + String(m).padStart(2, '0') + 'm ' + String(s).padStart(2, '0') + 's';
  }
  tick();
  var timer = setInterval(tick, 1000);
})();
