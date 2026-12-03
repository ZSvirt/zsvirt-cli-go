from contextlib import ExitStack
import json
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

import publish_github
from verify_release import RELEASE_NOTES, ROOT


class GitHubDraftTests(unittest.TestCase):
    def setUp(self):
        temporary = TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.bundle = Path(temporary.name)
        (self.bundle / "SHA256SUMS").write_bytes(b"synthetic checksums\n")
        (self.bundle / "archive.zip").write_bytes(b"synthetic archive")
        self.repo = "example/zsvirt"
        self.tag = "v1.2.3-rc.1"
        self.commit = "ac" * 20
        self.fingerprint = "ab" * 20
        self.notes = (ROOT / RELEASE_NOTES).read_text(encoding="utf-8") + "\n## Generated notes\n"
        self.draft = None
        self.assets = {}
        self.events = []
        self.fail_upload = False
        self.move_tag = False
        self.fail_verification = False
        mocks = ExitStack()
        self.addCleanup(mocks.close)
        mocks.enter_context(patch.object(publish_github, "gh_output", side_effect=self.gh))
        mocks.enter_context(patch.object(publish_github.subprocess, "run", side_effect=self.download))
        mocks.enter_context(patch.object(publish_github, "verify_bundle", side_effect=self.verify))

    def release(self):
        return {
            **self.draft,
            "assets": [{"id": asset_id, "name": name, "state": "uploaded"} for asset_id, (name, _) in self.assets.items()],
        }

    def start_draft(self):
        self.draft = {"id": 123, "tag_name": self.tag, "body": self.notes, "draft": True,
                      "prerelease": "-" in self.tag, "target_commitish": "main"}

    def gh(self, *args):
        if args[:2] == ("api", f"repos/{self.repo}/commits/{self.tag}"):
            if self.move_tag and "tag" in self.events:
                return ("ff" * 20) + "\n"
            self.events.append("tag")
            return self.commit + "\n"
        if args[:3] == ("api", "--paginate", f"repos/{self.repo}/releases?per_page=100"):
            self.assertEqual(args[3:], ("--jq", f'.[] | select(.tag_name == "{self.tag}")'))
            return json.dumps(self.release()) + "\n" if self.draft else ""
        if args[:3] == ("release", "create", self.tag):
            self.assertIsNone(self.draft)
            self.assertIn("--draft", args)
            self.assertIn("--verify-tag", args)
            self.assertIn("--prerelease", args)
            self.events.append("create")
            self.start_draft()
            return ""
        if args[:5] == ("release", "upload", self.tag, "--repo", self.repo):
            names = tuple(Path(path).name for path in args[5:])
            self.events.append(("upload", names))
            self.assertTrue(self.draft["draft"])
            existing = {name for name, _ in self.assets.values()}
            for path in map(Path, args[5:]):
                self.assertNotIn(path.name, existing)
                self.assets[len(self.assets) + 1] = (path.name, path.read_bytes())
                if self.fail_upload:
                    raise subprocess.CalledProcessError(1, ("gh", *args))
            return ""
        if args == ("api", f"repos/{self.repo}/releases/123"):
            return json.dumps(self.release())
        if args == ("api", "--method", "PATCH", f"repos/{self.repo}/releases/123", "--field", "draft=false"):
            self.assertEqual(self.events[-2:], ["verify-draft", "tag"])
            self.events.append("publish")
            self.draft["draft"] = False
            return json.dumps(self.release())
        self.fail(f"Unexpected GitHub request: {args}")

    def download(self, args, *, check, stdout):
        self.assertEqual(args[:4], ("gh", "api", "-H", "Accept: application/octet-stream"))
        path = f"repos/{self.repo}/releases/assets/"
        self.assertTrue(args[4].startswith(path))
        name, content = self.assets[int(args[4].removeprefix(path))]
        self.events.append(("download", name))
        stdout.write(content)

    def verify(self, bundle, tag, commit, fingerprint):
        self.assertEqual((tag, commit, fingerprint), (self.tag, self.commit, self.fingerprint))
        if bundle == self.bundle.resolve():
            self.events.append("verify-local")
            return
        self.assertEqual({p.name: p.read_bytes() for p in bundle.iterdir()},
                         {p.name: p.read_bytes() for p in self.bundle.iterdir()})
        self.events.append("verify-draft")
        if self.fail_verification:
            raise ValueError("Synthetic draft signature failure.")

    def run_publish(self):
        publish_github.publish(self.repo, self.tag, self.commit, self.fingerprint, self.bundle)

    def test_creates_draft_and_downloads_every_asset_before_publication(self):
        self.run_publish()
        self.assertFalse(self.draft["draft"])
        self.assertEqual(self.events, [
            "verify-local", "tag", "create", ("upload", ("SHA256SUMS", "archive.zip")),
            ("download", "SHA256SUMS"), ("download", "archive.zip"), "verify-draft", "tag", "publish",
        ])

    def test_resumes_exact_partial_upload_without_overwriting(self):
        self.fail_upload = True
        with self.assertRaises(subprocess.CalledProcessError):
            self.run_publish()
        self.assertTrue(self.draft["draft"])
        self.assertEqual({name for name, _ in self.assets.values()}, {"SHA256SUMS"})
        self.fail_upload = False
        self.events.clear()
        self.run_publish()
        self.assertEqual(self.events[2:4], [("download", "SHA256SUMS"), ("upload", ("archive.zip",))])
        self.assertEqual(self.events[-1], "publish")

    def test_conflicting_asset_blocks_upload_and_publication(self):
        self.start_draft()
        self.assets[1] = ("SHA256SUMS", b"other candidate")
        with self.assertRaisesRegex(ValueError, "differs from the signed candidate"):
            self.run_publish()
        self.assertTrue(self.draft["draft"])
        self.assertEqual(self.events, ["verify-local", "tag", ("download", "SHA256SUMS")])

    def test_wrong_release_notes_fail_before_upload(self):
        self.start_draft()
        self.draft["body"] = "Unrelated draft"
        with self.assertRaisesRegex(ValueError, "bilingual release notes"):
            self.run_publish()
        self.assertEqual(self.events, ["verify-local", "tag"])

    def test_tag_move_between_verification_and_publication_blocks_release(self):
        self.move_tag = True
        with self.assertRaisesRegex(ValueError, "different commit"):
            self.run_publish()
        self.assertTrue(self.draft["draft"])
        self.assertEqual(self.events[-1], "verify-draft")

    def test_failed_signature_verification_leaves_draft(self):
        self.fail_verification = True
        with self.assertRaisesRegex(ValueError, "signature failure"):
            self.run_publish()
        self.assertTrue(self.draft["draft"])
        self.assertNotIn("publish", self.events)

    def test_refuses_to_modify_a_published_release(self):
        self.start_draft()
        self.draft["draft"] = False
        with self.assertRaisesRegex(ValueError, "published release already exists"):
            self.run_publish()
        self.assertEqual(self.events, ["verify-local", "tag"])


if __name__ == "__main__":
    unittest.main()
