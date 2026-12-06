# Agent 指南

[English](agents.en.md) · [简体中文](agents.md) · [文档目录](README.zh-CN.md)

1. 阅读[命令索引](reference/commands.json)，用本机的 `zsvirt ... --help` 确认参数。发送远程请求前确认已授权的端点、context、资源 UUID 和操作内容。
2. 显式传入 `--context`。用 `-o json --error-format json`，分别解析 stdout、stderr 和进程退出码。自动化测试使用独立的 `ZSVIRT_CONFIG`，秘密从 stdin 传入。
3. 写入前先查询。以 `--uuid-only --dry-run` 预览精确目标，确认后用 `--yes` 发送一次，再独立观察资源。结果未知时先读回资源和任务状态，再决定是否重试。

结构化错误包含 `code`、`message` 和 `exitCode`。生命周期错误可能包含 `phase`，失败的操作也可能在 stdout 返回结构化结果。用 `items[].outcome` 判断结果是否未知，保持结果与诊断分流。

只读流程使用具备所需资源权限的会话或密钥。原始输出和鉴权材料留在私有目录。共享合成示例、已批准的摘要和对应版本的命令参考。

## 安装运维 Skill

通过 CLI 二进制为 Codex、Claude Code、Cursor、Copilot 或 DeepCode 安装 `zsvirt-operations`。先用 `--dry-run` 确认目录。项目安装选择现有项目目录，自定义 Agent 通过 `--dest` 指定 Skill 父目录。升级使用 `--replace`，结果会返回上一版的备份位置。

```sh
zsvirt skill install --agent codex --scope project --project "$PROJECT_DIR" --dry-run
zsvirt skill install --agent codex --scope project --project "$PROJECT_DIR" -o json
zsvirt skill export --agent workbuddy --file ./zsvirt-operations.zip -o json
```

登录 WorkBuddy 桌面端，在「专家·技能·连接器」中打开「技能」，选择「添加技能 → 上传技能」，上传导出的 ZIP。在「已安装」中查找 **ZSVirt 运维** 或 **ZSVirt Operations**，显示名称取决于界面语言。技能标识为 `zsvirt-operations`。使用已授权的 context 做一次只读查询。[WorkBuddy 桌面端技能指南](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Skills-Market)

[CLI 使用手册](usage-zh.md) · [示例](../examples/README.md)

## Sandbox Skill

租户 Skill 可与管理 Skill 并存。省略名称仍选择已有运维 Skill。无需凭据即可核对已安装二进制的版本与沙箱命令帮助。

```sh
zsvirt skill install --name zsvirt-sandbox --agent codex --scope project --project . --dry-run
zsvirt skill install --name zsvirt-sandbox --agent codex --scope project --project .
zsvirt skill export --name zsvirt-sandbox --agent workbuddy --file sandbox-skill.zip
```

应用提供租户凭据和已批准模板，或交接精确的实例 ID、执行 ID 与最后处理游标。参阅 [Sandbox CLI 迁移指南](sandbox-migration.md)。
