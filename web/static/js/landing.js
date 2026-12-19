/* shothik. landing page behaviour.
   Works in three tiers:
   1. no JS: everything is visible and static (landing.css);
   2. reduced motion or Lite mode: interactions only (menu, showcase tabs,
      carousel), no smooth scroll, no scroll animation, no loops;
   3. full motion: GSAP timelines, ScrollTrigger reveals and parallax, Lenis.
   Loops pause when off screen or when the tab is hidden. */
(function () {
  "use strict";

  var root = document.documentElement;
  var $ = function (s, c) { return (c || document).querySelector(s); };
  var $$ = function (s, c) { return Array.prototype.slice.call((c || document).querySelectorAll(s)); };
  var digits = function (s) { return window.bnum ? window.bnum(s) : String(s); };
  var group = function (n) { return String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ","); };
  var desktop = matchMedia("(min-width: 1001px)");
  var finePointer = matchMedia("(hover: hover) and (pointer: fine)");

  var hasGsap = !!(window.gsap && window.ScrollTrigger);
  var motion = root.classList.contains("lp-motion") && hasGsap;
  if (!hasGsap) root.classList.remove("lp-motion");
  // Initial states move from CSS to GSAP: from() tweens below read the
  // final (visible) values, so the class must go first, in the same task.
  root.classList.add("lp-ready");

  var lenis = null;

  // ── smooth scrolling ──────────────────────────────────────────────────
  if (motion) {
    gsap.registerPlugin(ScrollTrigger);
    if (window.Lenis) {
      // Wheel and trackpad only; touch devices keep native scrolling.
      lenis = new Lenis({ lerp: 0.11, wheelMultiplier: 1 });
      lenis.on("scroll", ScrollTrigger.update);
      gsap.ticker.add(function (t) { lenis.raf(t * 1000); });
      gsap.ticker.lagSmoothing(0);
    }
  }

  function scrollToEl(el) {
    var offset = -84;
    if (lenis) lenis.scrollTo(el, { offset: offset, duration: 1.3 });
    else window.scrollTo({ top: el === 0 ? 0 : el.getBoundingClientRect().top + window.pageYOffset + offset, behavior: motion ? "smooth" : "auto" });
  }

  // ── navigation: glass bar once scrolled, hides on the way down ─────────
  var nav = $("[data-nav]");
  var menu = $("[data-menu]");
  var burger = $("[data-burger]");
  var lastY = window.pageYOffset, ticking = false;
  function onScroll() {
    var y = window.pageYOffset;
    nav.classList.toggle("is-scrolled", y > 24);
    var down = y > lastY + 4, up = y < lastY - 4;
    if (menu.hidden) {
      if (down && y > 600) nav.classList.add("is-hidden");
      else if (up || y < 600) nav.classList.remove("is-hidden");
    }
    if (down || up) lastY = y;
    ticking = false;
  }
  window.addEventListener("scroll", function () {
    if (!ticking) { ticking = true; requestAnimationFrame(onScroll); }
  }, { passive: true });
  onScroll();

  function setMenu(open) {
    menu.hidden = !open;
    burger.setAttribute("aria-expanded", open ? "true" : "false");
    if (open) nav.classList.remove("is-hidden");
  }
  burger.addEventListener("click", function () { setMenu(menu.hidden); });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape" && !menu.hidden) { setMenu(false); burger.focus(); }
  });
  desktop.addEventListener("change", function () { setMenu(false); });

  // in-page links: close the menu, scroll smoothly, keep the hash for sharing
  document.addEventListener("click", function (e) {
    var a = e.target.closest && e.target.closest('a[href^="#"]');
    if (!a) return;
    var id = a.getAttribute("href").slice(1);
    var target = id === "top" ? 0 : document.getElementById(id);
    if (target === null) return;
    e.preventDefault();
    setMenu(false);
    scrollToEl(target);
    history.replaceState(null, "", id === "top" ? location.pathname : "#" + id);
    if (target !== 0) {
      // move focus for keyboard and screen-reader users without a jump
      if (!target.hasAttribute("tabindex")) target.setAttribute("tabindex", "-1");
      target.focus({ preventScroll: true });
    }
  });

  // ── hero demo: the sheet answers itself, one question at a time ───────
  var sheet = $("[data-sheet]");
  var qs = $$("[data-q]", sheet);
  var stamp = $("[data-stamp]", sheet);
  var omr = $("[data-omr]", sheet);
  var cells = [];
  for (var i = 0; i < 40; i++) {
    var c = document.createElement("i");
    if (i < 36 && i % 7 !== 5) c.className = "f";
    omr.appendChild(c);
    cells.push(c);
  }

  function resetQ(q) {
    q.classList.remove("is-solved");
    $$(".sh-opt", q).forEach(function (o) { o.classList.remove("is-right"); });
    $$(".bubble", q).forEach(function (b) { b.classList.remove("filled", "is-green"); });
  }
  function solveQ(q, n) {
    var right = $$(".sh-opt", q)[+$(".sh-opts", q).dataset.correct];
    $(".bubble", right).classList.add("filled", "is-green");
    right.classList.add("is-right");
    cells[36 + n].className = "now";
  }

  var demo = { n: 0, timers: [], running: false, visible: true, ready: !motion };
  function later(fn, ms) { demo.timers.push(setTimeout(fn, ms)); }
  function stopDemo() { demo.timers.forEach(clearTimeout); demo.timers = []; demo.running = false; }
  function playDemo() {
    if (!demo.ready || demo.running || !demo.visible || document.hidden) return;
    demo.running = true;
    var q = qs[demo.n];
    later(function () { solveQ(q, demo.n); }, 1100);
    later(function () {
      stamp.classList.remove("on"); void stamp.offsetWidth; stamp.classList.add("on");
    }, 1500);
    later(function () { q.classList.add("is-solved"); }, 1800);
    later(function () {
      // hand the answer to the sheet, then move on
      cells[36 + demo.n].className = "f";
      stamp.classList.remove("on");
      var next = qs[(demo.n + 1) % qs.length];
      if (demo.n + 1 === qs.length) cells.slice(36).forEach(function (x) { x.className = ""; });
      swapQ(q, next);
      demo.n = (demo.n + 1) % qs.length;
      demo.running = false;
      later(playDemo, 300);
    }, 5600);
  }
  function swapQ(from, to) {
    if (motion) {
      gsap.to(from, { opacity: 0, y: -10, duration: 0.4, ease: "power2.in", onComplete: function () {
        from.classList.remove("is-on"); resetQ(from); gsap.set(from, { clearProps: "all" });
        to.classList.add("is-on");
        gsap.fromTo(to, { opacity: 0, y: 14 }, { opacity: 1, y: 0, duration: 0.7, ease: "expo.out", clearProps: "transform" });
      } });
    } else {
      from.classList.remove("is-on"); resetQ(from); to.classList.add("is-on");
    }
  }

  // exam clock ticking down
  var timerEl = $("[data-timer]");
  var secs = 1 * 3600 + 42 * 60 + 18;
  function pad(n) { return (n < 10 ? "0" : "") + n; }
  function tick() {
    if (!demo.visible || document.hidden) return;
    secs = secs > 0 ? secs - 1 : 7200;
    timerEl.textContent = digits(pad(Math.floor(secs / 3600)) + ":" + pad(Math.floor(secs / 60) % 60) + ":" + pad(secs % 60));
  }
  timerEl.textContent = digits(timerEl.textContent);

  if (motion) {
    setInterval(tick, 1000);
    new IntersectionObserver(function (es) {
      demo.visible = es[0].isIntersecting;
      if (demo.visible) playDemo();
    }, { threshold: 0.2 }).observe(sheet);
    document.addEventListener("visibilitychange", function () {
      if (document.hidden) { stopDemo(); resetQ(qs[demo.n]); stamp.classList.remove("on"); } else playDemo();
    });
  } else {
    // still frame: first question answered, explanation showing
    solveQ(qs[0], 0);
    qs[0].classList.add("is-solved");
    stamp.classList.add("on");
  }

  // ── product showcase: steps drive the screen ──────────────────────────
  var steps = $$("[data-step]");
  var screens = $$("[data-screen]");
  var progress = $("[data-progress]");
  var current = -1;
  function show(n) {
    if (n === current) return;
    current = n;
    steps.forEach(function (s, k) { s.classList.toggle("is-on", k === n); s.querySelector("button").setAttribute("aria-pressed", k === n ? "true" : "false"); });
    screens.forEach(function (s, k) { s.classList.toggle("is-on", k === n); });
    progress.style.transform = "scaleX(" + (n + 1) / steps.length + ")";
  }
  show(0);
  steps.forEach(function (s, k) {
    s.querySelector("button").addEventListener("click", function () {
      show(k);
      if (desktop.matches) {
        // bring that step to the middle of the screen; the observer agrees with it
        var r = s.getBoundingClientRect();
        var y = window.pageYOffset + r.top + r.height / 2 - window.innerHeight / 2;
        if (lenis) lenis.scrollTo(y, { duration: 1.1 }); else window.scrollTo({ top: y, behavior: motion ? "smooth" : "auto" });
      }
    });
  });
  // on desktop the step crossing the middle of the viewport is the active one
  var stepObs = new IntersectionObserver(function (es) {
    if (!desktop.matches) return;
    es.forEach(function (e) { if (e.isIntersecting) show(steps.indexOf(e.target)); });
  }, { rootMargin: "-50% 0px -50% 0px" });
  steps.forEach(function (s) { stepObs.observe(s); });

  // ── exams carousel ────────────────────────────────────────────────────
  var car = $("[data-carousel]");
  var carBtns = $$("[data-car]");
  function carState() {
    var max = car.scrollWidth - car.clientWidth - 2;
    carBtns[0].disabled = car.scrollLeft <= 2;
    carBtns[1].disabled = car.scrollLeft >= max;
  }
  carBtns.forEach(function (b) {
    b.addEventListener("click", function () {
      var card = car.firstElementChild;
      var step = card ? card.getBoundingClientRect().width + 16 : 320;
      car.scrollBy({ left: +b.dataset.car * step * (desktop.matches ? 2 : 1), behavior: motion ? "smooth" : "auto" });
    });
  });
  car.addEventListener("scroll", function () { requestAnimationFrame(carState); }, { passive: true });
  window.addEventListener("resize", carState);
  carState();

  // ── feature cards: soft spotlight follows the pointer ─────────────────
  if (finePointer.matches) {
    $$(".bx").forEach(function (b) {
      b.addEventListener("pointermove", function (e) {
        var r = b.getBoundingClientRect();
        b.style.setProperty("--mx", (e.clientX - r.left) + "px");
        b.style.setProperty("--my", (e.clientY - r.top) + "px");
      });
    });
  }

  // ── no motion: show the end state of everything and stop here ────────
  var howSteps = $$("[data-how-step]");
  if (!motion) {
    howSteps.forEach(function (s) { s.classList.add("is-on"); });
    $$(".pv").forEach(function (p) { p.classList.add("in"); });
    return;
  }

  // ══ full motion ══════════════════════════════════════════════════════
  var E = "expo.out";

  // hero entrance: background → heading → copy → CTAs → product → cards
  var floats = [".f-sync", ".f-streak", ".f-score", ".f-weak", ".lp-note"].map(function (s) { return $(s); }).filter(function (el) {
    return el && getComputedStyle(el).display !== "none";
  });
  var heroTl = gsap.timeline({ defaults: { ease: E } });
  heroTl
    .from(".lp-hero-bg", { opacity: 0, duration: 2 }, 0)
    .from(".lp-nav-in > *", { y: -14, opacity: 0, duration: 0.9, stagger: 0.07 }, 0.05)
    .from(".lp-pill", { y: 14, opacity: 0, duration: 1 }, 0.15)
    .from(".lp-h1 .ln > span", { yPercent: 115, duration: 1.25, stagger: 0.12 }, 0.25)
    .from(".lp-lead", { y: 22, opacity: 0, duration: 1.1 }, 0.6)
    .from("[data-hero-cta]", { y: 18, opacity: 0, duration: 1, stagger: 0.09 }, 0.75)
    .from(".lp-fine", { opacity: 0, duration: 1 }, 0.95)
    .from(sheet, { yPercent: 8, scale: 0.94, opacity: 0, duration: 1.5, transformOrigin: "50% 80%" }, 0.55)
    .from(floats, { yPercent: 40, scale: 0.9, opacity: 0, duration: 1.1, stagger: 0.16, ease: "back.out(1.5)" }, 1.05)
    .from(".mini-ring .vl", { attr: { "stroke-dashoffset": 100 }, duration: 1.6 }, 1.3)
    .add(function () { demo.ready = true; playDemo(); }, 1.5);

  // section heads and single blocks rise into place
  $$("[data-reveal]").forEach(function (el) {
    gsap.from(el, {
      y: 34, opacity: 0, duration: 1.2, ease: E,
      scrollTrigger: { trigger: el, start: "top 86%", once: true }
    });
  });

  // groups enter one after another
  $$("[data-stagger]").forEach(function (g) {
    gsap.from(g.children, {
      y: 30, opacity: 0, duration: 1.1, ease: E, stagger: 0.08,
      scrollTrigger: { trigger: g, start: "top 85%", once: true }
    });
  });

  // numbers count up once
  $$("[data-count]").forEach(function (el) {
    var end = +el.dataset.count || 0, o = { v: 0 };
    el.textContent = digits(0);
    gsap.to(o, {
      v: end, duration: 1.8, ease: "power3.out",
      scrollTrigger: { trigger: el, start: "top 90%", once: true },
      onUpdate: function () { el.textContent = digits(group(Math.round(o.v))); }
    });
  });

  // problem → solution visuals: unmask, then fill their bars and dials
  $$("[data-clip]").forEach(function (box) {
    var pv = $(".pv", box);
    var tl = gsap.timeline({ scrollTrigger: { trigger: box, start: "top 80%", once: true }, defaults: { ease: E } });
    tl.fromTo(box, { clipPath: "inset(14% 10% 14% 10% round 26px)" }, { clipPath: "inset(0% 0% 0% 0% round 26px)", duration: 1.4, clearProps: "clipPath" })
      .from(pv, { y: 40, scale: 0.95, opacity: 0, duration: 1.3, onStart: function () { pv.classList.add("in"); } }, 0.15);
    var dial = $("[data-dial]", box);
    if (dial) tl.from(dial, { attr: { "stroke-dashoffset": 100 }, duration: 2, ease: "power2.out" }, 0.4);
  });

  // how it works: the connector draws with the scroll, bubbles fill as it reaches them
  var howLine = $("[data-how-line]");
  var howSet = function (p) {
    howSteps.forEach(function (s, k) { s.classList.toggle("is-on", p >= k / (howSteps.length - 1) - 0.02); });
  };
  var mm = gsap.matchMedia();
  mm.add("(min-width: 761px)", function () {
    gsap.fromTo(howLine, { attr: { "stroke-dashoffset": 1 } }, {
      attr: { "stroke-dashoffset": 0 }, ease: "none",
      scrollTrigger: { trigger: "[data-how]", start: "top 75%", end: "top 30%", scrub: 0.6, onUpdate: function (st) { howSet(st.progress); } }
    });
    howSet(0);
  });
  mm.add("(max-width: 760px)", function () {
    howSteps.forEach(function (s) {
      ScrollTrigger.create({ trigger: s, start: "top 75%", once: true, onEnter: function () { s.classList.add("is-on"); } });
    });
  });

  // parallax depth: desktop only, and subtle
  mm.add("(min-width: 1001px)", function () {
    var hero = $("[data-hero]");
    $$("[data-depth]", hero).forEach(function (el) {
      gsap.to(el, {
        y: function () { return +el.dataset.depth * -320; }, ease: "none",
        scrollTrigger: { trigger: hero, start: "top top", end: "bottom top", scrub: true, invalidateOnRefresh: true }
      });
    });
    gsap.to(sheet, {
      y: -40, ease: "none",
      scrollTrigger: { trigger: hero, start: "top top", end: "bottom top", scrub: true }
    });
    $$("[data-clip] .pv").forEach(function (pv) {
      gsap.fromTo(pv, { yPercent: 6 }, {
        yPercent: -6, ease: "none",
        scrollTrigger: { trigger: pv.parentNode, start: "top bottom", end: "bottom top", scrub: true }
      });
    });
  });

  // layout settles once the web fonts are in
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(function () { ScrollTrigger.refresh(); });
})();
