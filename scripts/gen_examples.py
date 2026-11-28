#!/usr/bin/env python3
"""Generates assets/_examples/*.go from the example definitions.

Each file starts with a metadata header that the learning package parses:

    // title: ...
    // concept: ...
    // level: beginner|intermediate|advanced
    // outcome: success|deadlock|panic|race|leak
    // summary: ...
    // expected: ...
    // ---
"""
import os, subprocess, sys
sys.path.insert(0, os.path.dirname(__file__))
from examples_fundamentals import EXAMPLES as A
from examples_concurrency import EXAMPLES as B
from examples_patterns import EXAMPLES as C
from examples_problems import EXAMPLES as D

root = os.path.join(os.path.dirname(__file__), "..", "assets", "_examples")
for name, (title, concept, level, outcome, summary, expected, code) in {**A, **B, **C, **D}.items():
    fmt = subprocess.run(["gofmt"], input=code, capture_output=True, text=True)
    if fmt.returncode != 0:
        sys.exit(f"{name}: {fmt.stderr}")
    code = fmt.stdout
    path = os.path.join(root, name)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    header = "".join(f"// {k}: {v}\n" for k, v in [("title", title), ("concept", concept), ("level", level),
        ("outcome", outcome), ("summary", summary), ("expected", expected)])
    with open(path, "w") as f:
        f.write(header + "// ---\n" + code)
print(len({**A, **B, **C, **D}), "examples")
