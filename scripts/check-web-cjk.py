#!/usr/bin/env python3
"""Check that the static web UI export (`web/out`) leaks no Chinese or Korean text.

The UI's default rendering is English; other languages come from the
`web/messages/*.json` catalogs at runtime. A hardcoded Chinese or Korean string
in a rendered component would show up in the exported HTML regardless of the
selected language, and nobody notices until they look. This script blocks that
regression at the merge gate.

How it checks
-------------
It scans the **raw content** of every `.html` file under `web/out` (rendered
markup plus inline scripts and React Server Components flight data) and exits
with code 1 if it finds any Han ideograph or Hangul syllable/jamo. It reads the
raw content because visible text also travels in flight data (JSON-like strings)
inside the HTML; stripping tags would miss that path.

Out of scope (known limits)
---------------------------
The gate only sees the static export. It cannot check what the browser renders
at runtime in MOCK mode (`NEXT_PUBLIC_MOCK=1`, used by the public demo):
`web/src/lib/mock/data.ts`, `handler.ts` and hardcoded page samples are fetched
by `mockHandle()` after hydration and live only in the JS bundle. That surface
is guarded by source review. Chinese or Korean left in rendered source files
must be one of: a code comment, an i18n fallback that `t.has(...)` keeps from
being used, a backend wire-format token (chat mention labels, the `[模型]`
decision-source sentinel), a literal shown only for its own locale (such as the
language switcher labels), or a protected string the code matches on.

What is detected
----------------
- Han: CJK Extension A + Unified Ideographs (U+3400-U+9FFF), Compatibility
  Ideographs (U+F900-U+FAFF), supplementary planes Extension B+ (U+20000-U+2FFFF).
- Hangul: syllables (U+AC00-U+D7A3), jamo (U+1100-U+11FF) and compatibility
  jamo (U+3130-U+318F).
Kana and full-width punctuation are not checked, to avoid false positives from
preserved evidence quotes or code blocks.

Intentional exceptions
----------------------
The exported HTML currently has no Chinese or Korean at all, so the allow list
is empty. If a character must stay on screen on purpose, add it to `ALLOWED`
with a comment explaining why, so the gate stays strict and only lets the
intended exception through.

Standard library only; no network access.
Run: `python3 -I scripts/check-web-cjk.py [out directory]`
(The default is `web/out` under the repository root. CI calls it as
`python3 -I ../scripts/check-web-cjk.py` from the `web` working directory.)
"""
import os
import re
import subprocess
import sys

CJK = re.compile(
    r"[㐀-鿿豈-﫿\U00020000-\U0002ffff"  # Han
    r"가-힣ᄀ-ᇿ㄰-㆏]"  # Hangul
)

# Characters deliberately kept on screen. Empty today: any Han or Hangul fails
# the gate. When adding an exception, record the characters and the reason.
# e.g. ALLOWED = {"中", "文"}  # language switcher '中文' label
ALLOWED: set = set()


def find_out_dir() -> str:
    """Return the `out` directory to check.

    Uses the path given as an argument, otherwise `web/out` under the git root.
    """
    if len(sys.argv) > 1:
        return os.path.abspath(sys.argv[1])
    root = subprocess.check_output(
        ["git", "rev-parse", "--show-toplevel"], text=True
    ).strip()
    return os.path.join(root, "web", "out")


def main() -> int:
    out_dir = find_out_dir()
    if not os.path.isdir(out_dir):
        print(
            f"error: directory to check does not exist: {out_dir}\n"
            "Run `npm run build:static` to create the static export first."
        )
        return 2

    checked = 0
    offenders = []  # (relative path, character count, preview)
    for dirpath, _dirnames, filenames in os.walk(out_dir):
        for name in filenames:
            if not name.endswith(".html"):
                continue
            checked += 1
            path = os.path.join(dirpath, name)
            with open(path, encoding="utf-8", errors="ignore") as fh:
                text = fh.read()
            found = [ch for ch in CJK.findall(text) if ch not in ALLOWED]
            if found:
                rel = os.path.relpath(path, out_dir)
                kinds = "".join(sorted(set(found)))
                offenders.append((rel, len(found), kinds))

    print(f"Checked {checked} HTML files (in {out_dir})")
    if offenders:
        print(f"Chinese/Korean leaked into {len(offenders)} user-facing HTML files:")
        for rel, count, kinds in offenders:
            preview = kinds if len(kinds) <= 30 else kinds[:30] + "…"
            print(f"  out/{rel}: {count} characters · distinct {preview}")
        print(
            "\nMove the text into web/messages/*.json, or, if it must stay on "
            "purpose, add it to ALLOWED in scripts/check-web-cjk.py with a reason."
        )
        return 1
    if checked == 0:
        print("warning: no HTML files checked; make sure the build succeeded.")
        return 2
    print("No Chinese or Korean in the user-facing HTML.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
