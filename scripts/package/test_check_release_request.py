import os
from pathlib import Path
import subprocess
import sys
import unittest

from check_release_request import check_request, check_signing_key


TRUSTED = "ab" * 20


class ReleaseRequestTests(unittest.TestCase):
    def test_branch_candidate_does_not_need_signing_configuration(self):
        check_request("candidate", "branch", "candidate-test", "", False, "")

    def test_tagged_candidate_requires_a_signer_but_pin_is_optional(self):
        check_request("candidate", "tag", "v1.2.3", "", True, "")
        with self.assertRaisesRegex(ValueError, "GPG_PRIVATE_KEY"):
            check_request("candidate", "tag", "v1.2.3", "", False, "")

    def test_github_publication_requires_tag_signing_key_and_valid_pin(self):
        check_request("github", "tag", "v1.2.3-rc.1", "v1.2.2", True, TRUSTED)
        with self.assertRaisesRegex(ValueError, "existing release tag"):
            check_request("github", "branch", "main", "", True, TRUSTED)
        with self.assertRaisesRegex(ValueError, "RELEASE_GPG_FINGERPRINT"):
            check_request("github", "tag", "v1.2.3", "", True, TRUSTED[:8])
        with self.assertRaisesRegex(ValueError, "GPG_PRIVATE_KEY"):
            check_request("github", "tag", "v1.2.3", "", False, TRUSTED)

    def test_gallery_consumes_the_existing_signed_stable_package(self):
        check_request("gallery", "tag", "v1.2.3", "", False, TRUSTED)
        with self.assertRaisesRegex(ValueError, "stable version"):
            check_request("gallery", "tag", "v1.2.3-rc.1", "", False, TRUSTED)
        with self.assertRaisesRegex(ValueError, "trusted release key"):
            check_request("gallery", "tag", "v1.2.3", "", False, "")

    def test_gallery_can_retry_an_existing_release_from_the_default_branch(self):
        check_request("gallery", "branch", "trunk", "", False, TRUSTED,
                      gallery_tag="v1.2.3", default_branch="trunk")
        with self.assertRaisesRegex(ValueError, "stable version"):
            check_request("gallery", "branch", "trunk", "", False, TRUSTED,
                          gallery_tag="v1.2.3-rc.1", default_branch="trunk")
        for destination, ref_type, ref_name in (("gallery", "branch", "review"), ("gallery", "tag", "v1.2.4"),
                                                ("github", "branch", "trunk"), ("candidate", "branch", "trunk")):
            with self.subTest(destination=destination, ref_type=ref_type, ref_name=ref_name):
                with self.assertRaisesRegex(ValueError, "default branch with the Gallery destination"):
                    check_request(destination, ref_type, ref_name, "", True, TRUSTED,
                                  gallery_tag="v1.2.3", default_branch="trunk")

    def test_invalid_tag_and_invalid_upgrade_stop_the_request(self):
        with self.assertRaisesRegex(ValueError, "version tag"):
            check_request("candidate", "tag", "v01.2.3", "", True, TRUSTED)
        with self.assertRaisesRegex(ValueError, "different version tag"):
            check_request("github", "tag", "v1.2.3", "v1.2.3", True, TRUSTED)

    def test_upgrade_requires_an_older_version_including_prereleases(self):
        check_request("github", "tag", "v1.2.10", "v1.2.9", True, TRUSTED)
        check_request("github", "tag", "v1.2.3", "v1.2.3-rc.1", True, TRUSTED)
        check_request("github", "tag", "v1.2.3-rc.10", "v1.2.3-rc.9", True, TRUSTED)
        for target, baseline in (("v1.2.9", "v1.2.10"), ("v1.2.3-rc.1", "v1.2.3"),
                                 ("v1.2.3-rc.9", "v1.2.3-rc.10")):
            with self.subTest(target=target, baseline=baseline):
                with self.assertRaisesRegex(ValueError, "an older published version"):
                    check_request("github", "tag", target, baseline, True, TRUSTED)

    def test_imported_key_matches_full_fingerprint(self):
        check_signing_key(TRUSTED.upper(), TRUSTED)
        check_signing_key("cd" * 32, "")
        with self.assertRaisesRegex(ValueError, "does not match"):
            check_signing_key("cd" * 20, TRUSTED)
        with self.assertRaisesRegex(ValueError, "did not report"):
            check_signing_key("", TRUSTED)

    def test_workflow_invocation_reports_missing_fingerprint_without_echoing_inputs(self):
        script = Path(__file__).with_name("check_release_request.py")
        value = "INVALID_FINGERPRINT_VALUE"
        result = subprocess.run(
            [sys.executable, "-B", str(script), "request"],
            env={**os.environ, "DESTINATION": "github", "GITHUB_REF_TYPE": "tag",
                 "GITHUB_REF_NAME": "v1.2.3", "PREVIOUS_TAG": "",
                 "SIGNING_KEY_AVAILABLE": "true", "RELEASE_GPG_FINGERPRINT": value},
            capture_output=True, text=True, check=False,
        )
        self.assertEqual(result.returncode, 1)
        self.assertIn("RELEASE_GPG_FINGERPRINT", result.stderr)
        self.assertNotIn(value, result.stderr + result.stdout)


if __name__ == "__main__":
    unittest.main()
