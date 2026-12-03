/* popup.js — dialog promosi MOUNT STORE.
   Frekuensi tayang + dismiss dikelola di sisi klien; kelayakan (aktif, jadwal,
   audiens, perangkat) sudah diputuskan server-side sebelum markup dikirim. */
(function () {
  "use strict";
  var backdrop = document.getElementById("loginPopupBackdrop");
  if (!backdrop) return;
  var card = backdrop.querySelector(".popup-card");
  var closeBtn = document.getElementById("loginPopupClose");
  var STORAGE_KEY = "mount_popup_state";
  var campaign = backdrop.getAttribute("data-campaign") || cardTitle() || "campaign";
  var frequency = backdrop.getAttribute("data-frequency") || "session";

  function cardTitle() {
    var title = document.getElementById("loginPopupTitle");
    return title ? title.textContent : "";
  }

  function state() {
    try { return JSON.parse(localStorage.getItem(STORAGE_KEY) || "{}"); } catch (e) { return {}; }
  }
  function saveState(value) {
    try { localStorage.setItem(STORAGE_KEY, JSON.stringify(value)); } catch (e) { /* storage penuh/blocked — popup tetap tampil */ }
  }
  function todayKey() {
    var now = new Date();
    return now.getFullYear() + "-" + (now.getMonth() + 1) + "-" + now.getDate();
  }
  function shouldShow() {
    if (frequency === "never") return false;
    if (new URLSearchParams(location.search).get("show_popup") === "1") return true;
    if (frequency === "always") return true;
    var seen = state();
    if (seen.campaign !== campaign) return true;
    if (frequency === "session") return sessionStorage.getItem("mount_popup_session") !== campaign;
    if (frequency === "daily") return seen.day !== todayKey();
    return false; // campaign: sudah pernah ditutup untuk campaign ini
  }
  function markShown() {
    var seen = state();
    seen.campaign = campaign;
    seen.day = todayKey();
    seen.at = Date.now();
    saveState(seen);
    try { sessionStorage.setItem("mount_popup_session", campaign); } catch (e) { /* private mode */ }
  }
  function show() {
    backdrop.hidden = false;
    requestAnimationFrame(function () { backdrop.classList.add("is-open"); });
    document.body.classList.add("popup-open");
    var target = closeBtn || backdrop.querySelector(".popup-cta") || card;
    if (target && typeof target.focus === "function") target.focus();
    document.addEventListener("keydown", onKeydown);
  }
  function hide(mark) {
    backdrop.classList.remove("is-open");
    document.body.classList.remove("popup-open");
    document.removeEventListener("keydown", onKeydown);
    window.setTimeout(function () { backdrop.hidden = true; }, 180);
    if (mark) markShown();
  }
  function onKeydown(event) {
    if (event.key === "Escape") { hide(true); return; }
    if (event.key === "Tab" && card) {
      var focusables = card.querySelectorAll("a[href], button:not([disabled])");
      if (!focusables.length) return;
      var first = focusables[0], last = focusables[focusables.length - 1];
      if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
      else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
    }
  }
  if (closeBtn) closeBtn.addEventListener("click", function () { hide(true); });
  backdrop.addEventListener("click", function (event) { if (event.target === backdrop) hide(true); });
  if (shouldShow()) {
    window.setTimeout(show, 400);
  } else if (frequency === "campaign" || frequency === "daily" || frequency === "session") {
    // Sudah ditayangkan sebelumnya: tandai state agar konsisten antar halaman.
  }
})();
