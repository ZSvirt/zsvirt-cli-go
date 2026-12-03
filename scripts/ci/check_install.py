"""Test isolated CLI installation and optionally switch between two release builds."""
import argparse
import json
import shutil
import subprocess
import tarfile
from pathlib import Path
from tempfile import TemporaryDirectory


SOURCE_INSTALLER = Path(__file__).resolve().parents[1] / "install.sh"


def run(installer, action, prefix, binary=None, expected=0):
    arguments = ("sh", str(installer), action, str(prefix))
    if binary is not None:
        arguments += (str(binary),)
    result = subprocess.run(
        arguments, cwd=installer.parent, capture_output=True, text=True,
    )
    if result.returncode != expected:
        raise RuntimeError(f"{action} returned {result.returncode}: {result.stderr.strip()}")


def extract_executable(package, destination, required=True):
    entries = [member for member in package.getmembers() if member.name == destination.name]
    if not entries and not required:
        return None
    if len(entries) != 1 or not entries[0].isfile() or not entries[0].mode & 0o111:
        raise ValueError(f"Expected exactly one executable named {destination.name} in the install archive.")
    with package.extractfile(entries[0]) as source, destination.open("xb") as file:
        shutil.copyfileobj(source, file)
    destination.chmod(0o755)
    return destination


def extract_release(archive, directory, require_installer=True):
    directory.mkdir()
    with tarfile.open(archive, "r:gz") as package:
        binary = extract_executable(package, directory / "zsvirt")
        installer = extract_executable(package, directory / SOURCE_INSTALLER.name, required=require_installer)
    return binary, installer


def verify_identity(installed, version, commit):
    reported = subprocess.run((installed, "version", "-o", "json"), check=True, capture_output=True)
    identity = json.loads(reported.stdout)
    if version and (identity.get("version") != version or identity.get("commit") != commit):
        raise RuntimeError("Installed CLI identity does not match the expected release.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("source", type=Path, help="Built CLI or verified .tar.gz release archive")
    parser.add_argument("--version", help="Expected version reported after installation")
    parser.add_argument("--commit", help="Expected commit reported after installation")
    parser.add_argument("--previous", nargs=3, metavar=("ARCHIVE", "VERSION", "COMMIT"),
                        help="Verified previous archive and its expected identity for upgrade and rollback")
    args = parser.parse_args()
    archive = args.source.name.endswith(".tar.gz")
    if bool(args.version) != bool(args.commit) or archive and not args.version:
        parser.error("Supply both --version and --commit when checking release identity.")
    if args.previous and (not archive or not all(args.previous) or args.previous[1] == args.version):
        parser.error("Upgrade checks require two archives with distinct release versions.")
    source = args.source.resolve(strict=True)
    with TemporaryDirectory(prefix="zsvirt-install-") as directory:
        work = Path(directory)
        binary, installer = extract_release(source, work / "current") if archive else (source, SOURCE_INSTALLER)
        existing = work / "legacy"
        existing.mkdir()
        tool = existing / "zsvirt"
        marker = b"synthetic legacy tool\n"
        tool.write_bytes(marker)
        run(installer, "install", existing, binary, expected=1)
        run(installer, "uninstall", existing, expected=1)
        if tool.read_bytes() != marker:
            raise RuntimeError("Existing tool changed")
        product = work / "product"
        product.mkdir()
        neighbor = product / "local-tool"
        neighbor.write_bytes(marker)
        installed = product / "zsvirt"
        if args.previous:
            previous_archive, previous_version, previous_commit = args.previous
            previous, previous_installer = extract_release(Path(previous_archive).resolve(strict=True),
                                                           work / "previous", require_installer=False)
            run(previous_installer or installer, "install", product, previous)
            verify_identity(installed, previous_version, previous_commit)
            run(installer, "install", product, binary, expected=1)
            verify_identity(installed, previous_version, previous_commit)
            run(installer, "uninstall", product)
        run(installer, "install", product, binary)
        verify_identity(installed, args.version, args.commit)
        run(installer, "install", product, binary)
        run(installer, "uninstall", product)
        if args.previous:
            run(installer, "install", product, previous)
            verify_identity(installed, previous_version, previous_commit)
            run(installer, "uninstall", product)
        if set(product.iterdir()) != {neighbor} or neighbor.read_bytes() != marker:
            raise RuntimeError("Uninstall left product files or changed a neighboring tool.")
    print("Install and uninstall passed in isolated prefixes.")
    if args.previous:
        print("Upgrade to the current release and rollback to the previous release passed.")


if __name__ == "__main__":
    main()
