/* shothik. written tests: autosave answers, timer, open model answers, self-marking. */
(function () {
  document.addEventListener("DOMContentLoaded", function () {
    var root = document.getElementById("wr");
    if (!root) return;
    var id = root.dataset.id, running = root.dataset.running === "true";
    var url = "/written/a/" + id + "/save";

    var send = function (body, status) {
      if (status) status.textContent = tr("saving…");
      return fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), keepalive: true })
        .then(function (r) {
          return r.json().then(function (j) {
            if (r.status === 409 && j.redirect) { location.href = j.redirect; return; }
            if (!r.ok) throw new Error(j.error || r.status);
            if (status) status.textContent = tr("saved");
          });
        })
        .catch(function () { if (status) status.textContent = tr("not saved: check your connection"); });
    };
    var debounce = function (fn, ms) { var t; return function () { clearTimeout(t); t = setTimeout(fn, ms); }; };
    var words = function (s) { s = s.trim(); return s ? s.split(/\s+/).length : 0; };

    document.querySelectorAll(".wr-q").forEach(function (card) {
      var pos = +card.dataset.pos, max = +card.dataset.marks;
      // answer box: word count + autosave
      var ta = card.querySelector(".wr-answer");
      if (ta) {
        var wc = card.querySelector(".wc"), st = card.querySelector(".st");
        var pending = false;
        var save = debounce(function () { pending = false; send({ pos: pos, answer: ta.value }, st); }, 1200);
        wc.textContent = words(ta.value);
        ta.addEventListener("input", function () { wc.textContent = words(ta.value); pending = true; st.textContent = ""; save(); });
        window.addEventListener("pagehide", function () { if (pending) send({ pos: pos, answer: ta.value }); });
        card._flush = function () { if (pending) { pending = false; return send({ pos: pos, answer: ta.value }, st); } };
      }
      // open the model answer (practice)
      var btn = card.querySelector(".wr-reveal"), key = card.querySelector(".wr-key");
      if (btn && key) {
        btn.addEventListener("click", function () {
          if (card._flush) card._flush();
          key.hidden = false; btn.remove();
          send({ pos: pos, reveal: true });
          key.scrollIntoView({ behavior: "smooth", block: "nearest" });
        });
      }
      // self-check: ticked points suggest marks; saving both
      if (key) {
        var boxes = key.querySelectorAll(".wr-pt input"), marks = key.querySelector(".wr-marks");
        var sug = key.querySelector(".sug"), st2 = key.querySelector(".st2");
        var suggest = function () {
          var n = 0; boxes.forEach(function (b) { if (b.checked) n++; });
          var v = boxes.length ? Math.round(max * n / boxes.length * 2) / 2 : 0;
          sug.textContent = trf("{0} of {1} points → about {2}", n, boxes.length, v);
          return v;
        };
        var saveCheck = debounce(function () {
          var checked = []; boxes.forEach(function (b) { if (b.checked) checked.push(+b.value); });
          var m = marks.value === "" ? null : Math.max(0, Math.min(max, +marks.value));
          send({ pos: pos, check: true, checked: checked, marks: m }, st2).then(function () {
            var total = 0;
            document.querySelectorAll(".wr-marks").forEach(function (x) { if (x.value !== "") total += +x.value; });
            var sc = document.getElementById("wr-score");
            if (sc) sc.textContent = (Math.round(total * 100) / 100).toString();
          });
        }, 700);
        suggest();
        boxes.forEach(function (b) {
          b.addEventListener("change", function () {
            var v = suggest();
            if (!marks.dataset.edited) marks.value = v;
            saveCheck();
          });
        });
        marks.addEventListener("input", function () { marks.dataset.edited = "1"; saveCheck(); });
      }
    });

    // timer: submit by itself at zero
    var clock = document.getElementById("wr-clock"), left = +root.dataset.left;
    if (running && clock && left >= 0) {
      var end = Date.now() + left * 1000, form = document.getElementById("wr-submit");
      var tick = function () {
        var s = Math.max(0, Math.round((end - Date.now()) / 1000));
        var h = Math.floor(s / 3600), m = Math.floor(s % 3600 / 60), x = s % 60;
        var pad = function (n) { return (n < 10 ? "0" : "") + n; };
        clock.textContent = (h ? h + ":" : "") + pad(m) + ":" + pad(x);
        clock.parentElement.classList.toggle("low", s <= 300);
        if (s === 0) {
          clearInterval(iv);
          var flushes = [];
          document.querySelectorAll(".wr-q").forEach(function (c) { if (c._flush) flushes.push(c._flush()); });
          Promise.all(flushes).then(function () { form.submit(); });
        }
      };
      var iv = setInterval(tick, 1000); tick();
    }

    // submitting: save what's typed first
    var sub = document.getElementById("wr-submit");
    if (sub) {
      sub.addEventListener("submit", function (e) {
        if (sub.dataset.ask && !confirm(sub.dataset.ask)) { e.preventDefault(); return; }
        var flushes = [];
        document.querySelectorAll(".wr-q").forEach(function (c) { if (c._flush) flushes.push(c._flush()); });
        if (flushes.length && !e.defaultPrevented) {
          e.preventDefault();
          Promise.all(flushes).then(function () { sub.submit(); });
        }
      });
    }
  });
})();
