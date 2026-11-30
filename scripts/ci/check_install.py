"""Smoke-test install and uninstall in isolated product and legacy prefixes."""
import subprocess
import sys
from pathlib import Path
from tempfile import TemporaryDirectory


def run(action, prefix, binary, expected=0):
    result = subprocess.run(
        ("sh", "scripts/install.sh", action, str(prefix), str(binary)),
        stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
    )
    if result.returncode != expected:
        raise RuntimeError(f"{action} returned {result.returncode}: {result.stderr.strip()}")


def main():
    binary = Path(sys.argv[1]).resolve(strict=True)
    with TemporaryDirectory(prefix="zsvirt-install-") as directory:
        work = Path(directory)
        existing = work / "legacy"
        existing.mkdir()
        tool = existing / "zsvirt"
        marker = b"synthetic legacy tool\n"
        tool.write_bytes(marker)
        run("install", existing, binary, expected=1)
        run("uninstall", existing, binary, expected=1)
        if tool.read_bytes() != marker:
            raise RuntimeError("Existing tool changed")
        product = work / "product"
        run("install", product, binary)
        installed = product / "zsvirt"
        subprocess.run((installed, "version", "-o", "json"), check=True, stdout=subprocess.DEVNULL)
        run("install", product, binary)
        run("uninstall", product, binary)
        if list(product.iterdir()):
            raise RuntimeError("Product files remain after uninstall")
    print("Install and uninstall passed in isolated prefixes.")


if __name__ == "__main__":
    main()
