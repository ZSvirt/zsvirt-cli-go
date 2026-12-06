#!/usr/bin/env python3
"""Generate the command reference from a built zsvirt binary without API access."""

import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
from tempfile import TemporaryDirectory


ROOT = Path(__file__).resolve().parents[1]
COMMANDS = re.compile(r"^Available Commands:\n((?:  [a-z0-9-]+[^\n]*\n?)+)", re.M)
ALIASES = re.compile(r"^Aliases:\n  ([^\n]+)", re.M)
CATEGORIES = {
    "help": "discovery", "completion": "discovery", "version": "discovery",
    "get": "read", "describe": "read", "wait": "read", "doctor": "read",
    "monitor": "read", "zql": "read",
    "config": "local-config", "skill": "local-config", "sandbox": "tenant-sandbox",
    "login": "authentication", "logout": "authentication",
}


def collect(binary):
    found = []
    with TemporaryDirectory(prefix="zsvirt-docs-") as folder:
        env = {name: value for name, value in os.environ.items() if not name.startswith("ZSVIRT_")}
        env["ZSVIRT_CONFIG"] = str(Path(folder) / "config.yaml")

        def visit(parts):
            result = subprocess.run(
                [binary, *parts, "--help"], env=env, capture_output=True, encoding="utf-8",
                timeout=15, check=True,
            )
            help_text = "\n".join(line.rstrip() for line in result.stdout.splitlines()).strip()
            path = " ".join(("zsvirt", *parts))
            if result.stderr.strip() or not re.search(rf"^  {re.escape(path)}(?:[ \n]|$)", help_text, re.M):
                raise ValueError(f"Unexpected help output for {path}")
            children = COMMANDS.search(help_text)
            subcommands = [line.split()[0] for line in children[1].splitlines()] if children else []
            alias_section = ALIASES.search(help_text)
            names = [name.strip() for name in alias_section[1].split(",")] if alias_section else []
            aliases = [name for name in names if parts and name != parts[-1]]
            found.append({
                "aliases": aliases,
                "command": path,
                "category": CATEGORIES.get(parts[0], "mutation") if parts else "discovery",
                "leaf": not subcommands,
                "help": help_text,
            })
            for child in subcommands:
                visit((*parts, child))

        visit(())
        if Path(env["ZSVIRT_CONFIG"]).exists():
            raise ValueError("Help wrote a configuration file")
    return found


def render(commands):
    index = {
        "schemaVersion": 1,
        "source": "CLI --help",
        "notes": [
            "Command categories are discovery hints. Verify context, permissions and API support.",
            "Help and preview output do not establish that a write succeeded or a guest is ready.",
        ],
        "commands": commands,
    }
    sections = [
        "# CLI command reference",
        "Generated from zsvirt help. Run `make docs` to refresh the Markdown and JSON index.",
        "[English manual](../usage-en.md) · [简体中文使用手册](../usage-zh.md)",
        "## Index\n\n" + "\n".join(
            f"- [{item['command']}](#{item['command'].replace(' ', '-')})" for item in commands
        ),
    ]
    sections.extend(f"## {item['command']}\n\n```text\n{item['help']}\n```" for item in commands)
    return {
        "commands.json": json.dumps(index, ensure_ascii=False, indent=2) + "\n",
        "commands.md": "\n\n".join(sections) + "\n",
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", required=True)
    parser.add_argument("--check", action="store_true", help="Check the tracked index for drift")
    args = parser.parse_args()
    binary = shutil.which(args.cli)
    if not binary:
        parser.error("Build the CLI first with make build")
    try:
        outputs = render(collect(str(Path(binary).resolve())))
    except (OSError, subprocess.SubprocessError, ValueError) as error:
        parser.error(str(error))
    for name, contents in outputs.items():
        path = ROOT / "docs" / "reference" / name
        if args.check:
            if not path.exists() or path.read_text(encoding="utf-8") != contents:
                parser.error(f"Out of date: {path.relative_to(ROOT)}. Run make docs.")
        else:
            with path.open("w", encoding="utf-8", newline="\n") as stream:
                stream.write(contents)
    print("Command index " + ("matches CLI help." if args.check else "generated."))


if __name__ == "__main__":
    main()
