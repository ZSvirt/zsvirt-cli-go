# ZSVirt CLI for Go

[English](README.md) · [简体中文](README.zh-CN.md)

`zsvirt` manages ZSVirt resources from a terminal, an agent, or PowerShell. Use connection contexts for inventory, VM and storage operations, native vSwitch and port group management, account and role lookups, and monitoring and task queries. The PowerShell module exposes selected operations through objects and pipelines and provides eight optional PowerCLI compatibility commands.

| Topic | English | 简体中文 |
| --- | --- | --- |
| Documentation | [Index](docs/README.md) | [目录](docs/README.zh-CN.md) |
| Sandbox CLI | [Migration guide](docs/sandbox-migration.en.md) | [迁移指南](docs/sandbox-migration.md) |
| CLI | [User guide](docs/usage-en.md) | [使用手册](docs/usage-zh.md) |
| PowerShell | [Module guide](powershell/README.md) | [模块指南](powershell/README.zh-CN.md) |
| Agent workflows | [Agent guide](docs/agents.en.md) | [Agent 指南](docs/agents.md) |
| Examples | [Examples](examples/README.en.md) | [操作示例](examples/README.md) |
| Release notes | [English](docs/release-notes.md#english) | [简体中文](docs/release-notes.md#简体中文) |

The [command reference](docs/reference/commands.md) and [JSON index](docs/reference/commands.json) are generated from the CLI help. Use the help from your installed version to check its flags and defaults.

## Build and install

Use Go 1.22 or later. The macOS CI and candidate packages use Go 1.26.x for compatibility with macOS 26.

```sh
GOWORK=off make build
.local/bin/zsvirt --help
.local/bin/zsvirt version -o json
```

Windows uses `zsvirt.exe`. On Linux and macOS, use `make install PREFIX=<prefix>` and `make uninstall PREFIX=<prefix>` to manage a source installation. Choose a different prefix if the destination already contains a command named `zsvirt`.

The build pins management SDK `v1.1.3`, which provides the HTTP transport for online commands and the submission receipts for resource changes. You can build from a standalone checkout with `GOWORK=off`. Sandbox is deferred until the required ZSVirt Go service and SDK are available. [SDK and verification status](docs/reference/baseline.md)

## Candidate packages

The Actions workflow builds CLI archives for Linux and macOS on amd64 and arm64, a Windows x64 CLI archive, and a Windows x64 PowerShell archive. The package with the PowerShell module includes its own CLI. The workflow checks the pinned SDK's management transport before starting the strict Go and Windows management contracts. Run the same preflight locally with `GOWORK=off ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS=1 go test -count=1 -run '^TestManagementSDKTransport$' ./cmd/zsvirt`.

The Windows module ZIP includes an offline installer for side-by-side stable versions. [Offline installation](powershell/README.md#install-a-stable-zip-offline)

### Configure release signing

In the repository's **Settings → Secrets and variables → Actions**, set the Secrets `GPG_PRIVATE_KEY` to the ASCII-armored export of the release private key and `PASSPHRASE` to its passphrase if the key is encrypted.

Tagged candidate builds check that the private key is configured. Configure the full trusted fingerprint in `RELEASE_GPG_FINGERPRINT` before publishing. When configured, the workflow checks it against the imported key before signing. Failures identify the configuration to check.

A version tag produces a GPG detached signature for `SHA256SUMS`. Before uploading the signed candidate, the workflow checks each executable's target platform and matches the standalone Windows CLI to the bundled copies. For stable releases it also verifies that the PowerShell ZIP and repository package contain the same module scripts, compatibility scripts and documentation.

Obtain the release public key and expected fingerprint through a trusted channel. Set `RELEASE_PUBLIC_KEY` to the public key file. Display its fingerprint and compare it with the expected value before importing the key.

```sh
gpg --show-keys --with-fingerprint "$RELEASE_PUBLIC_KEY"
```

In the extracted Actions artifact directory, import the checked key and verify the signature. Confirm that the signature is valid and the signer matches the expected release key before checking the archive digests.

```sh
gpg --import "$RELEASE_PUBLIC_KEY"
gpg --verify SHA256SUMS.sig SHA256SUMS
sha256sum -c SHA256SUMS
```

On macOS, use `shasum -a 256 -c SHA256SUMS` for archive verification. Tag builds upload the public key alongside the signed candidates. Manual branch runs produce unsigned preview candidates.

### Install, upgrade or roll back the CLI on Linux and macOS

After verifying the archive, extract it into a new directory. From that directory, use the bundled installer with your chosen installation directory. For a new per-user installation, the example uses `$HOME/.local/bin`.

```sh
ZSVIRT_INSTALL_DIR="$HOME/.local/bin"
sh ./install.sh install "$ZSVIRT_INSTALL_DIR" ./zsvirt &&
    "$ZSVIRT_INSTALL_DIR/zsvirt" version -o json
```

For an upgrade, keep the verified previous binary for rollback and set `ZSVIRT_INSTALL_DIR` to the directory containing the installed CLI. A source installation with `make install PREFIX=<prefix>` uses `<prefix>/bin` unless you override `BINDIR`. Run these commands from the verified new package directory.

```sh
sh ./install.sh uninstall "$ZSVIRT_INSTALL_DIR" &&
    sh ./install.sh install "$ZSVIRT_INSTALL_DIR" ./zsvirt &&
    "$ZSVIRT_INSTALL_DIR/zsvirt" version -o json
```

Compare the reported `version` and `commit` with the expected release. For rollback, use the same installer and directory with `ZSVIRT_PREVIOUS_BINARY` set to the verified previous binary.

```sh
sh ./install.sh uninstall "$ZSVIRT_INSTALL_DIR" &&
    sh ./install.sh install "$ZSVIRT_INSTALL_DIR" "$ZSVIRT_PREVIOUS_BINARY" &&
    "$ZSVIRT_INSTALL_DIR/zsvirt" version -o json
```

For removal, run `sh ./install.sh uninstall "$ZSVIRT_INSTALL_DIR"`. The installer checks ownership of the `zsvirt` entry before removing it.

### Publish an existing tag

The release workflow accepts a publication destination when dispatched explicitly. Set the Actions variable `RELEASE_GPG_FINGERPRINT` to the trusted signing key fingerprint. The GitHub job uploads a draft, downloads its assets and checks that they match the signed candidate. It verifies the tag, embedded CLI commit and bilingual notes before making the draft public. It downloads the public release again and tests Linux amd64 installation, version, commit and removal. Gallery publication uses the same stable package from the published GitHub release and verifies its digest after download. A Windows x64 runner then installs that version from Gallery, compares the installed files with the verified package, imports the module, checks the bundled CLI's version, commit and help, and verifies removal. Set the `PSGALLERY_API_KEY` Actions secret for the Gallery job. Run the second command after GitHub publication has passed.

If an upload is interrupted, rerun the failed job to reuse its signed candidate. The job checks every existing draft asset byte for byte and uploads only the missing files. A draft with different assets or notes requires review before publication.

```sh
gh workflow run release.yml --ref "$RELEASE_TAG" -f destination=github
gh workflow run release.yml --ref "$RELEASE_TAG" -f destination=gallery
```

Tag pushes and the default `candidate` destination generate Actions artifacts. Gallery publication requires a stable version tag. To use the current workflow for an existing stable release, dispatch from `main` with `-f destination=gallery -f gallery_tag="$RELEASE_TAG"`. The workflow verifies and downloads the package for that tag.

Update the bilingual release notes for the version before tagging. The CLI archives include the notes from that tag, and the GitHub publication job uses the same text ahead of GitHub's generated change list. [Release notes](docs/release-notes.md#english)

For GitHub publication, supply `-f upgrade_from="$PREVIOUS_RELEASE_TAG"` to verify Linux amd64 upgrade and rollback before creating the release. When both tags are stable, the workflow also verifies PowerShell installation, upgrade, rollback, and removal on Windows x64 using the two repository packages. Choose an older published release signed by the configured trusted key. The workflow verifies both bundles before installing from either one.

## Development checks

Run `GOWORK=off make verify` to check Go code, run tests, verify installation and removal, and check the command index and shell examples. Run `GOWORK=off make docs` after changing CLI commands, aliases, flags, or defaults.
