#!/usr/bin/env python3
"""Question pipeline: source data files → CSV → live database.

    make questions                    build a CSV for every source not imported yet
    make questions-status             what is waiting and what is done
    make import-questions             check, confirm, back up, import every waiting CSV
    make import-questions NAME=x      only that one
    make check-pdfs [FILES=…]         before scanning: is this PDF (or this exam) already done?

Folders (see content/questions/SOURCES.md):
    scripts/sources/<name>.py            the questions + explanations (tracked in git)
    content/questions/pending/<name>.csv  built, waiting for import (gitignored)
    content/questions/imported/<name>.csv imported; kept as a record (gitignored)
After an import, the source's row in SOURCES.md is marked "imported <date>".

Run it through make: make loads .env, so DATABASE_URL is the live database.
Environment: YES=1 skips the question, NO_BACKUP=1 skips the backup.
"""
import atexit, csv, datetime, hashlib, importlib.util, os, re, shutil, subprocess, sys, tempfile, time
from pathlib import Path
from urllib.parse import urlparse

ROOT = Path(__file__).resolve().parents[1]
SRC = ROOT / "scripts/sources"
PENDING = ROOT / "content/questions/pending"
IMPORTED = ROOT / "content/questions/imported"
LOG = ROOT / "content/questions/SOURCES.md"
HEADER = ["subject", "topic", "lang", "source", "year", "question", "a", "b", "c", "d",
          "answer", "difficulty", "note", "explanation"]


def sources():
    return sorted(p.stem for p in SRC.glob("*.py") if not p.name.startswith("_"))


def log_row(name, line):
    """Is this SOURCES.md line the row of source <name>? (its CSV cell names <name>.csv or <name>_written.csv)"""
    return f"`{name}.csv`" in line or f"`{name}_written.csv`" in line


def log_status(name):
    """'imported 2026-12-15', 'extracted', or '' when the source has no row in SOURCES.md."""
    for line in LOG.read_text(encoding="utf-8").splitlines():
        if log_row(name, line):
            cells = [c.strip() for c in line.strip().strip("|").split("|")]
            return cells[-2]
    return ""


def is_imported(name):
    return log_status(name).startswith("imported")


def mark_imported(name):
    today = datetime.date.today().isoformat()
    out = []
    for line in LOG.read_text(encoding="utf-8").splitlines():
        if log_row(name, line):
            cells = line.strip().strip("|").split("|")
            cells[-2] = f" imported {today} "
            line = "|" + "|".join(cells) + "|"
        out.append(line)
    LOG.write_text("\n".join(out) + "\n", encoding="utf-8")


WRITTEN_HEADER = ["subject", "topic", "lang", "source", "year", "kind", "marks", "word_limit",
                  "question", "answer", "points", "note"]
WRITTEN_KINDS = {"focus", "essay", "broad", "short", "translation", "letter", "math", "code", "other"}


