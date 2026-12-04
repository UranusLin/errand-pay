// Applies the saved theme before first paint (served as a same-origin file with the CSP nonce).
(function () {
  try {
    var t = window.localStorage.getItem("errand-theme");
    if (t === "light" || t === "dark") document.documentElement.setAttribute("data-theme", t);
  } catch (e) {
    /* storage unavailable: follow the OS */
  }
})();
