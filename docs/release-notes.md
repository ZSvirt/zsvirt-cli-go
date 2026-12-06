## 简体中文

- `zsvirt` 提供账号密码和 AK/SK 登录、可复用的 context、JSON 输出及明确的写入确认。CLI 覆盖 VM 生命周期，镜像、卷、快照、备份和光驱，以及原生 vSwitch、端口组、网卡及适用的网络服务。
- 账号、账号组、角色、审计、监控、长任务和 ZQL 使用 ZSVirt 管理接口。原生账号组和角色适用于本平台的权限模型。独立 IAM2 用户、组织、项目和策略，以及来宾脚本库，依赖对应服务接口。新增租户 `zsvirt sandbox` 命令，支持创建、执行、文件、终端、会话和回收。内嵌 `zsvirt-sandbox` Skill 支持 Agent 操作。预构建 CLI 使用 Go Sandbox SDK v0.1.0。
- CLI 归档支持 Linux 和 macOS 的 amd64 与 arm64，以及 Windows amd64。Windows x64 模块需要 PowerShell 7.4 或更高版本。原生 cmdlet 提供对象与管道，PowerCLI 兼容模块可按需导入，包含八个已记录的命令。
- 下载后先使用可信发布公钥验证 `SHA256SUMS.sig`，再核对归档摘要。CLI 安装、升级和回退见归档内的中文 README。Windows 稳定版可从签名 ZIP 离线安装，也可在该版本发布到 PowerShell Gallery 后从 Gallery 安装。模块版本可以并存，可在新会话中固定导入所需版本。

## English

- `zsvirt` provides password and AK/SK authentication, reusable contexts, JSON output, and explicit confirmation for writes. The CLI covers VM lifecycle, images, volumes, snapshots, backups, and optical drives, as well as native vSwitches, port groups, VM adapters, and supported network services.
- Account, account group, role, audit, monitoring, long-job, and ZQL operations use the ZSVirt management API. Native account groups and roles follow the platform's authorization model. Separate IAM2 users, organizations, projects, and policies, and the guest script library, require corresponding service APIs. The tenant `zsvirt sandbox` commands cover creation, execution, files, terminal sessions, and reclamation. The embedded `zsvirt-sandbox` skill supports agent workflows. The prebuilt CLI uses Go Sandbox SDK v0.1.0.
- CLI archives support Linux and macOS on amd64 and arm64, plus Windows amd64. The Windows x64 module requires PowerShell 7.4 or later. Native cmdlets provide objects and pipelines, and the opt-in PowerCLI compatibility module includes eight documented commands.
- Verify `SHA256SUMS.sig` with the trusted release key, then check the archive digest. The README in each CLI archive covers installation, upgrade, and rollback. Install a stable Windows module from the signed ZIP offline or from PowerShell Gallery once that version is published there. Module versions can coexist, so a fresh session can import the required version explicitly.