def build(name):
    """Write pending/<name>.csv (MCQ ROWS) and/or pending/<name>_written.csv (WRITTEN)
    from scripts/sources/<name>.py. Returns a list of problems."""
    spec = importlib.util.spec_from_file_location(name, SRC / f"{name}.py")
    m = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(m)
    topics = {(r["subject"], r["topic"])
              for r in csv.DictReader(open(ROOT / "content/topics.csv", encoding="utf-8"))}
    PENDING.mkdir(parents=True, exist_ok=True)
    rows, written = getattr(m, "ROWS", []), getattr(m, "WRITTEN", [])
    if not rows and not written:
        print(f"  ✗       {name}: neither ROWS (MCQ) nor WRITTEN in the file")
        return ["empty"]
    bad = []
    if rows:
        seen = set()
        out = PENDING / f"{name}.csv"
        with open(out, "w", newline="", encoding="utf-8") as f:
            w = csv.writer(f)
            w.writerow(HEADER)
            for i, row in enumerate(rows, 1):
                subj, topic, lang, q, a, b, c, d, ans, diff, note, expl = row
                if (subj, topic) not in topics: bad.append(f"#{i}: unknown topic {subj} / {topic}")
                if ans not in ("A", "B", "C", "D"): bad.append(f"#{i}: answer {ans!r}")
                if len({a, b, c, d}) < 4: bad.append(f"#{i}: two options are the same")
                # same rule as the importer: a generic stem ("Which sentence is correct?") may repeat
                # with different options; the same stem with the same options is a repeat
                key = (q, tuple(sorted((a, b, c, d))))
                if key in seen: bad.append(f"#{i}: question repeated in this file")
                if not expl.strip(): bad.append(f"#{i}: no explanation")
                seen.add(key)
                w.writerow([subj, topic, lang, m.SOURCE, m.YEAR, q, a, b, c, d, ans, diff, note, expl])
        skipped = len(getattr(m, "SKIPPED", {}))
        flagged = sum(1 for r in rows if r[10])
        print(f"  built   {out.relative_to(ROOT)}: {len(rows)} questions, {flagged} with notes"
              + (f", {skipped} skipped (cancelled)" if skipped else ""))
        if bad:
            out.unlink()
    if written:
        wbad, seen = [], set()
        out = PENDING / f"{name}_written.csv"
        with open(out, "w", newline="", encoding="utf-8") as f:
            w = csv.writer(f)
            w.writerow(WRITTEN_HEADER)
            for i, row in enumerate(written, 1):
                subj, topic, lang, kind, marks, words, q, answer, points, note = row
                if (subj, topic) not in topics: wbad.append(f"written #{i}: unknown topic {subj} / {topic}")
                if kind not in WRITTEN_KINDS: wbad.append(f"written #{i}: kind {kind!r}")
                if not (isinstance(marks, (int, float)) and 0 < marks <= 200): wbad.append(f"written #{i}: marks {marks!r}")
                if not answer.strip(): wbad.append(f"written #{i}: no model answer")
                if not points or any(("|" in p or not p.strip()) for p in points): wbad.append(f"written #{i}: key points missing or contain '|'")
                if q in seen: wbad.append(f"written #{i}: question repeated in this file")
                seen.add(q)
                w.writerow([subj, topic, lang, m.SOURCE, m.YEAR, kind, marks, words or "", q, answer, " | ".join(points), note])
        print(f"  built   {out.relative_to(ROOT)}: {len(written)} written questions, {sum(1 for r in written if r[9])} with notes")
        if wbad:
            out.unlink()
        bad += wbad
    for p in bad:
        print("     ✗", p)
    return bad


def cmd_build(names, force=False):
    names = names or sources()
    failed = 0
    for n in names:
        if is_imported(n) and not force:
            print(f"  skip    {n}: already {log_status(n)} (FORCE=1 to rebuild)")
            continue
        if not log_status(n):
            print(f"  ✗       {n}: no row in content/questions/SOURCES.md; add one first")
            failed += 1
            continue
        failed += bool(build(n))
    return 1 if failed else 0


def cmd_status(_):
    print(f"{'source':28} {'status':22} pending CSV")
    for n in sources():
        st = log_status(n) or "(not in SOURCES.md)"
        print(f"{n:28} {st:22} {'yes' if (PENDING / f'{n}.csv').exists() else '-'}")
    return 0


# ── check-pdfs: is this PDF, or this exam, already done? ─────────────────

NEW_PDFS = ROOT / "content/sources"


def logged():
    """Fingerprints and exam names from SOURCES.md: {sha16: exam}, [exam texts of done papers]."""
    shas, exams = {}, []
    for line in LOG.read_text(encoding="utf-8").splitlines():
        if not line.startswith("|") or line.startswith("|---"):
            continue
        cells = [c.strip() for c in line.strip("|").split("|")]
        if len(cells) < 3:
            continue
        found = re.findall(r"`([0-9a-f]{16})`", cells[1])
        if not found:
            continue
        exam = cells[3] if re.fullmatch(r"[\d +]+", cells[2]) else cells[2]  # Done table: | pdf | sha | pages | exam |; no-MCQ table: | pdf | sha | why |
        for h in found:
            shas[h] = exam
        exams.append(exam)
    return shas, exams


