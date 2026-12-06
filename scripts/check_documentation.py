#!/usr/bin/env python3
"""Check bilingual navigation, paired examples and CLI help in shell examples."""

import argparse
import json
import os
import re
import shlex
import subprocess
from pathlib import Path
from tempfile import TemporaryDirectory
from urllib.parse import unquote, urlsplit


ROOT = Path(__file__).resolve().parents[1]
PAIRS = (
    ("README.md", "README.zh-CN.md", False),
    ("docs/README.md", "docs/README.zh-CN.md", True),
    ("docs/usage-en.md", "docs/usage-zh.md", True),
    ("docs/agents.en.md", "docs/agents.md", True),
    ("docs/sandbox-migration.en.md", "docs/sandbox-migration.md", True),
    ("examples/README.en.md", "examples/README.md", True),
    ("powershell/README.md", "powershell/README.zh-CN.md", True),
)
FENCE = re.compile(r"^```([^\n]*)\n(.*?)^```[^\n]*$", re.M | re.S)
LINK = re.compile(r"\[[^\]\n]*\]\(([^\n )]+)\)")


def prose(path):
    return FENCE.sub("", path.read_text(encoding="utf-8"))


def local_links(path):
    for link in LINK.findall(prose(path)):
        url = urlsplit(link)
        if not url.scheme and not url.netloc:
            yield (path.parent / unquote(url.path)).resolve() if url.path else path, unquote(url.fragment)


def headings(path):
    return {
        re.sub(r"[^\w-]", "", line.lower().replace(" ", "-"))
        for line in re.findall(r"^#{1,6} (.+)$", prose(path), re.M)
    }


def shell_cli_examples(doc):
    text = doc.read_text(encoding="utf-8")
    for block in FENCE.finditer(text):
        if block[1] not in ("sh", "bash"):
            continue
        first_line = text.count("\n", 0, block.start(2)) + 1
        for number, line in enumerate(block[2].splitlines(), first_line):
            if "zsvirt" not in line:
                continue
            parser = shlex.shlex(line, posix=True, punctuation_chars="|&;<>")
            parser.whitespace_split = True
            tokens = list(parser)
            for index, token in enumerate(tokens):
                if token != "zsvirt" or (index and tokens[index - 1] not in ("|", "&&", ";")):
                    continue
                end = next((i for i in range(index + 1, len(tokens))
                            if tokens[i] in ("|", "&&", ";", "<", ">", ">>")), len(tokens))
                yield number, tuple(tokens[index + 1:end])


def check_cli_examples(docs, binary):
    reference = json.loads((ROOT / "docs/reference/commands.json").read_text(encoding="utf-8"))
    commands = {entry["help"]: entry for entry in reference["commands"]}
    failures = []
    seen = set()
    with TemporaryDirectory(prefix="zsvirt-docs-examples-") as directory:
        config = Path(directory) / "config.yaml"
        env = dict(os.environ, ZSVIRT_CONFIG=str(config))
        for doc in sorted(docs):
            for line, example in shell_cli_examples(doc):
                if example in seen:
                    continue
                seen.add(example)
                # The help flag must precede the positional separator to stay read-only.
                index = example.index("--") if "--" in example else len(example)
                probe = subprocess.run(
                    [binary, *example[:index], "--help", *example[index:]], env=env,
                    capture_output=True, encoding="utf-8", timeout=15,
                )
                help_text = "\n".join(part.rstrip() for part in probe.stdout.splitlines()).strip()
                entry = commands.get(help_text, {})
                root_help = entry.get("command") == "zsvirt" and example in (("--help",), ("-h",), ("--version",))
                if probe.returncode != 0 or probe.stderr.strip() or not (entry.get("leaf") or root_help):
                    failures.append(f"{doc.relative_to(ROOT)}:{line} has an invalid zsvirt example")
        if config.exists():
            failures.append("CLI example help created a configuration file")
    return failures, len(seen)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", type=Path, help="Validate shell examples against this built CLI")
    args = parser.parse_args()
    docs = {ROOT / "docs/reference/commands.md", ROOT / "docs/reference/baseline.md"}
    problems = []
    for en, zh, compare_examples in PAIRS:
        left, right = ROOT / en, ROOT / zh
        docs.update((left, right))
        for origin, partner in ((left, right), (right, left)):
            if not any(target == partner for target, _ in local_links(origin)):
                problems.append(f"{origin.relative_to(ROOT)} is missing its language link")
        if compare_examples and FENCE.findall(left.read_text(encoding="utf-8")) != FENCE.findall(right.read_text(encoding="utf-8")):
            problems.append(f"Command examples differ in {en} and {zh}")
    for doc in sorted(docs):
        for target, anchor in local_links(doc):
            if not target.is_relative_to(ROOT) or not target.is_file():
                problems.append(f"{doc.relative_to(ROOT)} has an invalid local link")
            elif anchor and target.suffix == ".md" and anchor not in headings(target):
                problems.append(f"{doc.relative_to(ROOT)} has an invalid anchor: {anchor}")
    examples = 0
    if args.cli:
        failures, examples = check_cli_examples(docs, args.cli.resolve(strict=True))
        problems.extend(failures)
    if problems:
        raise SystemExit("\n".join(problems))
    print("Bilingual navigation, links and paired examples passed.")
    if args.cli:
        print(f"Validated {examples} shell CLI examples against the generated command reference.")


if __name__ == "__main__":
    main()
