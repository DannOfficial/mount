// payment.js — invoice page interactions: copy account number.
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
  var months = ['Jan','Feb','Mar','Apr','Mei','Jun','Jul','Agu','Sep','Okt','Nov','Des'];
  var m = raw.match(/(\d{2}) (\w{3}) (\d{4}), (\d{2}):(\d{2})/);
  var target;
  if (m) {
    var mi = months.indexOf(m[2]) + 1;
    target = new Date(Number(m[3]), mi - 1, Number(m[1]), Number(m[4]), Number(m[5])).getTime();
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
