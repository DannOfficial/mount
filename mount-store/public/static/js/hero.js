(function () {
  var track = document.getElementById('wtHeroTrack');
  var dots = document.querySelectorAll('.wt-hero-dot');
  if (!track || dots.length < 1) return;
  var index = 0, count = dots.length;
  function go(next) {
    index = (next + count) % count;
    track.style.transform = 'translateX(-' + (index * 100) + '%)';
    dots.forEach(function (d) { d.classList.remove('is-active'); });
    dots[index].classList.add('is-active');
  }
  dots.forEach(function (d) { d.addEventListener('click', function () { go(Number(d.dataset.index)); }); });
  setInterval(function () { go(index + 1); }, 5000);
})();
