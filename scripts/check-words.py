#!/usr/bin/env python3
"""check-words: fails when a user-visible string in web/src or core/internal
carries a word that names Mandate's internals (samples, replays, budgets,
the AI provider...) instead of what happened to the person.

What it reads: string literals in Go (not comments), string literals and
template text in TypeScript, and in Svelte the markup text and the
<script> literals (not comments, not <style>). Test files, test data, the
operator's own admin pages and the lines in scripts/check-words-allow.txt
are left out. Run: python3 -I scripts/check-words.py (make words).
"""
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
PATHS = ["web/src", "core/internal"]

BANNED = [
    r"samples?", r"sampled", r"replay(?:s|ed|ing)?", r"recordings?", r"h[a]ckathons?", r"h[a]rness(?:es)?",
    r"judg(?:e|es|ed|ing)", r"allowances?", r"budgets?", r"gemini", r"ai provider", r"billing",
    r"made[ -]up", r"example team", r"quotas?", r"credits", r"your copy", r"our own",
    r"service operator", r"people who run", r"did not answer", r"ai service", r"first grades", r"watch set",
    r"done by", r"who does what", r"by ai", r"in code", r"second pass",
]
WORD = re.compile(r"(?<![A-Za-z0-9_])(" + "|".join(BANNED) + r")(?![A-Za-z0-9_])", re.I)

# test files, test data and the operator's own pages (its usage words may stay)
SKIP = [
    re.compile(p) for p in [
        r"_test\.go$", r"\.test\.ts$", r"/testdata/", r"/testkit/", r"/jupitertest/",
        r"^web/src/routes/(?:\(app\)/)?admin/", r"^web/src/lib/admin", r"^core/internal/api/admin[^/]*\.go$",
    ]
]


# literals that are not words for a person: an identifier or key with no space ("budget", "gemini-3.5-flash"),
# a struct tag, SQL, a regular expression
CODE = re.compile(r"^[A-Za-z0-9_.:/\-]*$|^\s*(?:json|db):\"|^\s*(?:select|insert|update|delete|with|create|alter)\s|^\(\?i\)", re.I)


def load_allow():
    out = []
    p = os.path.join(ROOT, "scripts", "check-words-allow.txt")
    if os.path.exists(p):
        for line in open(p, encoding="utf-8"):
            line = line.rstrip("\n")
            if not line.strip() or line.lstrip().startswith("#"):
                continue
            path, _, text = line.partition(": ")
            out.append((path.strip(), text.strip()))
    return out


def go_strings(src):
    """(line, text) of each Go string literal, comments skipped."""
    i, n, line = 0, len(src), 1
    while i < n:
        c = src[i]
        if c == "\n":
            line += 1
            i += 1
        elif src.startswith("//", i):
            j = src.find("\n", i)
            i = n if j < 0 else j
        elif src.startswith("/*", i):
            j = src.find("*/", i + 2)
            j = n if j < 0 else j + 2
            line += src.count("\n", i, j)
            i = j
        elif c == '"' or c == "'":
            j = i + 1
            while j < n and src[j] != c and src[j] != "\n":
                j += 2 if src[j] == "\\" else 1
            yield line, src[i + 1:j]
            i = j + 1
        elif c == "`":
            j = src.find("`", i + 1)
            j = n if j < 0 else j
            yield line, src[i + 1:j]
            line += src.count("\n", i, j)
            i = j + 1
        else:
            i += 1


def ts_strings(src, line0=1):
    """(line, text) of each TS/JS string literal and template text, comments skipped."""
    i, n, line = 0, len(src), line0
    while i < n:
        c = src[i]
        if c == "\n":
            line += 1
            i += 1
        elif src.startswith("//", i):
            j = src.find("\n", i)
            i = n if j < 0 else j
        elif src.startswith("/*", i):
            j = src.find("*/", i + 2)
            j = n if j < 0 else j + 2
            line += src.count("\n", i, j)
            i = j
        elif c in "\"'`":
            j = i + 1
            while j < n and src[j] != c and not (c != "`" and src[j] == "\n"):
                j += 2 if src[j] == "\\" else 1
            text = src[i + 1:j]
            if c == "`":
                text = re.sub(r"\$\{[^}]*\}", " ", text)
            yield line, text
            line += src.count("\n", i, j)
            i = j + 1
        else:
            i += 1


def svelte_strings(src):
    """(line, text) of a Svelte file's script literals and markup text."""
    out = []
    pos = 0
    for m in re.finditer(r"<(script|style)\b[^>]*>(.*?)</\1>", src, re.S):
        markup = src[pos:m.start()]
        out += markup_text(markup, src.count("\n", 0, pos) + 1)
        if m.group(1) == "script":
            out += list(ts_strings(m.group(2), src.count("\n", 0, m.start(2)) + 1))
        pos = m.end()
    out += markup_text(src[pos:], src.count("\n", 0, pos) + 1)
    return out


def markup_text(s, line0):
    # comments out, then tags' attribute strings and {expressions} read as code, the rest as text
    s = re.sub(r"<!--.*?-->", lambda m: "\n" * m.group(0).count("\n"), s, flags=re.S)
    out = []
    for m in re.finditer(r"\{([^{}]*)\}", s):
        out += list(ts_strings(m.group(1), line0 + s.count("\n", 0, m.start())))
    for m in re.finditer(r"<[A-Za-z][^>]*>", s):
        for a in re.finditer(r"=\"([^\"]*)\"", m.group(0)):
            out.append((line0 + s.count("\n", 0, m.start()), re.sub(r"\{[^}]*\}", " ", a.group(1))))
    text = re.sub(r"<[^>]*>", lambda m: "\n" * m.group(0).count("\n"), s)
    text = re.sub(r"\{[^{}]*\}", lambda m: "\n" * m.group(0).count("\n"), text)
    for k, ln in enumerate(text.split("\n")):
        if ln.strip():
            out.append((line0 + k, ln))
    return out


def main():
    allow = load_allow()
    bad = 0
    files = 0
    for base in PATHS:
        for d, _, names in os.walk(os.path.join(ROOT, base)):
            for name in names:
                p = os.path.relpath(os.path.join(d, name), ROOT)
                if any(r.search(p) for r in SKIP):
                    continue
                if name.endswith(".go"):
                    kind = go_strings
                elif name.endswith(".ts"):
                    kind = ts_strings
                elif name.endswith(".svelte"):
                    kind = svelte_strings
                else:
                    continue
                files += 1
                src = open(os.path.join(ROOT, p), encoding="utf-8").read()
                for line, text in kind(src):
                    if CODE.search(text):
                        continue
                    for m in WORD.finditer(text):
                        if any(a == p and t in text for a, t in allow):
                            continue
                        bad += 1
                        print(f"{p}:{line}: \"{m.group(1)}\" in: {text.strip()[:120]}")
    if bad:
        print(f"check-words: {bad} banned {'word' if bad == 1 else 'words'} in user-visible strings, in {files} files.")
        print("Say what happened to the person instead, or, for an identifier, add the line to scripts/check-words-allow.txt.")
        return 1
    print(f"check-words: no banned words in user-visible strings, in {files} files.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
