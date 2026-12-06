# ZSVirt CLI for Go

[English](README.md) · [简体中文](README.zh-CN.md)

[文档目录](docs/README.zh-CN.md) · [CLI 使用手册](docs/usage-zh.md) · [PowerShell](powershell/README.zh-CN.md) · [Agent 指南](docs/agents.md) · [操作示例](examples/README.md) · [命令参考](docs/reference/commands.md) · [JSON 索引](docs/reference/commands.json) · [Sandbox CLI](docs/sandbox-migration.md)

[版本发布说明](docs/release-notes.md#简体中文)

`zsvirt` 面向终端、Agent 和 PowerShell 用户，Windows 下的命令为 `zsvirt.exe`。通过连接 context 盘点资源、操作 VM 和存储、管理原生 vSwitch 与端口组，以及查询账号、角色、监控和任务。PowerShell 模块提供对象和管道操作，可按需导入八个 PowerCLI 兼容命令。

| 使用方式 | 设计目标 |
| --- | --- |
| 交互式 CLI | 使用 context 切换环境，以 `get` 查询、`describe` 查看单个资源，按资源执行生命周期操作。 |
| 脚本和 Agent | 使用稳定的 JSON、退出码、分页和明确的写确认。 |
| PowerShell | 原生模块输出可用于管道的对象，按明确的命令、参数和行为清单兼容 PowerCLI 脚本。 |
| 网络管理 | 以 vSwitch 和端口组组织网络，按资源身份关联虚机网卡。 |

命令风格和功能覆盖以上游 CLI 为参照，管理接口通过 ZSVirt 对应的 Go SDK 调用。项目约定包含开发顺序、测试数据边界和能力验收标准。[开发原则](https://github.com/ZSvirt/zsvirt-cli-go/blob/main/AGENTS.md) · [SDK](https://github.com/terraform-zstack-modules/zsphere-sdk-go) · [参考 CLI](https://github.com/terraform-zstack-modules/zstack-cli-go)

Sandbox CLI 暂缓，待对应的 ZSVirt Go 实现和 SDK 就绪。

## 开发构建与使用

需要 Go 1.22+。macOS 26 上可使用与 macOS CI 和候选包构建一致的 Go 1.26.x。离线构建使用固定的管理 SDK 版本。

```sh
GOWORK=off go build -o .local/bin/zsvirt ./cmd/zsvirt
.local/bin/zsvirt --help
.local/bin/zsvirt version -o json
.local/bin/zsvirt completion zsh
```

在 macOS 或 Linux 上可用 `make install PREFIX=<安装前缀>` 安装。使用相同前缀运行 `make uninstall` 即可移除本项目安装的文件。如该前缀已有同名命令，请选择另一安装前缀并通过完整路径调用。Windows 构建时输出文件名为 `zsvirt.exe`。

默认配置位于 `~/.zsvirt-cli/config.yaml`，可用 `ZSVIRT_CONFIG` 指定独立路径。使用 `--context <name>` 选择单次连接，使用 `config use-context <name>` 修改默认连接。以下命令中的登录密码通过 stdin 提供。

```sh
zsvirt login https://manager.example.test --context-name demo --username operator --password-stdin
zsvirt config get-contexts -o json
zsvirt --context demo doctor --offline
zsvirt --context demo logout
```

HTTPS 使用系统信任链。私有 CA 可通过 `ZSVIRT_CA_FILE` 指定 PEM 证书包。显式 HTTP 和不带协议的 `host[:port]` 用于已有 HTTP 管理端点，其中省略端口时沿用参考 CLI 的 8080。

项目固定管理 SDK `v1.1.3`，该版本提供联网命令的 HTTP 传输和资源变更的提交回执。独立检出可通过 `GOWORK=off` 构建。Sandbox 等待所需的 ZSVirt Go 服务与 SDK。[SDK 与验证状态](docs/reference/baseline.md)

## Host 和 VM

查询默认输出表格。脚本可用 `-o json --error-format json`，并通过 `--fields` 选择字段。`--all-pages` 默认按 UUID 排序，`--limit` 可指定每页条数。`memorySizeBytes` 输出精确字节数，未上报时为 `null`。

```sh
zsvirt --context lab get hosts -o json
zsvirt --context lab get instances --all-pages --fields uuid,name,state,memorySizeBytes -o json
zsvirt --context lab describe instance "$VM_UUID" --uuid-only -o json
```

在已授权的测试 context 中，用已知的单台 VM UUID 预览、确认和读回。

```sh
zsvirt --context lab instance start "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab instance start "$VM_UUID" --uuid-only --yes -o json --error-format json
zsvirt --context lab wait instance "$VM_UUID" --uuid-only --for Running -o json --error-format json
```

启动操作成功表示 API 任务已经完成。等待命令另外确认管理面状态。`instance start` 要求唯一目标，重名时请使用 UUID。启动响应丢失或超时时，先用同一 context 和 UUID 读回状态。机器诊断的 `phase` 区分提交、任务及资源等待。

## vSwitch、端口组和 VM 网卡

```sh
zsvirt --context lab get vswitches -o json
zsvirt --context lab get port-groups --vswitch "$VSWITCH_UUID" -o json
zsvirt --context lab get nics --vm "$VM_UUID" -o json
zsvirt --context lab describe nic "$NIC_UUID" -o json
```

`get port-groups` 会列出同名条目，可用 `--vswitch` 按父交换机 UUID 筛选。`describe nic` 的 `binding` 同时显示网卡绑定的 L3、原生端口组、底层 L2 和父 vSwitch 的已知 UUID。关联存在且可读时状态为 `resolved`。未绑定、普通 L3、权限不足、找不到关系和关系不完整分别为 `unbound`、`not_port_group`、`restricted`、`not_found` 和 `incomplete`。

## PowerShell

从源码导入 ZSVirt.PowerCLI 可获取带连接身份的管道对象。PowerCLI 脚本兼容清单支持八个显式入口，包括盘点查询和带确认的 Start-VM。参数、示例和验证方式见 [PowerShell 使用说明](powershell/README.zh-CN.md)。


## CI 与分发候选

- Go CI 在分支 push 和 PR 上运行 Linux/macOS 的 `go vet`、竞态测试、构建、命令索引及安装与卸载冒烟测试。Linux 同时检查已跟踪文件并交叉编译 Windows x64。
- Windows PowerShell 契约使用原生 Windows x64 PowerShell 7.4.22 和 Pester 5.7.1 跑 Go 契约及合成 CLI 子进程测试。工具包在解压前验证 SHA-256。
- 分发候选由版本 tag 或手动运行触发。Go 和 Windows 契约均通过后才生成 Linux、macOS、Windows x64 CLI 包、Windows PowerShell 包及 `SHA256SUMS`。Windows 作业验证随包 CLI 版本、提交和摘要。版本 tag 还会核对每个归档的 SHA-256，为 `SHA256SUMS` 生成 GPG 分离签名 `SHA256SUMS.sig`，验签通过后将签名、清单和归档一起上传为 `zsvirt-release-candidates`。手动运行分支时生成未签名的预览包。

Windows 模块 ZIP 附带可按版本并存的离线安装脚本。 [离线安装](powershell/README.zh-CN.md#离线安装稳定版-zip)

Go 检查与构建以 `GOWORK=off` 运行。基础 CI 在日志中显示当前 SDK 无法执行的联网契约。分发候选开启 `ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS=1`，此类契约会使检查失败。推送版本 tag 或选择默认的 `candidate` 目标时，工作流上传 Actions 候选制品。

分发工作流在启动 Go 和 Windows 契约前检查固定 SDK 的管理传输能力。本地可用 `GOWORK=off ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS=1 go test -count=1 -run '^TestManagementSDKTransport$' ./cmd/zsvirt` 复查。

本地可用 `GOWORK=off make verify` 复跑 Go 检查、安装冒烟测试并核对命令索引和 Shell 示例。改动命令、别名、参数或默认值后，运行 `GOWORK=off make docs`。

### 配置发布签名

版本 tag 构建会先检查是否已配置签名私钥。公开发布前，在 `RELEASE_GPG_FINGERPRINT` 中配置完整的可信指纹。配置后，签名前会核对导入密钥的指纹。检查只显示失败原因。

在仓库的 **Settings → Secrets and variables → Actions** 中配置 Secrets。`GPG_PRIVATE_KEY` 使用发布私钥的 ASCII 装甲导出文件。私钥设有口令时，另将口令配置为 `PASSPHRASE`。

签名制品上传前，工作流核对每个 CLI 可执行文件的操作系统和架构，并检查独立 Windows 归档与 PowerShell 包内的 CLI 字节是否相同。稳定版还逐项比对 PowerShell ZIP 与仓库包中的模块脚本、兼容脚本和文档。

从可信渠道获取发布公钥和预期指纹。将 `RELEASE_PUBLIC_KEY` 设为公钥文件路径，查看文件的指纹并与预期值比对，再导入公钥。

```sh
gpg --show-keys --with-fingerprint "$RELEASE_PUBLIC_KEY"
```

在解压后的 Actions 制品目录中导入已核对的公钥，并验证签名。确认 GPG 报告签名有效且签名者为预期的发布密钥后，再校验各归档的摘要。

```sh
gpg --import "$RELEASE_PUBLIC_KEY"
gpg --verify SHA256SUMS.sig SHA256SUMS
sha256sum -c SHA256SUMS
```

macOS 上也可以用 `shasum -a 256 -c SHA256SUMS` 校验归档。

### 在 Linux 和 macOS 上安装、升级或回退 CLI

验签并校验归档后，将其解压到新目录。在解压目录中运行包内安装脚本，并指定安装目录。以下示例将 CLI 安装到当前用户的 `$HOME/.local/bin`。

```sh
ZSVIRT_INSTALL_DIR="$HOME/.local/bin"
sh ./install.sh install "$ZSVIRT_INSTALL_DIR" ./zsvirt &&
    "$ZSVIRT_INSTALL_DIR/zsvirt" version -o json
```

升级时，保留已验证的旧版二进制用于回退，并将 `ZSVIRT_INSTALL_DIR` 设为当前 CLI 所在目录。通过 `make install PREFIX=<安装前缀>` 安装时，默认目录是 `<安装前缀>/bin`，也可以用 `BINDIR` 指定。在已验证的新版解压目录中执行以下命令。

```sh
sh ./install.sh uninstall "$ZSVIRT_INSTALL_DIR" &&
    sh ./install.sh install "$ZSVIRT_INSTALL_DIR" ./zsvirt &&
    "$ZSVIRT_INSTALL_DIR/zsvirt" version -o json
```

核对返回的 `version` 和 `commit` 是否与发布版本一致。回退时，使用同一安装脚本和安装目录，将 `ZSVIRT_PREVIOUS_BINARY` 设为已验证的旧版二进制路径。

```sh
sh ./install.sh uninstall "$ZSVIRT_INSTALL_DIR" &&
    sh ./install.sh install "$ZSVIRT_INSTALL_DIR" "$ZSVIRT_PREVIOUS_BINARY" &&
    "$ZSVIRT_INSTALL_DIR/zsvirt" version -o json
```

卸载时运行 `sh ./install.sh uninstall "$ZSVIRT_INSTALL_DIR"`。安装脚本会先确认 `zsvirt` 文件的归属，再执行卸载。

### 发布已有版本 tag

手动运行发布工作流时可以选择发布渠道。将可信的发布签名密钥指纹配置为 Actions 变量 `RELEASE_GPG_FINGERPRINT`。GitHub 作业先上传到草稿，再下载并核对制品是否与签名候选一致。确认 tag、包内 CLI 提交和双语说明后公开 Release。工作流会再次下载公开制品，验证 Linux amd64 CLI 的安装、版本、提交和卸载。Gallery 作业从已发布的 GitHub Release 取同一份稳定版模块包，上传后重新下载并核对摘要。随后在 Windows x64 上从 Gallery 安装该版本，比较已安装文件和已核验的包，导入模块，检查内置 CLI 的版本、提交及帮助，并确认卸载成功。Gallery 作业使用 `PSGALLERY_API_KEY` Actions secret。GitHub 发布通过后再运行第二条命令。

上传中断时重跑失败的作业，以复用同一份签名候选。作业逐字节核对草稿中的已有制品，并补传缺少的文件。草稿制品或说明存在差异时需要核查后再发布。

```sh
gh workflow run release.yml --ref "$RELEASE_TAG" -f destination=github
gh workflow run release.yml --ref "$RELEASE_TAG" -f destination=gallery
```

Gallery 使用稳定版本 tag。需要用最新版工作流处理已有的稳定版时，从 `main` 触发工作流并传入 `-f destination=gallery -f gallery_tag="$RELEASE_TAG"`。工作流会下载并验签该 tag 对应的制品。

GitHub 发布可附加 `-f upgrade_from="$PREVIOUS_RELEASE_TAG"`，在创建 Release 前验证 Linux amd64 的升级和回退。两个标签都是稳定版时，也会在 Windows x64 上用两份 PowerShell 仓库包验证安装、升级、回退和卸载。请选择已发布且使用当前可信密钥签名的旧版本。工作流会先验签并校验两份制品，再开始安装。

打 tag 前更新该版本的双语发布说明。各 CLI 归档均包含 tag 对应的说明，GitHub 发布作业会将同一份说明放在自动生成的变更列表之前。 [发布说明](docs/release-notes.md#简体中文)
