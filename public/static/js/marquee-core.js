// Marquee core: perhitungan murni untuk loop running-text tanpa teks dobel.
// Dimuat sebelum app.js; juga dapat diuji dengan Node (node --test).
(function (root, factory) {
  if (typeof module === 'object' && module.exports) {
    module.exports = factory();
  } else {
    root.MSMarqueeCore = factory();
  }
})(typeof self !== 'undefined' ? self : this, function () {
  'use strict';

  // Margin tambahan (px) agar grup sedikit lebih lebar dari bar.
  var MARGIN = 80;

  // computeSets: berapa kali satu set konten harus diulang agar lebar GRUP
  // >= lebar bar. Dengan grup sebar bar, salinan berikutnya baru masuk
  // viewport setelah salinan sebelumnya keluar -> teks tidak tampak dobel.
  function computeSets(barWidth, setWidth, gap) {
    if (!isFinite(barWidth) || barWidth <= 0) return 1;
    if (!isFinite(setWidth) || setWidth <= 0) return 1;
    if (!isFinite(gap) || gap < 0) gap = 0;
    return Math.max(1, Math.ceil((barWidth + MARGIN + gap) / (setWidth + gap)));
  }

  // groupWidth: lebar total grup untuk animasi translate pixel-exact.
  function groupWidth(setWidth, sets, gap) {
    if (!isFinite(setWidth) || setWidth <= 0) return 0;
    if (!isFinite(sets) || sets < 1) sets = 1;
    if (!isFinite(gap) || gap < 0) gap = 0;
    return setWidth * sets + gap * sets;
  }

  // duration: speed admin (detik per set) diskalakan jumlah set agar tempo
  // per set tetap sama seperti konfigurasi.
  function durationSeconds(speedPerSet, sets) {
    var speed = parseFloat(speedPerSet);
    if (!isFinite(speed) || speed < 5) speed = 28;
    if (!isFinite(sets) || sets < 1) sets = 1;
    return Math.max(5, speed * sets);
  }

  return { MARGIN: MARGIN, computeSets: computeSets, groupWidth: groupWidth, durationSeconds: durationSeconds };
});
