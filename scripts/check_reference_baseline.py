#!/usr/bin/env python3
"""Compare the local BMAD matrix with a pinned reference CLI checkout."""
from collections import Counter
import argparse
import json
from pathlib import Path
import re
import subprocess
import sys


COMMIT = "9d6c7175c444a6bded33f3215217d86beff78cc4"
PACKAGING_GROUPS = ("entries", "lifecycleHelp", "inventoryHelp", "deviceHelp", "platformHelp")


def names_from_rows(text):
    return re.findall(r"^\| `([^`]+)` \|", text, flags=re.M)


def compare(name, expected, actual, size):
    upstream, matrix = Counter(expected), Counter(actual)
    missing, extra = sorted(upstream.keys() - matrix), sorted(matrix.keys() - upstream)
    duplicates = sorted(key for key in matrix if matrix[key] > 1 or upstream[key] > 1)
    duplicates += sorted(key for key in upstream.keys() - matrix if upstream[key] > 1)
    print(f"{name}: {sum(matrix.values())}/{size}")
    for label, entries in (("missing", missing), ("extra", extra), ("duplicates", duplicates)):
        if entries:
            print(f"  {label}: {', '.join(entries)}")
    return not (missing or extra or duplicates) and len(expected) == len(actual) == size


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("reference_checkout")
    parser.add_argument("matrix", type=Path)
    args = parser.parse_args()

    def git(*params):
        return subprocess.check_output(("git", "-C", args.reference_checkout, *params), text=True)

    def source(path):
        return git("show", f"{COMMIT}:{path}")

    commands = json.loads(source("docs/reference/commands.json"))["commands"]
    cli = [row["command"].removeprefix("zstack-cli ") for row in commands if row["leaf"]]
    build = source("powershell/packaging/Build-Package.ps1")
    capabilities = json.loads(source("powershell/contracts/cli-capabilities.json"))["capabilities"]
    if any(row["sourceStatus"] != "verified-locally" for row in capabilities.values()):
        raise ValueError("reference packaging capabilities changed")
    files = set(git("ls-tree", "-r", "--name-only", COMMIT, "powershell/public").splitlines())
    native = []
    for group in PACKAGING_GROUPS:
        block = re.search(rf"\${group} = \[ordered\]@\{{(.*?)\n\}}", build, flags=re.S)
        if not block:
            raise ValueError(f"reference packaging group missing: {group}")
        for name, script in re.findall(r"'([\w-]+)' = '([^']+)'", block[1]):
            if group != "entries":
                script = name.replace("-Cloud", "-") + ".ps1"
            if f"powershell/public/{script}" not in files:
                raise ValueError(f"reference script missing: {script}")
            native.append(name.replace("-Cloud", "-ZStack"))
    compat_doc = source("powershell/contracts/compatibility.md").partition("The opt-in")[0]
    matrix = args.matrix.read_text(encoding="utf-8")
    cli_section, _, rest = matrix.partition("## PowerShell")
    native_section, _, rest = rest.partition("## PowerCLI")
    compat_section, _, _ = rest.partition("## Sandbox")
    return int(not all((
        compare("CLI", cli, names_from_rows(cli_section), 212),
        compare("PowerShell", native, names_from_rows(native_section), 57),
        compare("PowerCLI", names_from_rows(compat_doc), names_from_rows(compat_section), 8),
    )))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError, subprocess.CalledProcessError) as err:
        print(f"Reference check could not run: {err}", file=sys.stderr)
        sys.exit(2)
