# 上游参考基线

参考 CLI 固定提交为 `9d6c7175c444a6bded33f3215217d86beff78cc4`。从此提交的命令索引、PowerShell 打包定义与能力清单、兼容文档复算，得到 212 个 CLI 叶命令、57 个符合源码打包条件的原生入口和 8 个兼容名。Windows 制品需要独立验收。

```sh
python3 scripts/check_reference_baseline.py ../zstack-cli-go bmad-output/capability-matrix.md
python3 scripts/check_public_inputs.py
```

第一条使用本地规划矩阵，按名称报告遗漏、多余和重复项。用同一规则比较前后版本时，变更记录需同时列出旧名与新名。第二条读取暂存索引，按位置和规则报告可能的现场数据。提交前仍需人工核对受检文件和二进制制品。

管理 SDK 核查版本为 `v1.1.2`，提交 `7359c35d4832482825e65d08cd333b3d7d8bce47`。

| 用途 | SDK 源码证据 |
| --- | --- |
| 登录与会话 | `pkg/client/client.go` 的 Login、ValidateSessionId、Logout |
| vSwitch | `L2VirtualSwitchNetworkInventoryView` 与对应查询方法 |
| 端口组 | `PortGroupInventoryView`，提供 vSwitchUuid 和 l2NetworkUuid |
| 底层 port group 网络与 VM NIC | `L2PortGroupNetworkInventoryView`、`VmNicInventoryView`。NIC 上报 l3NetworkUuid。当前服务端源码说明原生端口组使用同一个 L3 UUID，部署实例待实测 |

| 差异 | 消费 Story | 状态 |
| --- | --- | --- |
| v1.1.2 固定 HTTP 及默认 SDK 传输跳过证书校验 | 1.3 | 安全传输已用本地 SDK 联调，待固定可下载版本 |
| v1.1.2 在传输失败时会写输出 | 1.3 | 本地联调已验证机器输出，待固定可下载版本 |
| VM 内存字段的缺失与显式零不可区分 | 2.1 | 查询通过 SDK 完整响应保留零值和缺失字段，合成测试通过 |
| SDK 请求及轮询取消 | 2.2 | 合成测试覆盖提交及任务轮询超时，操作最多提交一次。待固定可下载版本和真实环境验收 |

| Epic 2 命令 | SDK 对应路径 | 关键差异 |
| --- | --- | --- |
| `get hosts`、`get instances` | PageHost、PageVmInstance 对应的 SDK 查询路径 | CLI 从完整响应投影，字段选择在本地进行。全分页发现偏移不一致、重复或空中间页时返回错误。 |
| `describe instance` | GetVmInstance 对应的 SDK 详情路径 | 详情保留关系 UUID。关联读取失败时保留告警和空值。 |
| `instance start` | StartVmInstance 对应的 SDK 动作路径，使用本地新增的 SubmitStartVmInstance 获取回执 | 每次只允许一个 UUID。重名时报冲突。 |
| `wait instance` | GetVmInstance 对应的 SDK 详情路径 | 只读轮询目标 UUID 的 VM 管理状态。 |

## 网络资源身份

对照 ZSVirt 服务端源码 `d057ed443f12e4ebc03f286751917a1448560ab6`。查询使用与管理 SDK 相同的资源路径。

| 用途 | 路径 | 服务端证据 |
| --- | --- | --- |
| 枚举 vSwitch | `v1/l2-networks/virtual-switch` | `APIQueryL2VirtualSwitchNetworkMsg` |
| 枚举原生端口组及检索详情 | `v1/l3-networks/port-group` | `APIQueryPortGroupMsg`。按 `vSwitchUuid` 查询父交换机下的端口组。 |
| 列出 VM 网卡及检索详情 | `v1/vm-instances/nics` | `APIQueryVmNicMsg`、`VmNicVO`。后者的 `l3NetworkUuid` 关联 `L3NetworkVO.uuid`。 |
| 区分普通 L3 | `v1/l3-networks` | `PortGroupVO` 继承 `L3NetworkVO`，`PortGroupInventory` 的类型值为 `portGroup`。仅在原生资源查不到时读取对应 L3。 |

`PortGroupFactory` 写入 `vSwitchUuid` 和 `l2NetworkUuid`。NIC 详情使用原生端口组读回的这两个字段，按前者验证交换机身份，并保留后者供核对。其他 L2/L3 类型的全量盘点及网络写操作在后续增量中评估。已通过合成管理 API 契约，真实 ZSVirt 的适用版本、可见性和绑定样本仍待只读验收。
