/* shothik. shell: loaded synchronously in <head>.
   Theme (no flash), icons <x-i>, rail <x-rail>, toast(), confetti(), x-count.
   In production the rail becomes a templ component; the rest stays as a ~3 KB helper. */
(function () {
  const root = document.documentElement;

  // ── theme + lite mode, applied before first paint ──────────────────────
  const saved = localStorage.getItem("shothik:theme");
  const prefersDark = matchMedia("(prefers-color-scheme: dark)").matches;
  root.dataset.theme = saved || (prefersDark ? "dark" : "light");
  root.dataset.lite = localStorage.getItem("shothik:lite") || "0";

  window.Theme = {
    toggle() {
      const next = root.dataset.theme === "dark" ? "light" : "dark";
      const apply = () => { root.dataset.theme = next; localStorage.setItem("shothik:theme", next); };
      document.startViewTransition && root.dataset.lite !== "1" ? document.startViewTransition(apply) : apply();
      document.dispatchEvent(new CustomEvent("theme", { detail: next }));
    },
  };
  window.Lite = {
    toggle() {
      root.dataset.lite = root.dataset.lite === "1" ? "0" : "1";
      localStorage.setItem("shothik:lite", root.dataset.lite);
      toast(root.dataset.lite === "1" ? "Lite mode on: animations off" : "Lite mode off: full motion", "blue", "zap");
    },
  };

  // ── icons ──────────────────────────────────────────────────────────────
  const P = {
    home: '<path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V21h14V9.5"/><path d="M10 21v-6h4v6"/>',
    target: '<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1.5"/>',
    live: '<circle cx="12" cy="12" r="2"/><path d="M16.24 7.76a6 6 0 0 1 0 8.49M7.76 16.24a6 6 0 0 1 0-8.49M19.07 4.93a10 10 0 0 1 0 14.14M4.93 19.07a10 10 0 0 1 0-14.14"/>',
    book: '<path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20V3H6.5A2.5 2.5 0 0 0 4 5.5z"/><path d="M4 19.5A2.5 2.5 0 0 0 6.5 22H20v-5"/>',
    chart: '<path d="M3 3v18h18"/><path d="m7 15 4-4 3 3 5-6"/>',
    scan: '<path d="M3 7V5a2 2 0 0 1 2-2h2M17 3h2a2 2 0 0 1 2 2v2M21 17v2a2 2 0 0 1-2 2h-2M7 21H5a2 2 0 0 1-2-2v-2"/><path d="M7 12h10"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>',
    moon: '<path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z"/>',
    flame: '<path d="M8.5 14.5A2.5 2.5 0 0 0 11 12c0-1.38-.5-2-1-3-1.07-2.14-.22-4.05 2-6 .5 2.5 2 4.9 4 6.5 2 1.6 3 3.5 3 5.5a7 7 0 1 1-14 0c0-1.15.43-2.29 1-3a2.5 2.5 0 0 0 2.5 2.5z"/>',
    clock: '<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
    flag: '<path d="M4 22V4"/><path d="M4 4h12l-2 4 2 4H4"/>',
    bookmark: '<path d="M19 21l-7-5-7 5V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z"/>',
    check: '<path d="M20 6 9 17l-5-5"/>',
    x: '<path d="M18 6 6 18M6 6l12 12"/>',
    right: '<path d="M5 12h14M13 6l6 6-6 6"/>',
    left: '<path d="M19 12H5M11 6l-6 6 6 6"/>',
    zap: '<path d="M13 2 3 14h9l-1 8 10-12h-9z"/>',
    grid: '<rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/>',
    cloud: '<path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9z"/>',
    offline: '<path d="m2 2 20 20M8.5 16.5a5 5 0 0 1 7 0M5 12.9a10 10 0 0 1 5.17-2.69M19 12.9a10 10 0 0 0-2.2-1.6M2 8.82a15 15 0 0 1 4.17-2.65M22 8.82A15 15 0 0 0 11.3 4.5M12 20h.01"/>',
    share: '<circle cx="18" cy="5" r="3"/><circle cx="6" cy="12" r="3"/><circle cx="18" cy="19" r="3"/><path d="m8.6 13.5 6.8 4M15.4 6.5l-6.8 4"/>',
    sparkle: '<path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9z"/><path d="M19 17v4M17 19h4"/>',
    trophy: '<path d="M8 21h8M12 17v4M7 4h10v5a5 5 0 0 1-10 0z"/><path d="M17 5h3v2a3 3 0 0 1-3 3M7 5H4v2a3 3 0 0 0 3 3"/>',
    users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>',
    type: '<path d="M4 7V4h16v3M9 20h6M12 4v16"/>',
    eye: '<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/>',
    retry: '<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/>',
    upload: '<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12"/>',
    alert: '<path d="M10.3 3.9 1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z"/><path d="M12 9v4M12 17h.01"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    minus: '<path d="M5 12h14"/>',
    phone: '<rect x="6" y="2" width="12" height="20" rx="2.5"/><path d="M11 18h2"/>',
    send: '<path d="m22 2-7 20-4-9-9-4z"/><path d="M22 2 11 13"/>',
    pen: '<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>',
    copy: '<rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
    layers: '<path d="m12 2 10 5-10 5L2 7z"/><path d="m2 17 10 5 10-5M2 12l10 5 10-5"/>',
    calendar: '<rect x="3" y="4" width="18" height="18" rx="2"/><path d="M16 2v4M8 2v4M3 10h18"/>',
    play: '<path d="m6 3 14 9-14 9z"/>',
    menu: '<path d="M4 6h16M4 12h16M4 18h10"/>',
    leaf: '<path d="M11 20A7 7 0 0 1 9.8 6.1C15.5 5 17 4.48 19 2c1 2 2 4.18 2 8 0 5.5-4.78 10-10 10z"/><path d="M2 21c0-3 1.85-5.36 5.08-6"/>',
    brain: '<path d="M9.5 2A2.5 2.5 0 0 1 12 4.5v15a2.5 2.5 0 0 1-4.96.44 2.5 2.5 0 0 1-2.96-3.08 3 3 0 0 1-.34-5.58 2.5 2.5 0 0 1 1.32-4.24A2.5 2.5 0 0 1 9.5 2z"/><path d="M14.5 2A2.5 2.5 0 0 0 12 4.5v15a2.5 2.5 0 0 0 4.96.44 2.5 2.5 0 0 0 2.96-3.08 3 3 0 0 0 .34-5.58 2.5 2.5 0 0 0-1.32-4.24A2.5 2.5 0 0 0 14.5 2z"/>',
    lite: '<path d="M12 2a10 10 0 1 0 0 20z" fill="currentColor"/><circle cx="12" cy="12" r="10"/>',
    keyboard: '<rect x="2" y="5" width="20" height="14" rx="2"/><path d="M6 9h.01M10 9h.01M14 9h.01M18 9h.01M6 13h.01M18 13h.01M9 15.5h6"/>',
  };
  window.ICONS = P;

  class XIcon extends HTMLElement {
    static observedAttributes = ["n"];
    connectedCallback() { this.render(); }
    attributeChangedCallback() { this.render(); }
    render() {
      const n = this.getAttribute("n");
      this.innerHTML = `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${P[n] || ""}</svg>`;
    }
  }
  customElements.define("x-i", XIcon);

  // ── rail ───────────────────────────────────────────────────────────────
  const NAV = [
    ["home", "index.html", "home", "Home"],
    ["practice", "builder.html", "target", "Practice"],
    ["live", "live.html", "live", "Live"],
    ["notebook", "notebook.html", "book", "Notebook"],
    ["report", "report.html", "chart", "Report"],
    ["admin", "admin-review.html", "scan", "Review", "hide-m"],
  ];
  class XRail extends HTMLElement {
    connectedCallback() {
      const active = this.getAttribute("active");
      this.innerHTML = `
        <nav class="rail" aria-label="Main">
          <a class="logo" href="index.html" aria-label="shothik home">স<i></i></a>
          ${NAV.map(([k, href, icon, label, cls]) =>
            `<a class="nav ${k === active ? "on" : ""} ${cls || ""}" href="${href}" ${k === active ? 'aria-current="page"' : ""}><x-i n="${icon}"></x-i>${label}</a>`).join("")}
          <div class="spacer"></div>
          <button class="btn ghost icon hide-m" onclick="Lite.toggle()" data-tip="Lite mode"><x-i n="lite"></x-i></button>
          <button class="btn ghost icon hide-m" onclick="Theme.toggle()" data-tip="Theme" style="margin-bottom:8px"><x-i n="moon"></x-i></button>
          <a class="avatar" href="login.html" data-tip="Account">RF</a>
        </nav>`;
    }
  }
  customElements.define("x-rail", XRail);

  // ── shared SVG filters (rough stamp edges) ────────────────────────────
  document.addEventListener("DOMContentLoaded", () => {
    document.body.insertAdjacentHTML("afterbegin", `
      <svg width="0" height="0" style="position:absolute" aria-hidden="true">
        <filter id="rough"><feTurbulence type="fractalNoise" baseFrequency=".9" numOctaves="2" result="n"/>
          <feDisplacementMap in="SourceGraphic" in2="n" scale="2.2"/>
          <feComponentTransfer><feFuncA type="discrete" tableValues="0 1 1 1 0.85 1"/></feComponentTransfer></filter>
      </svg>
      <div class="toasts" id="toasts" role="status" aria-live="polite"></div>`);

    // reveal-on-scroll for .reveal elements
    const io = new IntersectionObserver((es) => es.forEach((e) => {
      if (e.isIntersecting) { e.target.classList.add("in"); io.unobserve(e.target); }
    }), { rootMargin: "0px 0px -8% 0px" });
    document.querySelectorAll(".reveal").forEach((el) => io.observe(el));
  });

  // ── toast(): a sticky note peeled onto the corner ───────────────────────
  window.toast = function (msg, kind = "", icon = "check", ms = 2600) {
    const host = document.getElementById("toasts");
    if (!host) return;
    const t = document.createElement("div");
    t.className = `toast ${kind}`;
    t.innerHTML = `<x-i n="${icon}"></x-i><span></span>`;
    t.querySelector("span").textContent = msg;
    host.appendChild(t);
    setTimeout(() => { t.classList.add("out"); setTimeout(() => t.remove(), 340); }, ms);
  };

  // ── confetti(): falling OMR bubbles ───────────────────────────────────
  window.confetti = function (n = 46) {
    if (root.dataset.lite === "1" || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const box = document.createElement("div");
    box.className = "confetti";
    const colors = ["var(--omr)", "var(--blue)", "var(--green)", "var(--hl)", "var(--ink)"];
    for (let i = 0; i < n; i++) {
      const el = document.createElement("i");
      const c = colors[i % colors.length];
      el.style.cssText = `left:${Math.random() * 100}%;--s:${8 + Math.random() * 14}px;--c:${c};${Math.random() > .5 ? `--bg:${c};` : ""}--x:${(Math.random() - .5) * 240}px;--r:${Math.random() * 720}deg;--d:${1.8 + Math.random() * 1.6}s;--delay:${Math.random() * .5}s`;
      box.appendChild(el);
    }
    document.body.appendChild(box);
    setTimeout(() => box.remove(), 4200);
  };

  // ── count-up helper ───────────────────────────────────────────────────
  window.countUp = function (el, to, { dec = 0, dur = 1200, prefix = "", suffix = "" } = {}) {
    if (root.dataset.lite === "1") { el.textContent = prefix + Number(to).toFixed(dec) + suffix; return; }
    const from = 0, t0 = performance.now();
    const step = (t) => {
      const p = Math.min(1, (t - t0) / dur);
      const e = 1 - Math.pow(1 - p, 4);
      el.textContent = prefix + (from + (to - from) * e).toFixed(dec) + suffix;
      if (p < 1) requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  };

  // Alpine directive: <span x-count="62.25" data-dec="2"></span>, starts when visible
  document.addEventListener("alpine:init", () => {
    Alpine.directive("count", (el, { expression }, { evaluateLater, effect }) => {
      const get = evaluateLater(expression);
      effect(() => get((v) => {
        const run = () => countUp(el, Number(v) || 0, { dec: +(el.dataset.dec || 0), dur: +(el.dataset.dur || 1200), prefix: el.dataset.prefix || "", suffix: el.dataset.suffix || "" });
        const io = new IntersectionObserver(([e]) => { if (e.isIntersecting) { run(); io.disconnect(); } });
        io.observe(el);
      }));
    });
  });

  // tiny seeded RNG so demo numbers are stable across reloads
  window.seeded = function (seed) {
    let s = seed >>> 0;
    return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 4294967296);
  };
})();
