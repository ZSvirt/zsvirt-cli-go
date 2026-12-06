"""Build allowlisted release-candidate archives from an independent Go module."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tarfile
from tempfile import TemporaryDirectory
import zipfile


ROOT = Path(__file__).resolve().parents[2]
UNIX_INSTALLER = ROOT / "scripts/install.sh"
POWERSHELL_INSTALLER = ROOT / "powershell/packaging/Install-Offline.ps1"
RELEASE_NOTES = "docs/release-notes.md"
TARGETS = (("linux", "amd64"), ("linux", "arm64"), ("darwin", "amd64"), ("darwin", "arm64"), ("windows", "amd64"))
CLI_DOCUMENTS = (
    "README.md", "README.zh-CN.md",
    "docs/README.md", "docs/README.zh-CN.md",
    RELEASE_NOTES,
    "docs/usage-en.md", "docs/usage-zh.md",
    "docs/sandbox-migration.en.md", "docs/sandbox-migration.md",
    "examples/sandbox/input.csv", "examples/sandbox/sum.py",
    "docs/agents.en.md", "docs/agents.md",
    "docs/reference/baseline.md",
    "docs/reference/commands.md", "docs/reference/commands.json",
    "examples/README.en.md", "examples/README.md",
    "powershell/README.md", "powershell/README.zh-CN.md",
)
MODULE_FILES = (
    "module/ZSVirt.PowerCLI.psd1",
    "module/ZSVirt.PowerCLI.psm1",
    "module/private/Connection.ps1",
    "module/private/Inventory.ps1",
    "module/private/Catalog.ps1",
    "module/private/Lifecycle.ps1",
    "module/private/Process.ps1",
    "module/private/Storage.ps1",
    "module/private/Jobs.ps1",
    "compatibility/ZSVirt.PowerCLI.Compatibility.psd1",
    "compatibility/ZSVirt.PowerCLI.Compatibility.psm1",
)


def stream_sha256(stream):
    digest = hashlib.sha256()
    for chunk in iter(lambda: stream.read(1048576), b""):
        digest.update(chunk)
    return digest.hexdigest()


def sha256(path):
    with path.open("rb") as stream:
        return stream_sha256(stream)


def archive(destination, files):
    if destination.suffix == ".zip":
        with zipfile.ZipFile(destination, "w", compression=zipfile.ZIP_DEFLATED) as package:
            for name, source in files.items():
                package.write(source, name)
    else:
        with tarfile.open(destination, "w:gz") as package:
            for name, source in files.items():
                entry = package.gettarinfo(source, arcname=name)
                entry.mode = 0o755 if name in ("zsvirt", UNIX_INSTALLER.name) else 0o644
                with source.open("rb") as stream:
                    package.addfile(entry, stream)


def build(version, commit, operating_system, architecture, binary):
    environment = dict(os.environ, GOWORK="off", CGO_ENABLED="0", GOOS=operating_system, GOARCH=architecture)
    flags = f"-s -w -X main.version={version} -X main.commit={commit}"
    subprocess.run(
        ("go", "build", "-mod=readonly", "-trimpath", "-ldflags", flags, "-o", binary, "./cmd/zsvirt"),
        cwd=ROOT, env=environment, check=True,
    )


def module_archive(destination, build_root, binary, version, commit):
    files = {
        f"module/bin/{binary.name}": binary,
        "LICENSE": ROOT / "LICENSE",
        "README.md": ROOT / "powershell/README.md",
        "README.zh-CN.md": ROOT / "powershell/README.zh-CN.md",
        POWERSHELL_INSTALLER.name: POWERSHELL_INSTALLER,
    }
    for name in MODULE_FILES:
        source = ROOT / "powershell" / name
        if name.endswith(".psd1"):
            packaged = build_root / name
            packaged.parent.mkdir(parents=True, exist_ok=True)
            contents, count = re.subn(
                r"(?m)^(\s*ModuleVersion\s*=\s*)'[^']+'",
                lambda m: f"{m[1]}'{version.partition('-')[0]}'",
                source.read_text(encoding="utf-8"),
            )
            if count != 1:
                raise ValueError(f"Expected one ModuleVersion in {name}")
            packaged.write_text(contents, encoding="utf-8")
            source = packaged
        files[name] = source
    identity = build_root / "cli-build.json"
    identity.write_text(json.dumps({
        "version": version, "commit": commit, "sha256": sha256(binary),
    }, indent=2) + "\n", encoding="utf-8")
    files["module/cli-build.json"] = identity
    archive(destination, files)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", required=True, help="Release tag or semantic version")
    parser.add_argument("--commit", required=True, help="Full Git revision")
    parser.add_argument("--output", required=True, type=Path)
    args = parser.parse_args()
    version = args.version.removeprefix("v")
    component = r"(?:0|[1-9][0-9]*)"
    if not re.fullmatch(rf"{component}\.{component}\.{component}(?:-[A-Za-z0-9]+(?:[.-][A-Za-z0-9]+)*)?", version):
        parser.error("expected a semantic version or v-prefixed tag")
    if not re.fullmatch(r"[a-f0-9]{40}", args.commit):
        parser.error("expected a 40-character Git revision")
    output = args.output.resolve()
    output.mkdir(parents=True, exist_ok=True)
    if any(output.iterdir()):
        parser.error("output directory must be empty")
    published = []
    with TemporaryDirectory(prefix="zsvirt-candidates-") as directory:
        staged = Path(directory)
        for operating_system, architecture in TARGETS:
            name = "zsvirt.exe" if operating_system == "windows" else "zsvirt"
            platform = f"{operating_system}_{architecture}"
            binary = staged / platform / name
            binary.parent.mkdir()
            build(version, args.commit, operating_system, architecture, binary)
            extension = "zip" if operating_system == "windows" else "tar.gz"
            destination = output / f"zsvirt_{version}_{platform}.{extension}"
            files = {path: ROOT / path for path in CLI_DOCUMENTS}
            files.update({name: binary, "LICENSE": ROOT / "LICENSE"})
            if operating_system != "windows":
                files[UNIX_INSTALLER.name] = UNIX_INSTALLER
            archive(destination, files)
            published.append(destination)
            if operating_system == "windows":
                destination = output / f"zsvirt-powershell_{version}_{platform}.zip"
                module_archive(destination, staged, binary, version, args.commit)
                published.append(destination)
    sums = "".join(f"{sha256(path)}  {path.name}\n" for path in sorted(published))
    with (output / "SHA256SUMS").open("w", encoding="ascii", newline="\n") as stream:
        stream.write(sums)


if __name__ == "__main__":
    main()
