#!/usr/bin/env python3
"""Strip // # /* */ comments from source files while keeping code identical.

Rules:
- Go/JS/TS/Rust: state machine over strings (", ', `) removes // and /* */
  comments. Go compiler directives (//go:embed, //go:build, // +build,
  //go:generate) are kept because removing them breaks the build.
- CSS: /* */ blocks removed.
- Shell: line comments removed, shebang kept.
- .env: full-line # comments removed (values are never touched).
- SQL migrations are intentionally skipped: their bytes are checksummed by
  schema_migrations and any change would brick startup on existing databases.
"""
import re
import subprocess
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
GO_DIRECTIVE = re.compile(r"^//(\s*)(go:|build|\+build)")


def strip_c_like(text: str, keep_directives: bool = False) -> str:
    out = []
    i = 0
    n = len(text)
    state = None
    while i < n:
        ch = text[i]
        nxt = text[i + 1] if i + 1 < n else ""
        if state is None:
            if ch == "/" and nxt == "/":
                start = i
                i += 2
                while i < n and text[i] != "\n":
                    i += 1
                comment = text[start:i]
                if keep_directives and GO_DIRECTIVE.match(comment):
                    out.append(comment)
                if out and out[-1][-1:] not in ("", " ", "\t", "\n"):
                    out.append(" ")
                continue
            if ch == "/" and nxt == "*":
                i += 2
                while i + 1 < n and not (text[i] == "*" and text[i + 1] == "/"):
                    i += 1
                i = min(i + 2, n)
                if out and out[-1][-1:] not in ("", " ", "\t", "\n"):
                    out.append(" ")
                continue
            if ch == '"':
                state = '"'
            elif ch == "'":
                state = "'"
            elif ch == "`":
                state = "`"
            out.append(ch)
            i += 1
            continue
        if state in ('"', "'", "`"):
            if ch == "\\" and state != "`":
                out.append(ch)
                if i + 1 < n:
                    out.append(text[i + 1])
                i += 2
                continue
            if ch == state:
                state = None
            out.append(ch)
            i += 1
            continue
    return "".join(out)


def strip_rust(text: str) -> str:
    out = []
    i = 0
    n = len(text)
    state = None
    raw_hashes = 0
    while i < n:
        ch = text[i]
        nxt = text[i + 1] if i + 1 < n else ""
        if state is None:
            if ch == "/" and nxt == "/":
                i += 2
                while i < n and text[i] != "\n":
                    i += 1
                if out and out[-1][-1:] not in ("", " ", "\t", "\n"):
                    out.append(" ")
                continue
            if ch == "/" and nxt == "*":
                i += 2
                while i + 1 < n and not (text[i] == "*" and text[i + 1] == "/"):
                    i += 1
                i = min(i + 2, n)
                if out and out[-1][-1:] not in ("", " ", "\t", "\n"):
                    out.append(" ")
                continue
            if ch == "r" and (nxt == '"' or nxt == "#"):
                j = i + 1
                hashes = 0
                while j < n and text[j] == "#":
                    hashes += 1
                    j += 1
                if j < n and text[j] == '"':
                    out.append(text[i:j + 1])
                    i = j + 1
                    state = "raw"
                    raw_hashes = hashes
                    continue
            if ch == '"':
                state = '"'
            elif ch == "'":
                state = "'"
            out.append(ch)
            i += 1
            continue
        if state == '"':
            if ch == "\\":
                out.append(ch)
                if i + 1 < n:
                    out.append(text[i + 1])
                i += 2
                continue
            if ch == '"':
                state = None
            out.append(ch)
            i += 1
            continue
        if state == "'":
            if ch == "\\":
                out.append(ch)
                if i + 1 < n:
                    out.append(text[i + 1])
                i += 2
                continue
            if ch == "'":
                state = None
            out.append(ch)
            i += 1
            continue
        if state == "raw":
            closing = '"' + "#" * raw_hashes
            if text.startswith(closing, i):
                out.append(closing)
                i += len(closing)
                state = None
                continue
            out.append(ch)
            i += 1
            continue
    return "".join(out)


def strip_css(text: str) -> str:
    return re.sub(r"/\*.*?\*/", "", text, flags=re.S)


def strip_shell(text: str) -> str:
    lines = text.splitlines(keepends=True)
    out = []
    for index, line in enumerate(lines):
        if index == 0 and line.startswith("#!"):
            out.append(line)
            continue
        stripped = line.lstrip()
        if stripped.startswith("#") and not stripped.startswith("#!"):
            continue
        out.append(line)
    return "".join(out)


def strip_env(text: str) -> str:
    lines = text.splitlines(keepends=True)
    return "".join(line for line in lines if not line.lstrip().startswith("#"))


def collapse_blank(text: str) -> str:
    return re.sub(r"\n{3,}", "\n\n", text)


def process(path: Path) -> bool:
    try:
        original = path.read_text(encoding="utf-8")
    except UnicodeDecodeError:
        return False
    suffix = path.suffix
    name = path.name
    if suffix == ".go":
        updated = strip_c_like(original, keep_directives=True)
    elif suffix in (".js", ".ts"):
        updated = strip_c_like(original)
    elif suffix == ".rs":
        updated = strip_rust(original)
    elif suffix == ".css":
        updated = strip_css(original)
    elif suffix == ".sh":
        updated = strip_shell(original)
    elif name == ".env":
        updated = strip_env(original)
    else:
        return False
    updated = collapse_blank(updated)
    if updated != original:
        path.write_text(updated, encoding="utf-8")
        return True
    return False


def main() -> None:
    changed = 0
    patterns = ["internal/**/*.go", "cmd/**/*.go", "api/**/*.go", "*.go",
                "web/static/js/*.js", "web/static/css/*.css",
                "web/templates/**/*.html", "tools/**/*.rs", "scripts/*.sh", ".env"]
    seen = set()
    for pattern in patterns:
        for path in ROOT.glob(pattern):
            if path.is_file() and path not in seen:
                seen.add(path)
                if process(path):
                    changed += 1
                    print(f"stripped: {path.relative_to(ROOT)}")
    print(f"{changed} files changed")
    go_files = [p for p in seen if p.suffix == ".go"]
    if go_files:
        subprocess.run(["gofmt", "-w", *[str(p) for p in go_files]], check=False)


if __name__ == "__main__":
    sys.exit(main())
