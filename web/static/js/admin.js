/* shothik. admin helpers: toasts, theme, confirms, bulk select, shortcuts. No framework needed. */
(function () {
  var root = document.documentElement;

  window.toast = function (msg, kind, ms) {
    var host = document.getElementById("toasts");
    if (!host) return;
    var t = document.createElement("div");
    t.className = "toast " + (kind || "");
    t.textContent = msg;
    host.appendChild(t);
    setTimeout(function () { t.classList.add("out"); setTimeout(function () { t.remove(); }, 340); }, ms || 3200);
  };

  window.Theme = {
    toggle: function () {
      var next = root.dataset.theme === "dark" ? "light" : "dark";
      var apply = function () { root.dataset.theme = next; localStorage.setItem("shothik:theme", next); };
      document.startViewTransition && root.dataset.lite !== "1" ? document.startViewTransition(apply) : apply();
    },
  };
  window.Lite = {
    toggle: function () {
      root.dataset.lite = root.dataset.lite === "1" ? "0" : "1";
      localStorage.setItem("shothik:lite", root.dataset.lite);
      var tr = window.tr || function (s) { return s; };
      toast(root.dataset.lite === "1" ? tr("Lite mode on: animations off") : tr("Lite mode off: full motion"), "blue");
    },
  };

  window.confetti = function (n) {
    if (root.dataset.lite === "1" || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    var box = document.createElement("div");
    box.className = "confetti";
    var colors = ["var(--omr)", "var(--blue)", "var(--green)", "var(--hl)", "var(--ink)"];
    for (var i = 0; i < (n || 46); i++) {
      var el = document.createElement("i"), c = colors[i % colors.length];
      el.style.cssText = "left:" + Math.random() * 100 + "%;--s:" + (8 + Math.random() * 14) + "px;--c:" + c + ";" +
        (Math.random() > .5 ? "--bg:" + c + ";" : "") + "--x:" + (Math.random() - .5) * 240 + "px;--r:" + Math.random() * 720 +
        "deg;--d:" + (1.8 + Math.random() * 1.6) + "s;--delay:" + Math.random() * .5 + "s";
      box.appendChild(el);
    }
    document.body.appendChild(box);
    setTimeout(function () { box.remove(); }, 4200);
  };

  document.addEventListener("DOMContentLoaded", function () {
    // flash message rendered by the server
    var f = document.getElementById("flash");
    if (f) {
      toast(f.dataset.msg, f.dataset.kind, 4200);
      if (f.dataset.confetti) confetti();
    }
    // countdowns: <span data-until="unix seconds"> → "starts in 2d 04:10:09"; reloads when it hits zero
    var cds = document.querySelectorAll("[data-until]");
    if (cds.length) {
      var tick = function () {
        var now = Date.now() / 1000;
        cds.forEach(function (el) {
          var left = Math.max(0, Math.round(+el.dataset.until - now));
          if (left === 0 && !el.dataset.done) { el.dataset.done = "1"; setTimeout(function () { location.reload(); }, 1500); }
          var d = Math.floor(left / 86400), h = Math.floor(left % 86400 / 3600), m = Math.floor(left % 3600 / 60), s = left % 60;
          var pad = function (n) { return (n < 10 ? "0" : "") + n; };
          el.textContent = trf("starts in {0}", (d ? d + (window.tr ? tr("d") : "d") + " " : "") + pad(h) + ":" + pad(m) + ":" + pad(s));
        });
      };
      tick();
      setInterval(tick, 1000);
    }
    // count-up numbers
    if (root.dataset.lite !== "1") {
      document.querySelectorAll("[data-count]").forEach(function (el) {
        var to = +el.dataset.count, t0 = performance.now(), dur = 1100;
        if (!to) return;
        var step = function (t) {
          var p = Math.min(1, (t - t0) / dur), e = 1 - Math.pow(1 - p, 4);
          var s = Math.round(to * e).toLocaleString("en-US");
          el.textContent = window.bnum ? bnum(s) : s;
          if (p < 1) requestAnimationFrame(step);
        };
        requestAnimationFrame(step);
      });
    }
  });

  // <form data-confirm="Are you sure?">
  document.addEventListener("submit", function (e) {
    var msg = e.target.dataset && e.target.dataset.confirm;
    var btn = e.submitter;
    if (btn && btn.dataset.confirm) msg = btn.dataset.confirm;
    if (msg && !confirm(msg)) e.preventDefault();
  });

  // file drop zone shows the chosen name
  document.addEventListener("change", function (e) {
    var inp = e.target;
    if (inp.matches(".drop input[type=file]")) {
      var out = inp.closest(".drop").querySelector(".fname");
      if (out) out.textContent = inp.files[0] ? inp.files[0].name + " · " + Math.ceil(inp.files[0].size / 1024) + " KB" : "";
    }
    // bulk selection in the question list
    if (inp.matches("[data-check-all]")) {
      document.querySelectorAll("input[name=ids]").forEach(function (c) { c.checked = inp.checked; });
    }
    if (inp.matches("input[name=ids], [data-check-all]")) syncBulk();
  });
  ["dragenter", "dragover"].forEach(function (ev) {
    document.addEventListener(ev, function (e) { var d = e.target.closest && e.target.closest(".drop"); if (d) d.classList.add("over"); });
  });
  ["dragleave", "drop"].forEach(function (ev) {
    document.addEventListener(ev, function (e) { var d = e.target.closest && e.target.closest(".drop"); if (d) d.classList.remove("over"); });
  });

  function syncBulk() {
    var boxes = document.querySelectorAll("input[name=ids]");
    var n = 0;
    boxes.forEach(function (c) { c.closest("tr").classList.toggle("sel", c.checked); if (c.checked) n++; });
    var bar = document.getElementById("bulkbar");
    if (bar) { bar.hidden = n === 0; bar.querySelector("[data-n]").textContent = n; }
  }
  document.addEventListener("htmx:afterSwap", syncBulk);

  // keyboard shortcuts
  document.addEventListener("keydown", function (e) {
    var tag = (e.target.tagName || "").toUpperCase();
    var typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || e.target.isContentEditable;
    // Ctrl/⌘ + Enter saves the question form from anywhere
    if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
      var form = document.getElementById("qform");
      if (form) { e.preventDefault(); form.requestSubmit(); }
      return;
    }
    if (typing) { if (e.key === "Escape") e.target.blur(); return; }
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (e.key === "/") {
      var s = document.querySelector("input[name=q]");
      if (s) { e.preventDefault(); s.focus(); s.select(); }
    }
    if (/^[1-4]$/.test(e.key)) {
      var r = document.getElementById("correct" + (+e.key - 1));
      if (r) { r.checked = true; r.dispatchEvent(new Event("change", { bubbles: true })); }
    }
  });
})();
