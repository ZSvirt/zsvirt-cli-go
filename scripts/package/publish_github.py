"""Publish a verified GitHub release through a fully validated draft."""
import argparse
import filecmp
import json
from pathlib import Path
import re
import subprocess
import tarfile
from tempfile import TemporaryDirectory
import zipfile

from verify_release import RELEASE_NOTES, ROOT, TAG, verify_bundle, verify_published_notes


def gh_output(*args):
    return subprocess.run(("gh", *args), check=True, capture_output=True, text=True).stdout


def find_release(repo, tag):
    rows = gh_output("api", "--paginate", f"repos/{repo}/releases?per_page=100",
                     "--jq", f'.[] | select(.tag_name == "{tag}")')
    found = [json.loads(line) for line in rows.splitlines() if line.strip()]
    if len(found) > 1:
        raise ValueError("Multiple GitHub releases match the selected tag.")
    return found[0] if found else None


def require_tag(repo, tag, commit):
    if gh_output("api", f"repos/{repo}/commits/{tag}", "--jq", ".sha").strip() != commit:
        raise ValueError("The remote release tag points to a different commit.")


def check_release(release, tag, notes, *, draft):
    if not isinstance(release, dict) or type(release.get("id")) is not int or release["id"] <= 0:
        raise ValueError("GitHub did not return an exact release ID.")
    if release.get("tag_name") != tag:
        raise ValueError("The GitHub release does not match the selected tag.")
    if release.get("draft") is not draft or release.get("prerelease") is not ("-" in tag):
        raise ValueError("The GitHub release state differs from the expected state.")
    body = release.get("body")
    if not isinstance(body, str):
        raise ValueError("The GitHub release body is missing.")
    notes.write_text(body, encoding="utf-8")
    verify_published_notes(notes)


def download_assets(repo, release, bundle, destination):
    assets = release.get("assets")
    if not isinstance(assets, list):
        raise ValueError("GitHub did not return a list of draft assets.")
    expected = {path.name for path in bundle.iterdir()}
    names = set()
    for asset in assets:
        if not isinstance(asset, dict):
            raise ValueError("GitHub returned an invalid draft asset.")
        name = asset.get("name")
        if (not isinstance(name, str) or name not in expected or name in names or asset.get("state") != "uploaded"
                or type(asset.get("id")) is not int or asset["id"] <= 0):
            raise ValueError("The draft has an unexpected, duplicate or incomplete asset.")
        names.add(name)
    destination.mkdir()
    for asset in assets:
        path = destination / asset["name"]
        with path.open("wb") as stream:
            subprocess.run(("gh", "api", "-H", "Accept: application/octet-stream",
                            f"repos/{repo}/releases/assets/{asset['id']}"), check=True, stdout=stream)
        if not filecmp.cmp(path, bundle / path.name, shallow=False):
            raise ValueError(f"The draft asset differs from the signed candidate: {path.name}.")
    return sorted(expected - names)


def publish(repo, tag, commit, fingerprint, bundle):
    if not re.fullmatch(r"[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+", repo):
        raise ValueError("Expected a GitHub owner and repository.")
    if not TAG.fullmatch(tag) or not re.fullmatch(r"[a-f0-9]{40}", commit):
        raise ValueError("Expected a version tag and full Git commit.")
    bundle = bundle.resolve()
    verify_bundle(bundle, tag, commit, fingerprint)
    require_tag(repo, tag, commit)
    release = find_release(repo, tag)
    if release is None:
        args = ("release", "create", tag, "--repo", repo, "--draft", "--verify-tag", "--target", commit,
                "--generate-notes", "--notes-file", str(ROOT / RELEASE_NOTES))
        gh_output(*args, *(("--prerelease",) if "-" in tag else ()))
        release = find_release(repo, tag)
    elif isinstance(release, dict) and release.get("draft") is False:
        raise ValueError("A published release already exists for this tag.")

    with TemporaryDirectory(prefix="zsvirt-github-release-") as workspace:
        workspace = Path(workspace)
        notes = workspace / "notes.md"
        check_release(release, tag, notes, draft=True)
        release_id = release["id"]
        remote = workspace / "initial"
        missing = download_assets(repo, release, bundle, remote)
        if missing:
            gh_output("release", "upload", tag, "--repo", repo, *(str(bundle / name) for name in missing))
            release = json.loads(gh_output("api", f"repos/{repo}/releases/{release_id}"))
            check_release(release, tag, notes, draft=True)
            if release["id"] != release_id:
                raise ValueError("GitHub returned a different release after uploading the assets.")
            remote = workspace / "uploaded"
            if download_assets(repo, release, bundle, remote):
                raise ValueError("The draft is missing signed assets after upload.")
        verify_bundle(remote, tag, commit, fingerprint)
        require_tag(repo, tag, commit)
        published = json.loads(gh_output("api", "--method", "PATCH",
                                         f"repos/{repo}/releases/{release_id}", "--field", "draft=false"))
        check_release(published, tag, notes, draft=False)
        if published["id"] != release_id:
            raise ValueError("GitHub returned a different release after publication.")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", required=True)
    parser.add_argument("--tag", required=True)
    parser.add_argument("--commit", required=True)
    parser.add_argument("--fingerprint", required=True)
    parser.add_argument("--bundle", required=True, type=Path)
    args = parser.parse_args()
    try:
        publish(args.repo, args.tag, args.commit, args.fingerprint, args.bundle)
    except (ValueError, OSError, EOFError, KeyError, tarfile.TarError, zipfile.BadZipFile) as error:
        parser.exit(1, f"{error}\n")
    except subprocess.CalledProcessError as error:
        parser.exit(1, f"GitHub publication command failed: {error.cmd[0]}. Inspect the release before rerunning.\n")
    print("Published the verified GitHub release draft.")


if __name__ == "__main__":
    main()
