"""Exercise installed CLI identity checks for release archives."""
from io import BytesIO
from pathlib import Path
import subprocess
import sys
import tarfile
from tempfile import TemporaryDirectory
import unittest


ROOT = Path(__file__).resolve().parents[2]
INSTALLER = (ROOT / "scripts/install.sh").read_bytes()


class ReleaseInstallTests(unittest.TestCase):
    version = "1.2.3-rc.1"
    commit = "1" * 40

    def write_archive(self, archive, version, commit, mode=0o755, installer=INSTALLER):
        fixture = f"""#!/bin/sh
printf '%s\n' '{{"version":"{version}","commit":"{commit}"}}'
""".encode()
        member = tarfile.TarInfo("zsvirt")
        member.size, member.mode = len(fixture), mode
        with tarfile.open(archive, "w:gz") as package:
            package.addfile(member, BytesIO(fixture))
            if installer is not None:
                script = tarfile.TarInfo("install.sh")
                script.size, script.mode = len(installer), 0o755
                package.addfile(script, BytesIO(installer))

    def run_check(self, expected_version, expected_commit, mode=0o755, previous_commit=None, installer=INSTALLER):
        with TemporaryDirectory() as directory:
            archive = Path(directory) / "release.tar.gz"
            self.write_archive(archive, self.version, self.commit, mode, installer)
            previous_args = ()
            if previous_commit is not None:
                previous_archive = Path(directory) / "previous.tar.gz"
                self.write_archive(previous_archive, "1.2.2", "2" * 40, installer=None)
                previous_args = ("--previous", str(previous_archive), "1.2.2", previous_commit)
            return subprocess.run(
                (sys.executable, "scripts/ci/check_install.py", str(archive),
                 "--version", expected_version, "--commit", expected_commit, *previous_args),
                cwd=ROOT, capture_output=True, text=True,
            )

    def test_installed_identity_matches_release(self):
        result = self.run_check(self.version, self.commit)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Install and uninstall passed", result.stdout)

    def test_rejects_unexpected_version_or_commit(self):
        for version, commit in (("1.2.3", self.commit), (self.version, "2" * 40)):
            with self.subTest(version=version, commit=commit):
                result = self.run_check(version, commit)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("Installed CLI identity does not match", result.stderr)

    def test_rejects_non_executable_archive_member(self):
        result = self.run_check(self.version, self.commit, mode=0o644)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Expected exactly one executable", result.stderr)

    def test_checks_upgrade_and_rollback_with_archive_predating_installer(self):
        result = self.run_check(self.version, self.commit, previous_commit="2" * 40)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Upgrade to the current release and rollback to the previous release passed", result.stdout)

    def test_rejects_previous_archive_with_wrong_identity(self):
        result = self.run_check(self.version, self.commit, previous_commit="3" * 40)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Installed CLI identity does not match", result.stderr)

    def test_executes_bundled_installer(self):
        result = self.run_check(self.version, self.commit, installer=b"#!/bin/sh\nexit 19\n")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("install returned 19", result.stderr)

    def test_rejects_current_archive_without_installer(self):
        result = self.run_check(self.version, self.commit, installer=None)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("Expected exactly one executable named install.sh", result.stderr)
