"""Validate publication inputs before building or signing a release."""
import argparse
import os

from verify_release import FINGERPRINT, TAG


def release_order(tag):
    version, _, prerelease = tag[1:].partition("-")
    identifiers = tuple(
        (0, int(part)) if part.isdecimal() else (1, part)
        for part in prerelease.split(".")
    ) if prerelease else ()
    return tuple(map(int, version.split("."))), not prerelease, identifiers


def check_request(destination, ref_type, ref_name, previous_tag, signing_key_available, fingerprint,
                  *, gallery_tag="", default_branch=""):
    if destination not in ("candidate", "github", "gallery"):
        raise ValueError("Choose a supported release destination.")
    if gallery_tag:
        if destination != "gallery" or ref_type != "branch" or ref_name != default_branch:
            raise ValueError("Choose the default branch with the Gallery destination to select a published tag.")
        ref_type, ref_name = "tag", gallery_tag
    tagged = ref_type == "tag"
    if destination != "candidate" and not tagged:
        raise ValueError("Choose an existing release tag for publication.")
    if tagged and not TAG.fullmatch(ref_name):
        raise ValueError("Choose a version tag such as v1.2.3 or v1.2.3-rc.1.")
    if destination == "gallery" and "-" in ref_name:
        raise ValueError("PowerShell Gallery requires a stable version tag.")
    if previous_tag and (destination != "github" or previous_tag == ref_name or not TAG.fullmatch(previous_tag)):
        raise ValueError("Choose a different version tag for a GitHub release upgrade check.")
    if previous_tag and release_order(previous_tag) >= release_order(ref_name):
        raise ValueError("Choose an older published version for a GitHub release upgrade check.")
    if tagged:
        if (destination != "candidate" or fingerprint) and not FINGERPRINT.fullmatch(fingerprint):
            raise ValueError("Set RELEASE_GPG_FINGERPRINT to the full trusted release key fingerprint.")
        if destination != "gallery" and not signing_key_available:
            raise ValueError("Set the GPG_PRIVATE_KEY Actions secret for tag signing.")


def check_signing_key(imported, trusted):
    if not FINGERPRINT.fullmatch(imported):
        raise ValueError("The signing key import did not report a full fingerprint.")
    if trusted and imported.upper() != trusted.upper():
        raise ValueError("The imported signing key does not match RELEASE_GPG_FINGERPRINT.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("check", choices=("request", "signing-key"))
    args = parser.parse_args()
    fingerprint = os.environ.get("RELEASE_GPG_FINGERPRINT", "")
    try:
        if args.check == "signing-key":
            check_signing_key(os.environ.get("GPG_FINGERPRINT", ""), fingerprint)
        else:
            check_request(os.environ.get("DESTINATION", "candidate"),
                          os.environ.get("GITHUB_REF_TYPE", ""), os.environ.get("GITHUB_REF_NAME", ""),
                          os.environ.get("PREVIOUS_TAG", ""), os.environ.get("SIGNING_KEY_AVAILABLE") == "true",
                          fingerprint, gallery_tag=os.environ.get("GALLERY_TAG", ""),
                          default_branch=os.environ.get("DEFAULT_BRANCH", ""))
    except ValueError as error:
        parser.exit(1, f"{error}\n")


if __name__ == "__main__":
    main()
