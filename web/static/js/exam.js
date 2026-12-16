/* shothik. exam page (Alpine component).
   The server owns the clock and the score. This file:
   - counts down from the server's "seconds left" (so a wrong phone clock can't cheat or break it)
   - autosaves changed answers every 3 s; practice answers are sent at once to get the reveal
   - keeps unsent changes in localStorage, so a reload or a dropped connection loses nothing
   - submits when time runs out */
function exam(A) {
  const L = { bn: ["ক", "খ", "গ", "ঘ"], en: ["A", "B", "C", "D"] };
  const KEY = "shothik:pending:" + A.id;
  let counter = 0;
  const nextSeq = () => Date.now() * 1000 + (counter++ % 1000); // keeps rising across reloads

  return {
    A, qs: A.items, practice: A.practice, timed: !A.practice && A.left >= 0 && A.duration > 0,
    i: 0, dir: 1, ans: {}, marked: {}, visited: {}, spent: {}, changes: {}, reveal: {}, combo: 0,
    deadline: 0, now: Date.now(), fs: +(localStorage.getItem("shothik:fs") || 1),
    save: "saved", pending: {}, busy: false,
    sheetOpen: false, confirm: false, scanning: false, help: false, step: 0,

    init() {
      // server state first
      for (const q of this.qs) {
        if (q.answer) this.ans[q.pos] = q.answer;
        if (q.marked) this.marked[q.pos] = true;
        if (q.time_ms) this.spent[q.pos] = q.time_ms;
        if (q.changes) this.changes[q.pos] = q.changes;
        if (q.answer || q.time_ms) this.visited[q.pos] = true;
        if (q.correct) this.reveal[q.pos] = { correct: q.correct, expl: q.expl };
      }
      // then anything that never reached the server
      let restored = 0;
      try {
        const p = JSON.parse(localStorage.getItem(KEY) || "{}");
        for (const [pos, x] of Object.entries(p)) {
          const q = this.qs.find((q) => q.pos === +pos);
          if (!q || (this.practice && this.reveal[pos])) continue;
          if (x.answer) this.ans[pos] = x.answer; else delete this.ans[pos];
          this.marked[pos] = x.marked; this.spent[pos] = Math.max(this.spent[pos] || 0, x.time_ms);
          this.changes[pos] = x.changes; this.pending[pos] = true; restored++;
        }
      } catch (e) { /* ignore a corrupt backup */ }
      if (restored) setTimeout(() => toast(restored + " unsaved answer(s) restored: syncing", "blue"), 300);

      // open at the first unanswered question
      const first = this.qs.findIndex((q) => !this.ans[q.pos]);
      this.i = first > 0 ? first : 0;
      this.visited[this.qs[this.i].pos] = true;

      this.deadline = Date.now() + A.left * 1000;
      setInterval(() => this.tick(), 1000);
      setInterval(() => this.flush(), 3000);
      addEventListener("offline", () => { this.save = "offline"; toast(tr("You're offline. Answers stay on this device"), "red"); });
      addEventListener("online", () => { toast(tr("Back online: syncing"), "green"); this.flush(); });
      document.addEventListener("visibilitychange", () => { if (document.hidden) this.flush(true); });
      addEventListener("pagehide", () => this.flush(true));
      if (Object.keys(this.pending).length) this.flush();
    },

    tick() {
      this.now = Date.now();
      if (!document.hidden && !this.scanning && !this.confirm) {
        const p = this.qs[this.i].pos;
        this.spent[p] = (this.spent[p] || 0) + 1000;
      }
      if (this.timed && !this.scanning) {
        if (this.left === 300) toast("5 minutes left", "red");
        if (this.left === 60) toast("1 minute left", "red");
        if (this.left <= 0) { toast(tr("Time's up: submitting your sheet"), "red"); this.submit(); }
      }
    },

    get left() { return Math.max(0, Math.round((this.deadline - this.now) / 1000)); },
    get count() {
      const cur = this.qs[this.i].pos;
      let answered = 0, marked = 0, seen = 0, skipped = 0;
      for (const q of this.qs) {
        const a = !!this.ans[q.pos];
        if (a) answered++;
        if (this.marked[q.pos]) marked++;
        if (this.visited[q.pos]) seen++;
        if (this.visited[q.pos] && !a && q.pos !== cur) skipped++;
      }
      return { answered, marked, skipped, unseen: this.qs.length - seen };
    },
    L(q) { return L[q.lang] || L.en; },
    fmt(s) {
      const h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), x = String(s % 60).padStart(2, "0");
      return bnum(h ? `${h}:${String(m).padStart(2, "0")}:${x}` : `${String(m).padStart(2, "0")}:${x}`);
    },

    optClass(q, o) {
      const sel = this.ans[q.pos] === o.id, r = this.practice && this.reveal[q.pos];
      if (r) return { right: o.id === r.correct, wrong: sel && o.id !== r.correct, sel, bn: q.lang === "bn" };
      return { sel, bn: q.lang === "bn" };
    },
    bubbleClass(q, o) {
      const sel = this.ans[q.pos] === o.id, r = this.practice && this.reveal[q.pos];
      if (r) return { filled: sel || o.id === r.correct, "is-green": o.id === r.correct, "is-red": sel && o.id !== r.correct };
      return { filled: sel };
    },
    omrBubble(q, o) {
      const sel = this.ans[q.pos] === o.id, r = this.practice && this.reveal[q.pos];
      if (r) return { filled: sel, "is-green": sel && o.id === r.correct, "is-red": sel && o.id !== r.correct };
      return { filled: sel };
    },

    pick(id) {
      const q = this.qs[this.i], p = q.pos;
      if (this.practice && this.reveal[p]) return;
      if (this.ans[p] === id) return;
      if (this.ans[p]) this.changes[p] = (this.changes[p] || 0) + 1;
      this.ans[p] = id;
      this.touch(p);
      if (this.practice) this.flush();
    },
    clear() { const p = this.qs[this.i].pos; if (!this.ans[p]) return; delete this.ans[p]; this.ans = { ...this.ans }; this.touch(p); },
    toggleMark() {
      const p = this.qs[this.i].pos;
      this.marked[p] = !this.marked[p];
      if (this.marked[p]) toast(tr("Marked for review"), "", 1400);
      this.touch(p);
    },
    go(n) {
      if (n < 0 || n >= this.qs.length || n === this.i) return;
      const was = this.qs[this.i].pos;
      if (this.spent[was]) this.touch(was, true); // keep time-per-question
      this.dir = n > this.i ? 1 : -1; this.i = n;
      this.visited[this.qs[n].pos] = true;
      scrollTo({ top: 0, behavior: "smooth" });
    },
    next() { this.go(this.i + 1); },
    prev() { this.go(this.i - 1); },
    font(d) { this.fs = Math.min(1.4, Math.max(.85, +(this.fs + d * .1).toFixed(2))); localStorage.setItem("shothik:fs", this.fs); },

    // record a change locally; the next flush sends it
    touch(p, quiet) {
      this.pending[p] = true;
      if (!quiet) this.save = navigator.onLine ? "saving" : "offline";
      this.backup();
    },
    item(p) {
      return { pos: +p, answer: this.ans[p] || 0, marked: !!this.marked[p], time_ms: this.spent[p] || 0, changes: this.changes[p] || 0, seq: nextSeq() };
    },
    backup() {
      const b = {};
      for (const p of Object.keys(this.pending)) b[p] = this.item(p);
      localStorage.setItem(KEY, JSON.stringify(b));
    },

    async flush(beacon) {
      const keys = Object.keys(this.pending);
      if (!keys.length) { if (this.save !== "offline") this.save = "saved"; return true; }
      const body = JSON.stringify({ answers: keys.map((p) => this.item(p)) });
      const url = `/attempts/${A.id}/answers`;
      if (beacon) { navigator.sendBeacon && navigator.sendBeacon(url, new Blob([body], { type: "application/json" })); return true; }
      if (this.busy) return false;
      if (!navigator.onLine) { this.save = "offline"; return false; }
      this.busy = true; this.save = "saving";
      try {
        const r = await fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body, credentials: "same-origin" });
        const j = await r.json().catch(() => ({}));
        if (r.status === 409 && j.redirect) { localStorage.removeItem(KEY); location.href = j.redirect; return false; }
        if (r.status === 401) { toast(tr("You were logged out. Log in again: your answers are kept on this device"), "red", 6000); this.save = "error"; return false; }
        if (!r.ok) throw new Error(j.error || r.status);
        for (const p of keys) delete this.pending[p];
        this.backup();
        if (!Object.keys(this.pending).length) localStorage.removeItem(KEY);
        for (const rv of j.reveals || []) {
          const first = !this.reveal[rv.pos];
          this.reveal[rv.pos] = { correct: rv.correct, expl: rv.expl };
          if (first && this.ans[rv.pos]) {
            if (this.ans[rv.pos] === rv.correct) { this.combo++; if (this.combo % 5 === 0) { confetti(30); toast(this.combo + " in a row!", "green"); } }
            else this.combo = 0;
          }
        }
        this.save = "saved";
        return true;
      } catch (e) {
        this.save = navigator.onLine ? "error" : "offline";
        return false;
      } finally { this.busy = false; }
    },

    key(e) {
      if (this.confirm || this.scanning || e.metaKey || e.ctrlKey || e.altKey) return;
      if (this.help) { if (e.key === "Escape" || e.key === "?") this.help = false; return; }
      const k = e.key.toLowerCase(), q = this.qs[this.i];
      const n = { 1: 0, 2: 1, 3: 2, 4: 3 }[k];
      if (n !== undefined && q.options[n]) { this.pick(q.options[n].id); return; }
      if (k === "x" || k === "backspace") this.clear();
      else if (k === "arrowright" || k === "enter") this.next();
      else if (k === "arrowleft") this.prev();
      else if (k === "m" && !this.practice) this.toggleMark();
      else if (k === "s") this.sheetOpen = !this.sheetOpen;
      else if (k === "?") this.help = true;
      else if (k === "escape") this.sheetOpen = false;
    },

    async submit() {
      if (this.scanning) return;
      this.confirm = false; this.scanning = true;
      [600, 1200, 1800].forEach((t, n) => setTimeout(() => (this.step = n + 1), t));
      const t0 = Date.now();
      for (let tries = 0; tries < 5 && Object.keys(this.pending).length; tries++) {
        if (!(await this.flush())) await new Promise((r) => setTimeout(r, 1500));
      }
      try {
        const r = await fetch(`/attempts/${A.id}/submit`, { method: "POST", credentials: "same-origin" });
        const j = await r.json();
        if (!r.ok) throw new Error(j.error || r.status);
        localStorage.removeItem(KEY);
        setTimeout(() => (location.href = j.redirect), Math.max(0, 2200 - (Date.now() - t0)));
      } catch (e) {
        this.scanning = false; this.step = 0;
        toast(tr("Couldn't submit: check your connection and try again. Your answers are safe."), "red", 6000);
      }
    },
  };
}
