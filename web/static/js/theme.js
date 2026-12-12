/* Loaded in <head> (no defer) so the theme applies before first paint. */
(function () {
  var r = document.documentElement;
  var saved = localStorage.getItem("shothik:theme");
  r.dataset.theme = saved || (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
  r.dataset.lite = localStorage.getItem("shothik:lite") || "0";
})();