def paper_key(text):
    """What paper a file name or exam text is about: (exam, round, level), e.g. ("ntrca", "15", "college")."""
    t = text.lower().replace("_", " ").replace("-", " ")
    exam = next((k for k, words in {
        "ntrca": ["ntrca"], "bcs": ["bcs"], "primary": ["primary", "prathomik"],
        "bank": ["bank", "bsc", "bb ad"]}.items() if any(w in t for w in words)), "")
    m = re.search(r"\b(\d{1,2})\s*(st|nd|rd|th)\b", t)
    rnd = m.group(1) if m else ""
    if exam == "primary":
        y = re.search(r"\b(20\d\d)\b", t)
        p = re.search(r"\b(\d)\s*(st|nd|rd|th)?\s*phase|phase\s*(\d)", t)
        rnd = (y.group(1) if y else "") + "/" + ((p.group(1) or p.group(3)) if p else "")
    level = "college" if "college" in t else ("school-2" if re.search(r"(school|phase)\s*2|school\s*\(?2|school-2", t) else "school")
    if exam in ("bcs", "primary") or (exam == "ntrca" and rnd and int(rnd) < 10):
        level = ""  # one paper per round
    return exam, rnd, level


def cmd_check(names):
    files = [Path(n) for n in names] if names else sorted(NEW_PDFS.glob("*.pdf"))
    if not files:
        print(f"No PDFs in {NEW_PDFS.relative_to(ROOT)}/: download some there, then run this again.")
        return 0
    shas, exams = logged()
    done_keys = {}
    for e in exams:
        k = paper_key(e)
        if k[0] and k[1]:
            done_keys.setdefault(k, e)
    new = 0
    for f in files:
        if not f.exists():
            print(f"  ?  {f}: no such file")
            continue
        h = hashlib.sha256(f.read_bytes()).hexdigest()[:16]
        k = paper_key(f.name)
        if h in shas:
            print(f"  ✗  {f.name}\n       already done (same file, fingerprint {h}): {shas[h]}")
        elif k[0] and k[1] and k in done_keys:
            print(f"  ⚠  {f.name}\n       probably already done: {done_keys[k]}\n       (a different file: only scan it if it is a different set or more complete)")
        else:
            new += 1
            print(f"  ✓  {f.name}\n       new{' (' + ' '.join(x for x in k if x) + ')' if k[0] else ''}: fingerprint {h}")
    print(f"\n{new} new of {len(files)}. Already covered: see the top of content/questions/SOURCES.md.")
    return 0


_WEB = None


def web(*args):
    """Runs the shothik. command (cmd/web). It is built once per run, not with
    `go run` per file: that saved a rebuild each time, and a run can't pick up
    code that is being edited halfway through."""
    global _WEB
    if _WEB is None:
        tmp = tempfile.mkdtemp(prefix="shothik-web-")
        atexit.register(shutil.rmtree, tmp, True)
        exe = os.path.join(tmp, "web")
        b = subprocess.run(["go", "build", "-o", exe, "./cmd/web"], cwd=ROOT, text=True, capture_output=True)
        if b.returncode != 0:
            sys.exit(f"✗ could not build cmd/web:\n{b.stderr}")
        _WEB = exe
    return subprocess.run([_WEB, *args], cwd=ROOT, text=True, capture_output=True)


SUMMARY = re.compile(r"(\d+) new, (\d+) linked.*?(\d+) duplicates skipped, (\d+) errors")
WSUMMARY = re.compile(r"(\d+) new, (\d+) updated, (\d+) errors")


def is_written(f):
    return f.stem.endswith("_written")


def source_name(f):
    """SOURCES.md name of a pending CSV (x_written.csv belongs to source x)."""
    return f.stem[:-len("_written")] if is_written(f) else f.stem


