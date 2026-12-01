#!/usr/bin/env python3
"""Precise text patcher for tab-indented Go files."""
import sys

def patch(path, old, new, count=1):
    with open(path, "r", encoding="utf-8") as f:
        content = f.read()
    if old not in content:
        print(f"FAIL: pattern not found in {path}")
        print("---pattern---")
        print(old)
        sys.exit(1)
    if count == 1 and content.count(old) > 1:
        print(f"FAIL: pattern appears {content.count(old)} times in {path}")
        sys.exit(1)
    content = content.replace(old, new, count)
    with open(path, "w", encoding="utf-8") as f:
        f.write(content)
    print(f"OK: patched {path}")

if __name__ == "__main__":
    path, oldfile, newfile = sys.argv[1], sys.argv[2], sys.argv[3]
    with open(oldfile, "r", encoding="utf-8") as f:
        old = f.read()
    with open(newfile, "r", encoding="utf-8") as f:
        new = f.read()
    patch(path, old, new)
