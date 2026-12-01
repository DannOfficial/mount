(function () {
  "use strict";
  function initCarousel(root) {
    var track = root.querySelector(".wt-cat-pills-track");
    if (!track) return;
    var prev = root.querySelector(".wt-cat-arrow-prev");
    var next = root.querySelector(".wt-cat-arrow-next");
    function updateArrows() {
      var maxScroll = track.scrollWidth - track.clientWidth;
      var atStart = track.scrollLeft <= 4;
      var atEnd = track.scrollLeft >= maxScroll - 4;
      if (prev) prev.hidden = atStart;
      if (next) next.hidden = atEnd || maxScroll <= 0;
    }
    function step(dir) {
      var card = track.querySelector(".wt-cat-pill");
      var w = card ? card.offsetWidth + 10 : track.clientWidth * 0.7;
      track.scrollBy({ left: dir * Math.max(2, Math.floor(track.clientWidth / w)) * w, behavior: "smooth" });
    }
    if (prev) prev.addEventListener("click", function () { step(-1); });
    if (next) next.addEventListener("click", function () { step(1); });
    track.addEventListener("scroll", function () { window.requestAnimationFrame(updateArrows); }, { passive: true });
    window.addEventListener("resize", updateArrows);
    updateArrows();
    setTimeout(updateArrows, 400);
  }
  function init() {
    document.querySelectorAll(".wt-cat-pills").forEach(initCarousel);
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init, { once: true });
  } else {
    init();
  }
})();
