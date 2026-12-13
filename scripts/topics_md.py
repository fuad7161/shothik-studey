#!/usr/bin/env python3
"""Build content/TOPICS.md from content/topics.csv (the source of truth).

Run after editing topics.csv:  python3 scripts/topics_md.py
"""
import csv
import sys
from collections import OrderedDict
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "content" / "topics.csv"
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


def n(x):
    return f"{x:,}"


def main():
    rows = list(csv.DictReader(SRC.open(encoding="utf-8")))
    errors, seen = [], set()
    for i, r in enumerate(rows, start=2):
        r["target"] = int(r["target"])
        if r["subject"] not in SUBJECTS:
            errors.append(f"line {i}: unknown subject {r['subject']!r}")
        if r["priority"] not in PRIORITIES:
            errors.append(f"line {i}: priority must be High, Medium or Low")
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
    w("Covers the general (non-technical) part of BCS Prelim, bank jobs, Primary Asst. Teacher, NTRCA and other")
    w("9th–20th grade govt posts (ministries, departments, autonomous bodies).\n")
    w("Topic names are exact: use them as the `topic` column in question CSVs.\n")
    w("## Priority levels\n")
    w("| Level | Meaning | What to do |")
    w("|---|---|---|")
    w("| **High** | Asked in most exams, almost every year | Build first. Show prominently in topic selection |")
    w("| **Medium** | Asked regularly, or mainly in some exams (e.g. only BCS or only bank) | Build second. Show normally |")
    w("| **Low** | Rarely asked | Build last. Show only under \"All topics\" |")
    w("")
    w("Exams column: **BCS** · **Bank** · **Primary** (Asst. Teacher) · **NTRCA** · **Govt** (other ministry/department posts).\n")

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
            w("| Topic | Priority | Questions | Exams | Covers |")
            w("|---|---|---|---|---|")
            for r in gr:
                w(f"| {r['topic']} | {r['priority']} | {n(r['target'])} | {r['exams']} | {r['covers']} |")
            w("")

    OUT.write_text("\n".join(out), encoding="utf-8")
    print(f"{len(rows)} topics, {n(total())} questions "
          + ", ".join(f"{p} {n(total(lambda r, p=p: r['priority'] == p))}" for p in PRIORITIES)
          + f" -> {OUT.relative_to(ROOT)}")


if __name__ == "__main__":
    main()
