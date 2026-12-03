#!/usr/bin/env python3
"""Check Git's staged paths and contents without printing matched values."""
import argparse
import ipaddress
import re
import subprocess
import sys


PRIVATE_KEY = re.compile(r"-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----")
INTERNAL_DOMAIN = re.compile(r"\b(?:[a-z0-9][a-z0-9-]*\.)+(?:internal|corp|lan|local)\b", re.I)
IPV4 = re.compile(r"(?<!\d)(?<!\d\.)(?:[0-9]{1,3}\.){3}[0-9]{1,3}(?!\d|\.\d)")
IPV6 = re.compile(r"(?<![\w:])(?:[a-f0-9]{0,4}:){2,7}[a-f0-9:.]{0,15}(?![\w:])", re.I)
ASSIGNMENT = re.compile(
    r"""^\s*(?:export\s+)?["']?(?:[A-Z][A-Z0-9_-]*[_-])?"""
    r"""(?:password|access[_-]?key[_-]?(?:id|secret)|(?:api[_-]?)?token|"""
    r"""session[_-]?(?:id|uuid)|client[_-]?secret|authorization)["']?"""
    r"""\s*[:=]\s*([^\r\n]+)$""",
    re.I,
)
SAFE_EXAMPLES = re.compile(
    r"^(?:\*+|<[^>]+>|\$\S+|\${[^}]+}|\$\{\{[ \t]*github\.token[ \t]*\}\}|"
    r"null|none|true|false|"
    r"(?:example|placeholder|synthetic)(?:[-_][\w-]+)?)$",
    re.I,
)
DOCUMENTATION = tuple(map(ipaddress.ip_network, (
    "192.0.2.0/24", "198.51.100.0/24", "203.0.113.0/24", "2001:db8::/32",
)))


def git(*args):
    return subprocess.check_output(("git", *args), stderr=subprocess.DEVNULL)


def rules(line, go_source=False):
    if PRIVATE_KEY.search(line):
        yield "private key marker"
    if INTERNAL_DOMAIN.search(line):
        yield "internal domain"
    match = ASSIGNMENT.match(line)
    if match:
        raw_value = match[1].split(" #", 1)[0].strip()
        if not go_source or raw_value.startswith(('"', '`')):
            value = raw_value.rstrip(",").strip("\"'`")
            if value and not SAFE_EXAMPLES.fullmatch(value):
                yield "credential assignment"
    for pattern in (IPV4, IPV6):
        for candidate in pattern.findall(line):
            try:
                address = ipaddress.ip_address(candidate)
            except ValueError:
                continue
            if address.is_loopback or address.is_unspecified:
                continue
            if any(address in network for network in DOCUMENTATION):
                continue
            yield "non-documentation IP address"
            break


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--all", action="store_true", help="check the full index")
    args = parser.parse_args()
    names = git("ls-files", "--cached", "-z") if args.all else git(
        "diff", "--cached", "--name-only", "--diff-filter=ACMR", "-z",
    )
    failures = 0
    for index, raw in enumerate(dict.fromkeys(filter(None, names.split(b"\0"))), 1):
        path = raw.decode("utf-8", "surrogateescape")
        findings = set(rules(path))
        if path.lower().endswith((".key", ".pem", ".p12", ".pfx")):
            findings.add("credential file extension")
        for issue in sorted(findings):
            print(f"Staged entry {index}, path: {issue}", file=sys.stderr)
            failures += 1
        blob = git("show", ":" + path)
        if b"\0" in blob:
            continue
        for line_number, line in enumerate(blob.decode("utf-8", "replace").splitlines(), 1):
            for issue in sorted(set(rules(line, go_source=path.endswith(".go")))):
                print(f"Staged entry {index}, line {line_number}: {issue}", file=sys.stderr)
                failures += 1
    return int(failures > 0)


if __name__ == "__main__":
    try:
        sys.exit(main())
    except subprocess.CalledProcessError:
        print("Unable to read the Git index.", file=sys.stderr)
        sys.exit(2)
