# Sandbox CLI 迁移

[English](sandbox-migration.en.md)

统一 CLI 的 `zsvirt sandbox` 使用租户端点和 `ZSVIRT_SANDBOX_TOKEN`。通过已授权的环境注入凭据。可用 `ZSVIRT_SANDBOX_ENDPOINT` 或显式 `--endpoint` 指定租户 API。管理 `--context` 在发请求前被拒绝。命令接受 HTTPS，回环 HTTP 可用于本地试验或受控转发。Windows PowerShell 处理原始字节时可用二进制保真的外部重定向方式。

| 动作 | 试点参数与迁移约定 |
| --- | --- |
| create | TEMPLATE、TTL 和 reference 继续可用。写入需 request-key 和 yes。未给 TTL 时沿用服务端默认值，JSON 回执含 sandboxId 和 operationId |
| list | 默认上限 50、偏移 0。limit 支持 1–100，start 是零基偏移，可按 reference 查询。返回一页数组 |
| get | 通过实例 ID 读取状态和到期等观测字段 |
| wait | 对原实例等待协议握手，再读连接事实。超时用 get 查询原实例 |
| connect | 返回连接状态及协议版本 |
| write | 实例 ID、工作区路径和原始 stdin。保留回执 SHA-256。限 8 MiB |
| read | stdout 只包含已验证的字节。摘要错误时没有文件 stdout |
| exec | 保留分隔符后的 argv 和 detach。同步结果保存 executionId 和来宾退出码 |
| execution | 通过两个 ID 读回原执行。查询成功和来宾非零退出分别表达 |
| events | after 从上次消费的游标续读，stdout 每行一条 JSON，data 为 Base64 |
| cancel | 只取消指定实例中的指定执行。随后查询其实际状态 |
| destroy | 默认 JSON 仍表示 accepted。附加 wait 才等待回读，成功返回终态及 reclaimedAt |

Sandbox 的结构化输出默认紧凑 JSON，与此前试点脚本兼容。通用管理命令仍默认表格。Sandbox 查询可显式使用 table，执行支持原有 text 输出。read 和 events 保持各自固定格式。写操作 create、write、exec、cancel、destroy 均需显式 `--yes` 并传单个稳定的 `--request-key`，使用 `--dry-run` 可在无凭据、不读 stdin 且不发网络请求的情况下预览。恢复丢失回执时保留原键与原参。一次修复或新的业务执行使用新键。

| 同步 exec CLI 退出码 | 示例结果字段 |
| --- | --- |
| 10 | `{"executionId":"fixture-exec","state":"Exited","exitCode":1}` |
| 11 | `{"executionId":"fixture-exec","state":"Cancelled"}` |
| 12 | `{"executionId":"fixture-exec","state":"TimedOut"}` |
| 13 | `{"executionId":"fixture-exec","state":"Unknown"}` |

请求级诊断可用 `--error-format json`，保留独立的 stderr。已知的恢复身份会出现在诊断的 executionId 字段。流断开后从已消费游标续读。游标缺失时查询原执行。销毁受理和实际回收需要分别记录。

```sh
zsvirt sandbox list --limit 50 --start 0 -o json --error-format json
zsvirt sandbox create approved-template --request-key example-create --yes -o json
zsvirt sandbox read fixture-box result.txt > result.txt
zsvirt sandbox events fixture-box fixture-exec --after 1
zsvirt sandbox destroy fixture-box --request-key example-reclaim --yes --wait
```

源码构建固定 `github.com/terraform-zstack-modules/zsvirt-sdk-go v0.1.0`。构建账户需要通过 Git 访问组织私有仓库，并将该模块路径加入 `GOPRIVATE`。已构建的二进制无需 SDK 仓库权限。管理 SDK 仍固定 v1.1.3。使用可执行文件的 `version` 和帮助确认安装版本。

[安装和导出 Sandbox Skill](agents.md#sandbox-skill)
