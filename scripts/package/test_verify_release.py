"""Exercise release bundle checks with synthetic archives."""
import hashlib
from io import BytesIO
import json
from pathlib import Path
import struct
import tarfile
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch
import zipfile

from build_candidates import MODULE_FILES, POWERSHELL_INSTALLER, RELEASE_NOTES, ROOT, UNIX_INSTALLER
import verify_release as release


def cli_fixture(system, architecture, payload=b"synthetic CLI"):
    header = bytearray(64)
    if system == "linux":
        header[:7] = b"\x7fELF\x02\x01\x01"
        struct.pack_into("<HH", header, 16, 2, {"amd64": 62, "arm64": 183}[architecture])
    elif system == "darwin":
        header[:4] = b"\xcf\xfa\xed\xfe"
        struct.pack_into("<III", header, 4, {"amd64": 0x01000007, "arm64": 0x0100000C}[architecture], 0, 2)
    else:
        header[:2] = b"MZ"
        struct.pack_into("<I", header, 60, len(header))
        pe = bytearray(26)
        pe[:4] = b"PE\0\0"
        struct.pack_into("<H", pe, 4, 0x8664)
        struct.pack_into("<HH", pe, 22, 2, 0x20B)
        header.extend(pe)
    return bytes(header) + payload


class VerifyReleaseTests(unittest.TestCase):
    commit = "1" * 40
    expected_cli = cli_fixture("windows", "amd64")
    different_cli = cli_fixture("windows", "amd64", b"another synthetic CLI")
    release_notes = (ROOT / RELEASE_NOTES).read_bytes()

    def setUp(self):
        temporary = TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.root = Path(temporary.name)
        signature = patch.object(release, "verify_signature")
        signature.start()
        self.addCleanup(signature.stop)

    def create_bundle(self, tag="v1.2.3", installer=UNIX_INSTALLER.read_bytes()):
        folder = self.root / tag
        folder.mkdir()
        version = tag[1:]
        for name in release.archives_for(tag):
            path = folder / name
            if name.startswith("zsvirt-powershell_"):
                self.write_module(path, "module/", version, self.expected_cli)
            elif name.endswith(".nupkg"):
                self.write_module(path, "", version, self.expected_cli)
            elif name.endswith(".zip"):
                self.write_windows_cli(path, self.expected_cli)
            else:
                system, architecture = name.removesuffix(".tar.gz").split("_")[-2:]
                self.write_tar(path, cli_fixture(system, architecture), installer=installer)
        for name in (release.PUBLIC_KEY, release.SIGNATURE):
            (folder / name).write_bytes(b"synthetic signature fixture")
        return folder

    def write_tar(self, path, payload, mode=0o755, installer=UNIX_INSTALLER.read_bytes(), notes=release_notes):
        with tarfile.open(path, "w:gz") as package:
            binary = tarfile.TarInfo("zsvirt")
            binary.size, binary.mode = len(payload), mode
            package.addfile(binary, BytesIO(payload))
            if installer is not None:
                script = tarfile.TarInfo(UNIX_INSTALLER.name)
                script.size, script.mode = len(installer), 0o755
                package.addfile(script, BytesIO(installer))
            if notes is not None:
                member = tarfile.TarInfo(RELEASE_NOTES)
                member.size = len(notes)
                package.addfile(member, BytesIO(notes))

    def write_windows_cli(self, path, payload, notes=release_notes):
        with zipfile.ZipFile(path, "w") as package:
            package.writestr("zsvirt.exe", payload)
            if notes is not None:
                package.writestr(RELEASE_NOTES, notes)

    def write_module(self, path, prefix, version, payload, digest=None, changes=None):
        build = {"version": version, "commit": self.commit,
                 "sha256": digest if digest is not None else hashlib.sha256(payload).hexdigest()}
        scripts_and_docs = (*MODULE_FILES, "LICENSE", "README.md", "README.zh-CN.md")
        files = {name: f"synthetic fixture for {name}\n".encode() for name in scripts_and_docs}
        if prefix:
            files[POWERSHELL_INSTALLER.name] = POWERSHELL_INSTALLER.read_bytes()
        files.update(changes or {})
        with zipfile.ZipFile(path, "w") as package:
            package.writestr(prefix + "cli-build.json", json.dumps(build))
            package.writestr(prefix + "bin/zsvirt.exe", payload)
            for name, body in files.items():
                if body is not None:
                    target = name if prefix else name.removeprefix("module/")
                    package.writestr(target, body)
            if not prefix:
                package.writestr("ZSVirt.PowerCLI.nuspec", b"synthetic repository metadata")

    def verify(self, folder, allow_previous_installer=False):
        checksums = "".join(f"{release.sha256(folder / name)}  {name}\n"
                            for name in sorted(release.archives_for(folder.name)))
        (folder / release.CHECKSUMS).write_text(checksums, encoding="ascii")
        release.verify_bundle(folder, folder.name, self.commit, "2" * 40, allow_previous_installer)

    def test_matches_stable_and_prerelease(self):
        for tag in ("v1.2.3", "v1.2.3-rc.1"):
            with self.subTest(tag=tag):
                self.verify(self.create_bundle(tag))

    def test_rejects_changed_embedded_windows_cli(self):
        folder = self.create_bundle()
        module = folder / "zsvirt-powershell_1.2.3_windows_amd64.zip"
        expected_digest = hashlib.sha256(self.expected_cli).hexdigest()
        self.write_module(module, "module/", "1.2.3", self.different_cli, digest=expected_digest)
        with self.assertRaisesRegex(ValueError, "does not match its build metadata"):
            self.verify(folder)

    def test_rejects_different_cli_with_consistent_module_metadata(self):
        folder = self.create_bundle()
        self.write_module(folder / "ZSVirt.PowerCLI.1.2.3.nupkg", "", "1.2.3", self.different_cli)
        with self.assertRaisesRegex(ValueError, "does not match its build metadata"):
            self.verify(folder)

    def test_rejects_changed_standalone_zip(self):
        folder = self.create_bundle()
        self.write_windows_cli(folder / "zsvirt_1.2.3_windows_amd64.zip", self.different_cli)
        with self.assertRaisesRegex(ValueError, "does not match its build metadata"):
            self.verify(folder)

    def test_rejects_duplicate_cli_metadata(self):
        folder = self.create_bundle()
        with zipfile.ZipFile(folder / "ZSVirt.PowerCLI.1.2.3.nupkg", "a") as package:
            metadata = package.read("cli-build.json")
            with self.assertWarns(UserWarning):
                package.writestr("cli-build.json", metadata)
        with self.assertRaisesRegex(ValueError, "exactly one file named cli-build.json"):
            self.verify(folder)

    def test_rejects_mismatched_powershell_payload_with_matching_cli(self):
        folder = self.create_bundle()
        package = folder / "ZSVirt.PowerCLI.1.2.3.nupkg"
        for member in ("module/private/Lifecycle.ps1", "compatibility/ZSVirt.PowerCLI.Compatibility.psm1", "README.zh-CN.md"):
            with self.subTest(member=member):
                self.write_module(package, "", "1.2.3", self.expected_cli, changes={member: b"divergent content"})
                with self.assertRaisesRegex(ValueError, "PowerShell payload differs"):
                    self.verify(folder)

    def test_rejects_missing_or_unexpected_module_file(self):
        folder = self.create_bundle()
        module = folder / "zsvirt-powershell_1.2.3_windows_amd64.zip"
        self.write_module(module, "module/", "1.2.3", self.expected_cli, changes={"module/ZSVirt.PowerCLI.psd1": None})
        with self.assertRaisesRegex(ValueError, "exactly one file named module/ZSVirt.PowerCLI.psd1"):
            self.verify(folder)
        self.write_module(module, "module/", "1.2.3", self.expected_cli, changes={"module/private/Extra.ps1": b"unexpected"})
        with self.assertRaisesRegex(ValueError, "Unexpected PowerShell package file"):
            self.verify(folder)

    def test_rejects_wrong_platform_even_with_matching_release_checksums(self):
        folder = self.create_bundle()
        original = folder / "zsvirt_1.2.3_linux_amd64.tar.gz"
        for system, architecture in (("linux", "arm64"), ("darwin", "amd64")):
            with self.subTest(system=system, architecture=architecture):
                self.write_tar(original, cli_fixture(system, architecture))
                with self.assertRaisesRegex(ValueError, "does not match the target platform"):
                    self.verify(folder)

    def test_rejects_non_executable_tar_member(self):
        folder = self.create_bundle()
        self.write_tar(folder / "zsvirt_1.2.3_darwin_amd64.tar.gz", cli_fixture("darwin", "amd64"), mode=0o644)
        with self.assertRaisesRegex(ValueError, "exactly one executable named zsvirt"):
            self.verify(folder)

    def test_compares_current_installers_with_source(self):
        folder = self.create_bundle(installer=b"#!/bin/sh\nexit 1\n")
        with self.assertRaisesRegex(ValueError, "Unix installers do not match"):
            self.verify(folder)
        self.verify(folder, allow_previous_installer=True)

    def test_older_bundle_can_predate_installer(self):
        folder = self.create_bundle(installer=None)
        with self.assertRaisesRegex(ValueError, "exactly one executable named install.sh"):
            self.verify(folder)
        self.verify(folder, allow_previous_installer=True)
        self.write_tar(folder / "zsvirt_1.2.3_linux_amd64.tar.gz", cli_fixture("linux", "amd64"))
        with self.assertRaisesRegex(ValueError, "Unix installers do not match"):
            self.verify(folder, allow_previous_installer=True)

    def test_compares_offline_installer_with_release_source(self):
        folder = self.create_bundle()
        package = folder / "zsvirt-powershell_1.2.3_windows_amd64.zip"
        for contents, diagnostic in ((None, "exactly one file named Install-Offline.ps1"),
                                     (b"unexpected installer", "offline installer differs")):
            with self.subTest(contents=contents):
                self.write_module(package, "module/", "1.2.3", self.expected_cli,
                                  changes={POWERSHELL_INSTALLER.name: contents})
                with self.assertRaisesRegex(ValueError, diagnostic):
                    self.verify(folder)
                self.verify(folder, allow_previous_installer=True)

    def test_offline_installer_is_unique_and_zip_only(self):
        folder = self.create_bundle()
        package = folder / "ZSVirt.PowerCLI.1.2.3.nupkg"
        self.write_module(package, "", "1.2.3", self.expected_cli,
                          changes={POWERSHELL_INSTALLER.name: POWERSHELL_INSTALLER.read_bytes()})
        with self.assertRaisesRegex(ValueError, "Unexpected PowerShell package file"):
            self.verify(folder)
        self.write_module(package, "", "1.2.3", self.expected_cli)
        with zipfile.ZipFile(folder / "zsvirt-powershell_1.2.3_windows_amd64.zip", "a") as archive:
            with self.assertWarns(UserWarning):
                archive.writestr(POWERSHELL_INSTALLER.name, POWERSHELL_INSTALLER.read_bytes())
        for previous in (False, True):
            with self.assertRaisesRegex(ValueError, "exactly one file named Install-Offline.ps1"):
                self.verify(folder, allow_previous_installer=previous)

    def test_rejects_wrong_windows_platform_in_all_three_archives(self):
        folder = self.create_bundle()
        wrong = cli_fixture("linux", "amd64")
        self.write_windows_cli(folder / "zsvirt_1.2.3_windows_amd64.zip", wrong)
        self.write_module(folder / "zsvirt-powershell_1.2.3_windows_amd64.zip", "module/", "1.2.3", wrong)
        self.write_module(folder / "ZSVirt.PowerCLI.1.2.3.nupkg", "", "1.2.3", wrong)
        with self.assertRaisesRegex(ValueError, "does not match the target platform"):
            self.verify(folder)

    def test_rejects_missing_or_changed_unix_release_notes(self):
        folder = self.create_bundle()
        package = folder / "zsvirt_1.2.3_darwin_arm64.tar.gz"
        for contents, reason in ((None, "exactly one file named docs/release-notes.md"),
                                 (b"synthetic old notes", "darwin/arm64 release notes differ")):
            with self.subTest(contents=contents):
                self.write_tar(package, cli_fixture("darwin", "arm64"), notes=contents)
                with self.assertRaisesRegex(ValueError, reason):
                    self.verify(folder)
                self.verify(folder, allow_previous_installer=True)

    def test_rejects_missing_or_changed_windows_release_notes(self):
        folder = self.create_bundle()
        package = folder / "zsvirt_1.2.3_windows_amd64.zip"
        for contents, reason in ((None, "exactly one file named docs/release-notes.md"),
                                 (b"synthetic old notes", "Windows/amd64 release notes differ")):
            with self.subTest(contents=contents):
                self.write_windows_cli(package, self.expected_cli, notes=contents)
                with self.assertRaisesRegex(ValueError, reason):
                    self.verify(folder)
                self.verify(folder, allow_previous_installer=True)

    def test_published_notes_preserve_bilingual_prefix(self):
        published = self.root / "published.md"
        notes = self.release_notes.rstrip(b"\n")
        for content in (notes, notes + b"\n\n## Generated changes\n"):
            published.write_bytes(content)
            release.verify_published_notes(published)
        for content in (b"## Generated changes\n", notes.partition(b"\n## English")[0], b"Other version\n" + notes):
            published.write_bytes(content)
            with self.assertRaisesRegex(ValueError, "does not start with the tag's bilingual release notes"):
                release.verify_published_notes(published)


if __name__ == "__main__":
    unittest.main()
