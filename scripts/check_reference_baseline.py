#!/usr/bin/env python3
"""Compare the local BMAD matrix with a pinned reference CLI checkout."""
from collections import Counter
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys

from generate_cli_docs import collect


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


def cli_targets(binary):
    paths = set()
    for row in collect(str(binary)):
        path = row["command"].removeprefix("zsvirt ")
        paths.add(path)
        parent, _, _ = path.rpartition(" ")
        paths.update(f"{parent} {alias}".strip() for alias in row["aliases"])
    return paths


def module_targets(pwsh, root):
    environment = dict(os.environ, ZSVIRT_AUDIT_MODULE_ROOT=str(root))
    script = """
$ErrorActionPreference = 'Stop'
$root = $env:ZSVIRT_AUDIT_MODULE_ROOT
$manifest = Join-Path $root 'ZSVirt.PowerCLI.psd1'
if (!(Test-Path -LiteralPath $manifest -PathType Leaf)) {
    $manifest = Join-Path $root 'module/ZSVirt.PowerCLI.psd1'
}
$native = Import-Module $manifest -PassThru
$compatibility = Import-Module (Join-Path $root 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1') -PassThru
@{ PowerShell = @($native.ExportedCommands.Keys); PowerCLI = @($compatibility.ExportedCommands.Keys) } |
    ConvertTo-Json -Compress
"""
    result = subprocess.run((pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script),
                            env=environment, capture_output=True, encoding="utf-8", timeout=30, check=True)
    if result.stderr.strip():
        raise ValueError("candidate PowerShell import produced diagnostics")
    return json.loads(result.stdout)


def compare_targets(name, section, available, target_column=None):
    unmapped = []
    invalid = []
    rows = [line.split(" | ") for line in section.splitlines() if line.startswith("| `")]
    for row in rows:
        reference = row[0][2:].strip("`")
        if target_column is not None and target_column >= len(row):
            invalid.append(f"{reference} (missing target column)")
            continue
        target = row[target_column] if target_column is not None else f"`{reference}`"
        if target == "—":
            unmapped.append(reference)
            continue
        if not re.fullmatch(r"`[^`]+`(?:、`[^`]+`)*", target):
            invalid.append(f"{reference} -> {target}")
            continue
        invalid.extend(f"{reference} -> {path}" for path in re.findall(r"`([^`]+)`", target) if path not in available)
    if invalid:
        print(f"{name}: candidate targets not found: {', '.join(invalid)}")
    else:
        print(f"{name}: {len(rows) - len(unmapped)}/{len(rows)} rows with confirmed candidate targets")
    if unmapped:
        print(f"  no target: {', '.join(sorted(unmapped))}")
    return not invalid


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("reference_checkout")
    parser.add_argument("matrix", type=Path)
    parser.add_argument("--cli", type=Path, help="Check mapped targets against this candidate CLI's actual help")
    parser.add_argument("--module-root", type=Path, help="Check mapped targets by importing this PowerShell candidate")
    parser.add_argument("--pwsh", default="pwsh", help="PowerShell executable for --module-root")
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
    names_match = all((
        compare("CLI", cli, names_from_rows(cli_section), 212),
        compare("PowerShell", native, names_from_rows(native_section), 57),
        compare("PowerCLI", names_from_rows(compat_doc), names_from_rows(compat_section), 8),
    ))
    if not names_match:
        return 1
    results = []
    if args.cli is not None:
        results.append(compare_targets("CLI", cli_section, cli_targets(args.cli.resolve(strict=True)), 2))
    if args.module_root is not None:
        pwsh = shutil.which(args.pwsh)
        if not pwsh:
            raise ValueError("PowerShell executable could not be found")
        exports = module_targets(pwsh, args.module_root.resolve(strict=True))
        results.append(compare_targets("PowerShell", native_section, exports["PowerShell"], 1))
        results.append(compare_targets("PowerCLI", compat_section, exports["PowerCLI"]))
    return int(not all(results))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (ValueError, OSError, subprocess.SubprocessError) as err:
        print(f"Reference check could not run: {err}", file=sys.stderr)
        sys.exit(2)
