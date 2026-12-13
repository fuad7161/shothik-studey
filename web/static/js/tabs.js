/* Tabs for [data-tabs] blocks: a .tabbar of [role=tab] buttons and one
   [role=tabpanel] per tab. Without JavaScript every panel simply shows, one
   after another. The open tab is kept in the URL hash (#s3), so links,
   reloads and the back button land on the same tab. */
(function () {
  function setup(box) {
    var tabs = Array.prototype.slice.call(box.querySelectorAll('[role="tab"]'));
    var panels = tabs.map(function (t) { return document.getElementById(t.getAttribute("aria-controls")); });
    box.classList.add("tabs-on");

    function select(i, opts) {
      opts = opts || {};
      tabs.forEach(function (t, k) {
        var on = k === i;
        t.setAttribute("aria-selected", on ? "true" : "false");
        t.tabIndex = on ? 0 : -1;
        if (panels[k]) panels[k].hidden = !on;
      });
      if (opts.focus) tabs[i].focus();
      tabs[i].scrollIntoView({ block: "nearest", inline: "nearest" });
      if (opts.hash !== false && panels[i]) history.replaceState(null, "", "#" + panels[i].id);
      if (opts.scroll) box.scrollIntoView({ block: "start", behavior: document.documentElement.dataset.lite === "1" ? "auto" : "smooth" });
    }

    function fromHash() {
      var id = location.hash.slice(1);
      for (var k = 0; k < panels.length; k++) if (panels[k] && panels[k].id === id) return k;
      return -1;
    }

    tabs.forEach(function (t, i) {
      t.addEventListener("click", function () { select(i); });
      t.addEventListener("keydown", function (e) {
        var n = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
        if (n === undefined) return;
        e.preventDefault();
        select((n + tabs.length) % tabs.length, { focus: true });
      });
    });

    // other links to a panel (the marks bars) open its tab instead of jumping
    document.addEventListener("click", function (e) {
      var a = e.target.closest && e.target.closest('a[href^="#"]');
      if (!a) return;
      var k = panels.findIndex(function (p) { return p && "#" + p.id === a.getAttribute("href"); });
      if (k < 0) return;
      e.preventDefault();
      select(k, { scroll: true });
    });
    window.addEventListener("hashchange", function () { var k = fromHash(); if (k >= 0) select(k, { hash: false }); });

    var start = fromHash();
    select(start >= 0 ? start : 0, { hash: false, scroll: start >= 0 });
  }

  function init() { document.querySelectorAll("[data-tabs]").forEach(setup); }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", init);
  else init();
})();
