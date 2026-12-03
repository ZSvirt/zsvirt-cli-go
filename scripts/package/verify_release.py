"""Verify the complete, signed release bundle for an existing tag."""
import argparse
import json
from pathlib import Path
import re
import struct
import subprocess
import tarfile
from tempfile import TemporaryDirectory
import zipfile

from build_candidates import MODULE_FILES, POWERSHELL_INSTALLER, RELEASE_NOTES, ROOT, TARGETS, UNIX_INSTALLER, sha256, stream_sha256


PUBLIC_KEY = "release-public-key.asc"
CHECKSUMS = "SHA256SUMS"
SIGNATURE = "SHA256SUMS.sig"
VERSION = r"(?:0|[1-9][0-9]*)"
TAG = re.compile(rf"v{VERSION}\.{VERSION}\.{VERSION}(?:-[A-Za-z0-9]+(?:[.-][A-Za-z0-9]+)*)?")
FINGERPRINT = re.compile(r"[a-fA-F0-9]{40}|[a-fA-F0-9]{64}")
POWERSHELL_PAYLOAD = (*MODULE_FILES, "module/bin/zsvirt.exe", "module/cli-build.json",
                      "LICENSE", "README.md", "README.zh-CN.md")
NUGET_METADATA = re.compile(
    r"ZSVirt\.PowerCLI\.nuspec|\[Content_Types\]\.xml|_rels/\.rels"
    r"|package/services/metadata/core-properties/[A-Za-z0-9_-]+\.psmdcp"
)


def archives_for(tag):
    if not TAG.fullmatch(tag):
        raise ValueError("Expected a version tag.")
    version = tag[1:]
    archives = {
        f"zsvirt_{version}_{system}_{arch}." + ("zip" if system == "windows" else "tar.gz")
        for system, arch in TARGETS
    }
    archives.add(f"zsvirt-powershell_{version}_windows_amd64.zip")
    if "-" not in version:
        archives.add(f"ZSVirt.PowerCLI.{version}.nupkg")
    return archives


def verify_signature(bundle, fingerprint):
    if not FINGERPRINT.fullmatch(fingerprint):
        raise ValueError("Expected the full release signing fingerprint.")
    pin = fingerprint.upper()
    with TemporaryDirectory(prefix="zsvirt-signature-") as home:
        gpg = ("gpg", "--no-options", "--homedir", home, "--batch", "--no-tty")
        subprocess.run((*gpg, "--import", str(bundle / PUBLIC_KEY)), capture_output=True, check=True)
        result = subprocess.run((*gpg, "--with-colons", "--fingerprint", "--list-keys"),
                                capture_output=True, check=True, text=True)
        primary = []
        pending = False
        for line in result.stdout.splitlines():
            fields = line.split(":")
            if fields[0] == "pub":
                pending = True
            elif fields[0] == "fpr" and pending:
                primary.append(fields[9])
                pending = False
        if primary != [pin]:
            raise ValueError("The bundle public key does not match the trusted release key.")
        status = subprocess.run((*gpg, "--status-fd", "1", "--verify", str(bundle / SIGNATURE), str(bundle / CHECKSUMS)),
                                capture_output=True, check=True, text=True)
        lines = [line.split() for line in status.stdout.splitlines() if line.startswith("[GNUPG:] ")]
        signatures = [parts for parts in lines if parts[1] == "VALIDSIG"]
        bad = {"BADSIG", "ERRSIG", "EXPSIG", "EXPKEYSIG", "REVKEYSIG"}
        if (len(signatures) != 1 or pin not in (signatures[0][2], signatures[0][-1])
                or any(parts[1] in bad for parts in lines)):
            raise ValueError("Expected one valid signature from the trusted release key.")


def zip_member(package, name):
    members = [entry for entry in package.infolist() if entry.filename == name]
    if len(members) != 1 or members[0].is_dir():
        raise ValueError(f"Expected exactly one file named {name} in the package.")
    return members[0]


