#!/usr/bin/env python3
"""Render the paper's abstract as plain text for the CMT submission form.

Usage: python3 scripts/cmt_abstract.py <paper dir>
Reads the abstract from <paper>/vldb.tex, substitutes the generated number
macros (eval/numbers*.tex), strips LaTeX, and writes <paper>/cmt_abstract.txt.
"""
import glob
import os
import re
import sys

OUT = sys.argv[1] if len(sys.argv) > 1 else "../paper"

macros = {}
for f in glob.glob(os.path.join(OUT, "eval", "numbers*.tex")):
    for name, val in re.findall(r"\\newcommand\{\\(\w+)\}\{(.*)\\xspace\}", open(f).read()):
        macros[name] = val

tex = open(os.path.join(OUT, "vldb.tex")).read()
a = tex[tex.index("\\begin{abstract}") + len("\\begin{abstract}"):tex.index("\\end{abstract}")]
a = re.sub(r"\\(num\w+)(\{\})?", lambda m: macros.get(m.group(1), "??"), a)
for old, new in [("\\cola{}", "CoLA"), ("\\cola", "CoLA"), ("\\%", "%"), ("\\,", " "), ("~", " "),
                 ("--", "–"), ("{,}", ","), ("\\&", "&")]:
    a = a.replace(old, new)
a = re.sub(r"\\emph\{([^}]*)\}", r"\1", a)
a = re.sub(r"\$([^$]*)\$", r"\1", a)
a = a.replace("{", "").replace("}", "")
a = re.sub(r"\s+", " ", a).strip()
if "??" in a or "\\" in a:
    print("warning: unresolved macro or LaTeX left in the abstract", file=sys.stderr)
with open(os.path.join(OUT, "cmt_abstract.txt"), "w") as fh:
    fh.write(a + "\n")
print(a)
print(f"\n{len(a.split())} words, {len(a)} characters", file=sys.stderr)