def cmd_import(names):
    if not os.environ.get("DATABASE_URL"):
        print("✗ DATABASE_URL is not set: run this through make (it loads .env)")
        return 1
    files = [PENDING / f"{n}{x}.csv" for n in names for x in ("", "_written")] if names else sorted(PENDING.glob("*.csv"))
    files = [f for f in files if f.exists()]
    if not files:
        print("Nothing waiting in content/questions/pending/. Run: make questions")
        return 0
    host = urlparse(os.environ["DATABASE_URL"]).hostname

    # 1. check every file first: nothing is imported if any file has errors
    plan = []
    print("Checking …")
    for f in files:
        t0 = time.monotonic()
        if is_written(f):
            r = web("import-written", "-dry-run", str(f))
            m = WSUMMARY.search(r.stdout)
            if not m:
                print(f"  ✗ {f.name}: check failed\n{r.stdout}{r.stderr}")
                return 1
            new, upd, err = map(int, m.groups())
            notes = r.stdout.count("  note  ")
            print(f"  {f.stem:28} {new} new written, {upd} updated, {err} errors, {notes} to review  ({time.monotonic() - t0:.0f}s)")
            if err:
                print("\n".join(l for l in r.stdout.splitlines() if "ERROR" in l))
                print(f"✗ fix {source_name(f)} first (edit scripts/sources/{source_name(f)}.py, then make questions)")
                return 1
            plan.append(f)
            continue
        r = web("import", "-dry-run", str(f))
        m = SUMMARY.search(r.stdout)
        if r.returncode != 0 or not m:
            print(f"  ✗ {f.name}: check failed\n{r.stdout}{r.stderr}")
            return 1
        new, linked, dup, err = map(int, m.groups())
        notes = r.stdout.count("  note  ")
        print(f"  {f.stem:28} {new} new, {linked} asked again, {dup} already there, {err} errors, {notes} to review  ({time.monotonic() - t0:.0f}s)")
        if err:
            print("\n".join(l for l in r.stdout.splitlines() if "ERROR" in l))
            print(f"✗ fix {f.stem} first (edit scripts/sources/{f.stem}.py, then make questions)")
            return 1
        plan.append(f)

    # 2. confirm
    if os.environ.get("YES") != "1":
        ans = input(f"\nImport {len(plan)} file(s) into the database on {host}? Type yes: ")
        if ans.strip() != "yes":
            print("cancelled")
            return 1

    # 3. back up once, before anything changes
    if os.environ.get("NO_BACKUP") != "1":
        print("\nBacking up first …")
        if subprocess.run(["scripts/backup.sh"], cwd=ROOT).returncode != 0:
            print("✗ backup failed: nothing was imported")
            return 1

    # 4. import, then move the CSV out of pending and mark it in SOURCES.md
    IMPORTED.mkdir(parents=True, exist_ok=True)
    print("\nImporting …")
    for f in plan:
        t0 = time.monotonic()
        r = web("import-written" if is_written(f) else "import", str(f))
        m = (WSUMMARY if is_written(f) else SUMMARY).search(r.stdout)
        if r.returncode != 0 or not m:
            print(f"  ✗ {f.name}: import failed; it stays in pending/\n{r.stdout}{r.stderr}")
            return 1
        shutil.move(str(f), IMPORTED / f.name)
        mark_imported(source_name(f))
        again = "updated" if is_written(f) else "asked again"
        print(f"  ✓ {f.stem}: {m.group(1)} new, {m.group(2)} {again} → moved to imported/, SOURCES.md updated ({time.monotonic() - t0:.0f}s)")
    print("\nDone. Questions with notes are in the admin review queue: /admin")
    return 0


def main():
    cmd, *names = sys.argv[1:] or ["status"]
    force = os.environ.get("FORCE") == "1"
    fn = {"build": lambda n: cmd_build(n, force), "status": cmd_status, "import": cmd_import, "check": cmd_check}.get(cmd)
    if not fn:
        print(__doc__)
        return 2
    return fn([n for n in names if n])


if __name__ == "__main__":
    sys.exit(main())
