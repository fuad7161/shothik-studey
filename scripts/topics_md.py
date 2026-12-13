#!/usr/bin/env python3
"""Build content/TOPICS.md from content/topics.csv and content/exams.json (the source of truth).

Run after editing topics.csv:  python3 scripts/topics_md.py
"""
import csv
import json
import sys
from collections import OrderedDict
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "content" / "topics.csv"
EXAMS = ROOT / "content" / "exams.json"
OUT = ROOT / "content" / "TOPICS.md"
PRIORITIES = ["High", "Medium", "Low"]
SUBJECTS = ["Bangla", "English", "GK", "Math", "Mental Ability", "Science", "ICT", "Geography", "Ethics"]
SECTIONS = OrderedDict([
    ("Bangla", ["Bangla"]),
    ("English", ["English"]),
    ("General Knowledge", ["GK"]),
    ("Math & Reasoning", ["Math", "Mental Ability"]),
    ("Science & Others", ["Science", "ICT", "Geography", "Ethics"]),
])


LEVEL = {"H": "Most important", "M": "Important", "L": "Low priority"}


def in_section(r, sec):
    for inc in sec["include"]:
        sub, _, grp = inc.partition("/")
        if r["subject"] == sub and (not grp or r["group"] == grp):
            return True
    return False


def n(x):
    return f"{x:,}"


def main():
    rows = list(csv.DictReader(SRC.open(encoding="utf-8")))
    exams = json.loads(EXAMS.read_text(encoding="utf-8"))["exams"]
    errors, seen = [], set()
    for i, r in enumerate(rows, start=2):
        r["target"] = int(r["target"])
        if r["subject"] not in SUBJECTS:
            errors.append(f"line {i}: unknown subject {r['subject']!r}")
        if r["priority"] not in PRIORITIES:
            errors.append(f"line {i}: priority must be High, Medium or Low")
        for e in exams:
            if r.get(e["key"]) not in ("H", "M", "L", "-"):
                errors.append(f"line {i}: column {e['key']} must be H, M, L or -")
        key = (r["subject"], r["topic"].lower())
        if key in seen:
            errors.append(f"line {i}: duplicate topic {r['topic']!r}")
        seen.add(key)
    if errors:
        sys.exit("\n".join(errors))

    def total(pred=lambda r: True):
        return sum(r["target"] for r in rows if pred(r))

    out = []
    w = out.append
    w("# shothik. topic list (all general govt job exams)\n")
    w("Generated from [`topics.csv`](topics.csv) by `scripts/topics_md.py`. **Edit the CSV, not this file.**\n")
    w("Covers the general (non-technical) MCQ part of Bangladesh's job exams: BPSC (BCS, non-cadre), banks")
    w("(Bangladesh Bank, govt and private banks), teaching (Primary, NTRCA, secondary), police and uniformed")
    w("services, ministries, departments and state bodies. Technical and professional posts (law, engineering,")
    w("medicine, programming, agriculture) are out of scope.\n")
    w("Topic names are exact: use them as the `topic` column in question CSVs.\n")
    w("## Priority levels\n")
    w("| Level | Meaning | What to do |")
    w("|---|---|---|")
    w("| **High** | Asked in most exams, almost every year | Build first. Show prominently in topic selection |")
    w("| **Medium** | Asked regularly, or mainly in some exams (e.g. only BCS or only bank) | Build second. Show normally |")
    w("| **Low** | Rarely asked | Build last. Show only under \"All topics\" |")
    w("")
    w("Per-exam columns, one per exam in exams.json: " + " · ".join(f"**{e['short']}** {e['name']}" for e in exams) + ".")
    w("**H** most important · **M** important · **L** low priority · **–** not in that exam's syllabus.")
    w("Each exam's marks and its topics in order of importance: [By exam](#by-exam) at the end.\n")

    w("## Totals\n")
    w("| Section | Subject | Topics | High | Medium | Low | Total |")
    w("|---|---|---|---|---|---|---|")
    for sec, subs in SECTIONS.items():
        for s in subs:
            sr = [r for r in rows if r["subject"] == s]
            w(f"| {sec} | {s} | {len(sr)} | " + " | ".join(
                n(sum(r['target'] for r in sr if r['priority'] == p)) for p in PRIORITIES)
              + f" | {n(sum(r['target'] for r in sr))} |")
    w(f"| **All** | | **{len(rows)}** | " + " | ".join(
        f"**{n(total(lambda r, p=p: r['priority'] == p))}**" for p in PRIORITIES) + f" | **{n(total())}** |")
    w("")
    w("| Section | Total |")
    w("|---|---|")
    for sec, subs in SECTIONS.items():
        w(f"| {sec} | {n(total(lambda r, subs=subs: r['subject'] in subs))} |")
    w("")
    hi = total(lambda r: r["priority"] == "High")
    w(f"**Order of work:** High topics first ({n(hi)}). The 50,000 goal = all High topics + the most-asked Medium topics.")
    w(f"Full coverage of every topic needs {n(total())}.\n")

    for s in SUBJECTS:
        sr = [r for r in rows if r["subject"] == s]
        w(f"## {s} — {n(sum(r['target'] for r in sr))} questions, {len(sr)} topics\n")
        groups = OrderedDict()
        for r in sr:
            groups.setdefault(r["group"], []).append(r)
        for g, gr in groups.items():
            w(f"### {g} — {n(sum(r['target'] for r in gr))}\n")
            w("| Topic | Priority | Questions | " + " | ".join(e["short"] for e in exams) + " | Covers |")
            w("|---|---|---|" + "---|" * len(exams) + "---|")
            for r in gr:
                lv = " | ".join(r[e["key"]].replace("-", "–") for e in exams)
                w(f"| {r['topic']} | {r['priority']} | {n(r['target'])} | {lv} | {r['covers']} |")
            w("")

    w("## By exam\n")
    for e in exams:
        meta = [f"{e['total']} marks"]
        if e.get("minutes"):
            meta.append(f"{e['minutes']} min")
        if e.get("negative"):
            meta.append(f"−{e['negative']:g} per wrong answer")
        if e.get("pass_pct"):
            meta.append(f"pass {e['pass_pct']}%")
        w(f"### {e['name']} ({e['name_bn']})\n")
        w(f"{' · '.join(meta)} · pattern: **{e['tag']}**. {e['status']}\n")
        w("| Section | Marks | Most important | Important | Low priority |")
        w("|---|---|---|---|---|")
        for sec in e["sections"]:
            cells = []
            for code in ("H", "M", "L"):
                names = [r["topic"] for r in rows if r[e["key"]] == code and in_section(r, sec)]
                cells.append(", ".join(names) or "–")
            w(f"| {sec['name']} | {sec['marks']} | " + " | ".join(cells) + " |")
        w("")

    OUT.write_text("\n".join(out), encoding="utf-8")
    print(f"{len(rows)} topics, {n(total())} questions "
          + ", ".join(f"{p} {n(total(lambda r, p=p: r['priority'] == p))}" for p in PRIORITIES)
          + f" -> {OUT.relative_to(ROOT)}")


if __name__ == "__main__":
    main()