def powershell_payload(archive, repository=False, allow_previous_installer=False):
    paths = {name: name.removeprefix("module/") if repository else name for name in POWERSHELL_PAYLOAD}
    expected = set(paths.values())
    with zipfile.ZipFile(archive) as package:
        if not repository and (not allow_previous_installer or POWERSHELL_INSTALLER.name in package.namelist()):
            expected.add(POWERSHELL_INSTALLER.name)
            with package.open(zip_member(package, POWERSHELL_INSTALLER.name)) as installer:
                if not allow_previous_installer and stream_sha256(installer) != sha256(POWERSHELL_INSTALLER):
                    raise ValueError("The PowerShell offline installer differs from the release source.")
        for entry in package.infolist():
            if entry.is_dir() or entry.filename in expected:
                continue
            if repository and NUGET_METADATA.fullmatch(entry.filename):
                continue
            raise ValueError(f"Unexpected PowerShell package file: {entry.filename}.")
        digests = {}
        for name, path in paths.items():
            with package.open(zip_member(package, path)) as member:
                digests[name] = stream_sha256(member)
    return digests


def matches_platform(binary, size, system, architecture):
    header = binary.read(64)
    if len(header) != 64:
        return False
    if system == "linux":
        # The ELF class, byte order and version precede e_type and e_machine.
        kind, machine = struct.unpack_from("<HH", header, 16)
        return (header[:7] == b"\x7fELF\x02\x01\x01" and kind in (2, 3)
                and machine == {"amd64": 62, "arm64": 183}.get(architecture))
    if system == "darwin":
        # These releases use thin 64-bit Mach-O executables.
        cpu, _, kind = struct.unpack_from("<III", header, 4)
        return (header[:4] == b"\xcf\xfa\xed\xfe" and kind == 2
                and cpu == {"amd64": 0x01000007, "arm64": 0x0100000C}.get(architecture))
    if system == "windows" and architecture == "amd64" and header[:2] == b"MZ":
        # e_lfanew points to the PE signature, COFF header and optional header.
        offset, = struct.unpack_from("<I", header, 60)
        if not 64 <= offset <= size - 26:
            return False
        binary.seek(offset)
        pe = binary.read(26)
        return (len(pe) == 26 and pe[:6] == b"PE\0\0\x64\x86"
                and bool(pe[22] & 2) and pe[24:26] == b"\x0b\x02")
    return False


def require_platform(binary, size, system, architecture):
    if not matches_platform(binary, size, system, architecture):
        raise ValueError(f"The CLI executable does not match the target platform {system}/{architecture}.")


def tar_member(package, name, *, executable=False, allow_missing=False):
    members = [entry for entry in package.getmembers() if entry.name == name]
    if not members and allow_missing:
        return None
    if len(members) != 1 or not members[0].isfile() or executable and not members[0].mode & 0o111:
        kind = "executable" if executable else "file"
        raise ValueError(f"Expected exactly one {kind} named {name} in the CLI archive.")
    return members[0]


def verify_published_notes(path):
    expected = (ROOT / RELEASE_NOTES).read_text(encoding="utf-8").rstrip("\n")
    published = path.read_text(encoding="utf-8")
    if published != expected and not published.startswith(expected + "\n"):
        raise ValueError("The GitHub release body does not start with the tag's bilingual release notes.")


