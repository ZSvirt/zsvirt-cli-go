# ZSVirt CLI for Go

面向 ZSVirt 运维、PowerShell 用户和 AI Agent 的独立命令行项目。仓库名为 `zsvirt-cli-go`，计划发布的命令为 `zsvirt`（Windows 为 `zsvirt.exe`）。当前已实现命令发现、连接管理、Host/VM 查询、单台 VM 启动与状态等待，以及网络资源关系查询。

| 使用方式 | 设计目标 |
| --- | --- |
| 交互式 CLI | 使用 context 切换环境，以 `get` 查询、`describe` 查看单个资源，按资源执行生命周期操作。 |
| 脚本和 Agent | 使用稳定的 JSON、退出码、分页和明确的写确认。 |
| PowerShell | 原生模块输出可用于管道的对象，按明确的命令、参数和行为清单兼容 PowerCLI 脚本。 |
| 网络管理 | 以 vSwitch 和端口组组织网络，按资源身份关联虚机网卡。 |

命令风格和功能覆盖以上游 CLI 为参照，管理接口通过 ZSVirt 对应的 Go SDK 调用。项目约定包含开发顺序、测试数据边界和能力验收标准。[开发原则](AGENTS.md) · [SDK](https://github.com/terraform-zstack-modules/zsphere-sdk-go) · [参考 CLI](https://github.com/terraform-zstack-modules/zstack-cli-go)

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

联网命令需要含 `WithAPITransport` 的 SDK。当前固定的 v1.1.2 支持独立离线构建。联调使用包含该接口的 SDK 工作树和忽略的 `go.work`。依赖版本与当前验证范围见[上游参考基线](docs/reference/baseline.md)。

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

从源码导入 ZSVirt.PowerCLI 可获取带连接身份的管道对象。PowerCLI 脚本兼容清单支持八个显式入口，包括盘点查询和带确认的 Start-VM。参数、示例和验证方式见 [PowerShell 使用说明](powershell/README.md)。


## CI 与分发候选

- [Go CI](.github/workflows/ci.yml) 在分支 push 和 PR 上运行 Linux/macOS 的 `go vet`、竞态测试、构建、安装与卸载冒烟测试。Linux 同时检查已跟踪文件并交叉编译 Windows x64。
- [Windows PowerShell 契约](.github/workflows/powershell.yml) 使用原生 Windows x64 PowerShell 7.4.22 和 Pester 5.7.1 跑 Go 契约及合成 CLI 子进程测试。工具包在解压前验证 SHA-256。
- [分发候选](.github/workflows/release.yml) 由版本 tag 或手动运行触发。Go 和 Windows 契约均通过后才生成 Linux、macOS、Windows x64 CLI 包、Windows PowerShell 包及 `SHA256SUMS`。Windows 作业验证随包 CLI 版本、提交和摘要。版本 tag 还会核对每个归档的 SHA-256，为 `SHA256SUMS` 生成 GPG 分离签名 `SHA256SUMS.sig`，验签通过后将签名、清单和归档一起上传为 `zsvirt-release-candidates`。手动运行分支时生成未签名的预览包。

Go 检查与构建以 `GOWORK=off` 运行。基础 CI 在日志中显示当前 SDK 无法执行的联网契约。分发候选开启 `ZSVIRT_REQUIRE_MANAGEMENT_CONTRACTS=1`，此类契约会使检查失败。当前工作流交付 Actions 候选制品，GitHub Release 和 PowerShell Gallery 发布待配置。

本地可用 `GOWORK=off make verify` 复跑 Go 检查和安装冒烟测试。

### 配置发布签名

在仓库的 Settings → Secrets and variables → Actions 配置 `GPG_PRIVATE_KEY`（发布私钥的 ASCII 导出）和 `PASSPHRASE`（私钥口令，有口令时配置）。

从可信渠道获取并导入发布公钥后，在解压后的 Actions 制品目录依次验证签名和归档。预期 GPG 报告签名有效，签名密钥指纹与发布方提供的指纹一致，随后所有归档的 SHA-256 校验通过。

```sh
gpg --verify SHA256SUMS.sig SHA256SUMS && sha256sum -c SHA256SUMS
```

macOS 上也可以用 `shasum -a 256 -c SHA256SUMS` 校验归档。