def verify_bundle(bundle, tag, commit, fingerprint, previous_release=False):
    expected = archives_for(tag)
    paths = list(bundle.iterdir())
    if ({path.name for path in paths} != expected | {PUBLIC_KEY, CHECKSUMS, SIGNATURE}
            or any(not path.is_file() or path.is_symlink() for path in paths)):
        raise ValueError("Release files do not match the exact tag asset list.")
    verify_signature(bundle, fingerprint)
    actual = "".join(f"{sha256(bundle / name)}  {name}\n" for name in sorted(expected))
    if (bundle / CHECKSUMS).read_bytes() != actual.encode("ascii"):
        raise ValueError("Release SHA256SUMS does not match the expected files.")
    version = tag[1:]
    notes_digest = None if previous_release else sha256(ROOT / RELEASE_NOTES)
    installers = set()
    for system, architecture in TARGETS:
        if system == "windows":
            continue
        with tarfile.open(bundle / f"zsvirt_{version}_{system}_{architecture}.tar.gz", "r:gz") as package:
            member = tar_member(package, "zsvirt", executable=True)
            with package.extractfile(member) as binary:
                require_platform(binary, member.size, system, architecture)
            if notes_digest is not None:
                with package.extractfile(tar_member(package, RELEASE_NOTES)) as notes:
                    if stream_sha256(notes) != notes_digest:
                        raise ValueError(f"The {system}/{architecture} release notes differ from the release source.")
            installer = tar_member(package, UNIX_INSTALLER.name, executable=True, allow_missing=previous_release)
            if installer is None:
                installers.add(None)
            else:
                with package.extractfile(installer) as stream:
                    installers.add(stream_sha256(stream))
    if len(installers) != 1 or (not previous_release and installers != {sha256(UNIX_INSTALLER)}):
        raise ValueError("Unix installers do not match across release targets or agree with the release source.")
    with zipfile.ZipFile(bundle / f"zsvirt_{version}_windows_amd64.zip") as package:
        if notes_digest is not None:
            with package.open(zip_member(package, RELEASE_NOTES)) as notes:
                if stream_sha256(notes) != notes_digest:
                    raise ValueError("The Windows/amd64 release notes differ from the release source.")
        member = zip_member(package, "zsvirt.exe")
        with package.open(member) as binary:
            require_platform(binary, member.file_size, "windows", "amd64")
            binary.seek(0)
            windows_digest = stream_sha256(binary)
    layouts = {f"zsvirt-powershell_{version}_windows_amd64.zip": "module/"}
    if "-" not in version:
        layouts[f"ZSVirt.PowerCLI.{version}.nupkg"] = ""
    for archive, prefix in layouts.items():
        with zipfile.ZipFile(bundle / archive) as package:
            build = json.loads(package.read(zip_member(package, prefix + "cli-build.json")))
            with package.open(zip_member(package, prefix + "bin/zsvirt.exe")) as binary:
                digest = stream_sha256(binary)
        if not isinstance(build, dict) or build.get("version") != version or build.get("commit") != commit:
            raise ValueError("The packaged CLI identity does not match the tag and commit.")
        if build.get("sha256") != digest or digest != windows_digest:
            raise ValueError("The bundled PowerShell CLI does not match its build metadata and the Windows CLI archive.")
    payload = powershell_payload(bundle / f"zsvirt-powershell_{version}_windows_amd64.zip",
                                 allow_previous_installer=previous_release)
    if "-" not in version:
        repository = powershell_payload(bundle / f"ZSVirt.PowerCLI.{version}.nupkg", repository=True)
        for name, digest in payload.items():
            if repository[name] != digest:
                raise ValueError(f"PowerShell payload differs between the ZIP and repository package: {name}.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bundle", required=True, type=Path)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--fingerprint", required=True)
    parser.add_argument("--previous-release", "--allow-previous-installer", action="store_true",
                        help="Use a signed previous release with its original installers and release notes")
    parser.add_argument("--published-notes", type=Path, help="GitHub release body downloaded after publication")
    args = parser.parse_args()
    if not re.fullmatch(r"[a-f0-9]{40}", args.commit):
        parser.error("Expected a full Git commit.")
    try:
        verify_bundle(args.bundle.resolve(), args.tag, args.commit, args.fingerprint, args.previous_release)
        if args.published_notes is not None:
            verify_published_notes(args.published_notes)
    except (ValueError, OSError, EOFError, KeyError, tarfile.TarError, zipfile.BadZipFile) as error:
        parser.exit(1, f"{error}\n")
    except subprocess.CalledProcessError:
        parser.exit(1, "GPG could not verify the signed release bundle.\n")
    print("Release assets, signature and packaged CLI identity verified.")
    if args.published_notes is not None:
        print("The bilingual release notes match the GitHub release body.")


if __name__ == "__main__":
    main()
