# 上游参考基线

参考 CLI 固定提交为 `9d6c7175c444a6bded33f3215217d86beff78cc4`。从此提交的命令索引、PowerShell 打包定义与能力清单、兼容文档复算，得到 212 个 CLI 叶命令、57 个符合源码打包条件的原生入口和 8 个兼容名。Windows 制品需要独立验收。

```sh
python3 scripts/check_reference_baseline.py ../zstack-cli-go bmad-output/capability-matrix.md
python3 scripts/check_public_inputs.py
```

第一条使用本地规划矩阵，按名称报告遗漏、多余和重复项。用同一规则比较前后版本时，变更记录需同时列出旧名与新名。第二条读取暂存索引，按位置和规则报告可能的现场数据。提交前仍需人工核对受检文件和二进制制品。

可给第一条命令传入 `--cli`，直接核对候选二进制的命令和别名。将 `--module-root` 指向解压的模块 ZIP 或仓库包后，脚本会导入原生模块与显式兼容模块，并核对实际导出。用 `--pwsh` 可指定 PowerShell 可执行文件。矩阵中 `—` 标记缺对应入口且已登记差异的条目。报告中的入口数量适用于命令发现，参数和运行行为以各项验收为准。

固定参考把 `--group-by` 直接传给 API。实验中的 ZSVirt 对 VM 和宿主机状态分组仍返回同状态的多条记录。ZSVirt CLI 使用 SDK 按原过滤和排序分页，本地根据一个输出字段的值保留每组第一条资源。分页窗口和总数均以分组为准。

管理 SDK 固定为 `v1.1.3`，对应提交 `beea875d199f2e3cd7795af30609d9d5b83a6a7f`。

| 用途 | SDK 源码证据 |
| --- | --- |
| 登录与会话 | `pkg/client/client.go` 的 Login、ValidateSessionId、Logout |
| vSwitch | `L2VirtualSwitchNetworkInventoryView` 与对应查询方法 |
| 端口组 | `PortGroupInventoryView`，提供 vSwitchUuid 和 l2NetworkUuid |
| 底层 port group 网络与 VM NIC | `L2PortGroupNetworkInventoryView`、`VmNicInventoryView`。NIC 的 `l3NetworkUuid` 对应原生端口组 UUID，实验环境已按 UUID 核对。底层 L2 有独立 UUID。 |

| 差异 | 消费 Story | 状态 |
| --- | --- | --- |
| 原 SDK 客户端固定 HTTP，默认传输跳过证书校验 | 1.3 | CLI 通过 `v1.1.3` 的 `WithAPITransport` 配置协议和 HTTPS 证书校验 |
| 原 SDK 传输失败时会直接写诊断 | 1.3 | CLI 启用 `v1.1.3` 管理传输，自己控制机器输出和诊断 |
| VM 内存字段的缺失与显式零不可区分 | 2.1 | 查询通过 SDK 完整响应保留零值和缺失字段，合成测试通过 |
| SDK 请求及轮询取消 | 2.2 | `v1.1.3` 的管理请求支持取消。合成测试覆盖提交及任务轮询超时，操作最多提交一次。 |
| PowerShell AK/SK 的 `-ApiTimeZone` | 6.2.1a | CLI 和 PowerShell 通过 `v1.1.3` 的 `WithAccessKeyTimeZone` 指定连接签名时区。请求及轮询使用对应 `Date` 和 HMAC。 |

| Epic 2 命令 | SDK 对应路径 | 关键差异 |
| --- | --- | --- |
| `get hosts`、`get instances` | PageHost、PageVmInstance 对应的 SDK 查询路径 | CLI 从完整响应投影，字段选择在本地进行。全分页发现偏移不一致、重复或空中间页时返回错误。 |
| `describe instance` | GetVmInstance 对应的 SDK 详情路径 | 详情保留关系 UUID。关联读取失败时保留告警和空值。 |
| `instance start` | StartVmInstance 对应的 SDK 动作路径，使用 `SubmitStartVmInstance` 获取回执 | 每次只允许一个 UUID。重名时报冲突。 |
| `wait instance` | GetVmInstance 对应的 SDK 详情路径 | 只读轮询目标 UUID 的 VM 管理状态。 |
| `update instance --state` | `APIUpdateVmInstanceMsg.state` 直接修改 VM 状态记录 | 用 `instance start`、`instance stop` 改变运行状态，并用 `wait instance` 核对结果。 |
| `update instance --default-l3-network` | `APIUpdateVmInstanceMsg.defaultL3NetworkUuid` 使用 L3 UUID | 可按唯一名称或 UUID 选择已挂接的普通 L3 或原生端口组。也可用 `--default-port-group` 与 `--vswitch` 指定原生端口组。 |

参考的 VM 和数据卷创建支持 `--uuid-only -o json`。ZSVirt 使用同样的 `create/items` 和 `create-volume/targetUuid` 输出结构。VM 脚本可用 `--l3-network` 指定普通 L3 或原生端口组，分别核对 Zone 和底层 L2 的集群关联，或底层 L2 和父 vSwitch。`APICreateVmFromVmBackupMsg` 也继承 VM 的 L3 选择契约，备份恢复沿用相同解析并读回普通 L3 网卡。创建的数据卷按原 UUID 核对身份、容量和放置，包含原生 LocalStorage 宿主机绑定。

固定参考的 `cmd/create/instance.go` 在参数和规格文件路径都会解析镜像、计算规格、L3 与放置名称。ZSVirt 普通模式按精确名称查询，拒绝重名，将解析后的 UUID 传入原生部署和归属校验。指定 `--uuid-only` 时各资源仍使用精确 UUID。

固定参考的 `create`、`delete` 和 `expunge` 支持在分组层指定 `--dry-run`，也接受 `-v` 或 `--verbose`。参考源码注册了 `--verbose` 参数，未使用该参数改变输出。ZSVirt 保留这两种参数的脚本写法。`create instance`、`create image`、`create instance-offering` 和 `create disk-offering` 支持用 `-f` 读取单个本地 YAML 或 JSON 规格。VIP、EIP、安全组和端口转发等入口由各自参数构建请求。删除和永久删除不接收规格文件。

数据卷创建使用 SDK 的 `CreateDataVolumeParamDetail.tagUuids`、`BaseParam.userTags` 和 `BaseParam.systemTags`。`APICreateDataVolumeMsg` 以 `VolumeVO` 为标签资源类型。普通用户标签由 `TagManagerImpl` 创建，已有简单标签由 `Tag2ManagerImpl` 异步挂接，可在 `APIQueryUserTagMsg` 的 `tagPatternUuid` 读回。临时系统标签可由服务端消费。LocalStorage 宿主机由 CLI 校验后生成对应系统标签。

`volume resize` 对关机 VM 的根卷使用 `APIResizeRootVolumeMsg`，经 SDK 提交根卷与 VM 的 UUID。`VolumeMevocoApiInterceptor` 要求至少增加 4 MiB，并将总容量对齐到 4 MiB。CLI 使用 `v1.1.3` 的 `SubmitResizeRootVolume` 保留异步回执，任务结束后读回根卷容量及双向归属。

PowerShell VM 删除和恢复遵循固定参考的连接内对象失效规则。已确认变更或结果未知后，先前取得的该 VM 对象需重新查询。原生永久清理使用同一规则。

PowerShell VM 操作通过 `-PollSeconds` 控制读回间隔。删除与永久清理使用 CLI 的 `--interval`，在 API 回执结束后只读核对原 UUID。`Stop-ZSVirtVM -StopHA` 将显式布尔值传给 SDK 的 `StopVmInstanceParamDetail.StopHA`。

`Wait-ZSVirtVM` 沿用固定参考 `Wait-ZStackVM` 的默认目标状态 `Running` 和两秒轮询间隔。活动 VM 可通过管道传入，也可在指定连接中按精确 UUID 等待。显式 `-State` 可用于观察其他管理状态。

固定参考的 `Set-ZStackHardDisk -CapacityGB` 使用小数 GiB。原生 `Set-ZSVirtHardDisk` 使用相同的容量类型，并将精确换算的字节数传给 CLI。关机根盘使用平台接口规定的 4 MiB 增量与对齐。

`Get-ZSVirtVolume` 支持固定参考的 `Get-ZStackVolume -Id -Name -Attached` 和 `-Unattached` 组合。CLI 查询限制在指定 UUID，模块在同一连接上应用名称和挂载状态过滤。原生 `-Exact` 同样可以与 UUID 一起使用。

与固定参考的卷、硬盘及卷快照写操作一致，原生 cmdlet 可按精确 UUID 选择卷、硬盘和快照。字符串选择从当前指定连接读取对应资源。硬盘卸载的 `-VM` 和快照回滚、删除的 `-Volume` 可用 UUID 核对父资源。活动对象仍携带所属连接。

固定参考的挂盘、加网卡、移除网卡及 ISO 操作可传入精确 UUID。ZSVirt 按当前连接查找目标，移除 NIC 或换盘时用 VM 和设备 UUID 限定读取。网卡变更复用原生端口组和 vSwitch 关系核对。

后台任务可在不同 PowerShell 进程中按同一 UUID 恢复和等待。等待遇到非预期终态时，ZSVirt 沿用 `ZSVirt.conflict`，以错误类别和异常数据 `ZSVirt.JobState` 表达实际终态。恢复结果无法确认时，异常数据包含 `ZSVirt.OutcomeUnknown` 及读回提示。

固定参考的 `Get-ZStackVM -Detail` 对应 `Get-ZSVirtVM -Id <UUID> -Detail`。详细对象使用 `describe instance`，保留普通对象的连接身份、精确内存字段和管道行为。关系 ID 及可读名称分别承载，关联读取失败以 `Warnings` 提示。

## 网络资源身份

对照 ZSVirt 服务端源码 `d057ed443f12e4ebc03f286751917a1448560ab6`。查询使用与管理 SDK 相同的资源路径。

| 用途 | 路径 | 服务端证据 |
| --- | --- | --- |
| 枚举 vSwitch | `v1/l2-networks/virtual-switch` | `APIQueryL2VirtualSwitchNetworkMsg` |
| 枚举原生端口组及检索详情 | `v1/l3-networks/port-group` | `APIQueryPortGroupMsg`。按 `vSwitchUuid` 查询父交换机下的端口组。 |
| 列出 VM 网卡及检索详情 | `v1/vm-instances/nics` | `APIQueryVmNicMsg`、`VmNicVO`。后者的 `l3NetworkUuid` 关联 `L3NetworkVO.uuid`。 |
| 区分普通 L3 | `v1/l3-networks` | `PortGroupVO` 继承 `L3NetworkVO`，`PortGroupInventory` 的类型值为 `portGroup`。仅在原生资源查不到时读取对应 L3。 |

`PortGroupFactory` 写入 `vSwitchUuid` 和 `l2NetworkUuid`。NIC 详情使用原生端口组读回的这两个字段，按前者验证交换机身份，并保留后者供核对。其他 L2/L3 类型的全量盘点仍待核对。原生端口组写入与网卡绑定已通过合成 API 验收，服务端部署版本与现场样本分开记录。

`create l3-network`、`update l3-network` 和 `delete l3-network` 根据资源类型使用原生端口组或普通 L3 的提交和读回。创建接收底层 L2 的 UUID 或唯一 L2 名称，从原生底层 L2 推导父 vSwitch。更新和删除接收 UUID 或唯一 L3 名称，原生端口组路径从关联读回父 vSwitch。显式 `--vswitch` 必须与原生读回一致。删除检查系统分类和 NIC、主机内核接口及 VIP 占用。

普通 `L3BasicNetwork` 走 `APICreateL3NetworkMsg`、`APIUpdateL3NetworkMsg` 和 `APIDeleteL3NetworkMsg`。创建先核对类型注册，确认底层为独立 VLAN 或无 VLAN L2，服务端按底层 L2 确定 Zone。CLI 按原 UUID 读回类型、Zone、底层关系、请求的元数据及标签。删除后核对原 L3 已移除且底层 L2 仍可读。

`APICreatePortGroupMsg` 继承 L3 创建契约。`L3NetworkManagerImpl` 在原生工厂返回后按新端口组 UUID 创建标签，CLI 按该 UUID 核对用户标签和异步标签模板绑定。SDK 的 `CreatePortGroupParamDetail.L2NetworkUuid` 指定已有底层 L2。`VirtualSwitchApiInterceptor` 校验其所在 vSwitch，`PortGroupFactory` 采用指定的底层 L2。CLI 从同一 L2 读取 VLAN 字段、校验显式参数，并在提交后核对绑定 UUID。

参考 L3 的 `--system` 对应原生端口组及普通 L3 的系统标记和分类。`L3NetworkCategory` 要求系统标记与 `System` 同时启用。创建系统网络时，`L3NetworkManagerImpl` 使用请求的 L2 查找关联宿主机并同步管理服务类型。`APICreatePortGroupMsg.getType()` 固定为 `portGroup`，普通 L3 使用 `L3BasicNetwork`。

参考命令 `instance attach-l3` 的静态 IP、驱动和 MAC 参数由 `instance attach-port-group` 提供。固定服务端的 `APIAttachL3NetworkToVmMsg` 接收 `staticIp` 和 `driverType`。`VmNicParamValidator` 校验 `vmNicParams` 中的 `mac`，`VmAllocateNicFlow` 从该参数分配地址。CLI 通过 SDK 传递这些设置，核对 `VmNicInventory` 的 `ip`、`usedIps`、`driverType` 和 `mac`。

`instance attach-port-group` 与 `instance detach-port-group` 的 `--uuid-only -o json` 使用参考设备脚本的 `attach-nic`、`detach-nic` 回执。原生命令仍要求端口组和 vSwitch UUID。预览在线核对归属，确认后仅在读回通过时报告成功。结果未知时保留可用于核查的绑定身份。

兼容入口 `instance attach-l3` 与 `instance detach-l3` 支持普通 L3 和原生端口组。`VmInstanceApiInterceptor` 使用 `L3NetworkVO` 及底层 L2 的集群关系校验挂接，并按 NIC UUID 校验解绑。CLI 对普通 L3 核对 Zone、底层 L2 和 VM 网卡，对原生端口组核对父 vSwitch、底层 L2 和 VLAN。按网络解绑要求 VM 上只有一张网卡匹配，精确模式需要 VM 和网卡 UUID。`update instance --default-l3-network` 同样核对网络归属及已挂接的网卡。

原生 vSwitch 专用创建路径为 `/l2-networks/virtual-switch`。原生 vSwitch 与通用 L2 记录使用同一个 UUID，确认类型为 `virtualSwitch` 和 Zone 后才通过通用 L2 路由改名、删除或变更集群关联。底层 L2 端口组保持独立 UUID。集群挂接按服务端声明使用名为 `null` 的参数对象传递 provider，操作后检查 vSwitch 和各底层端口组的集群列表。

原生 vSwitch 支持参考的名称入口 `update l2-network`、`delete l2-network` 和 `l2-network attach-cluster`、`l2-network detach-cluster`。以名称调用时先在通用 L2 清单核对唯一匹配及类型，再按同一 UUID 核对原生 vSwitch 记录。确认、写入和关系读回复用原生路径。

固定参考的 `create l2-network --vlan` 使用独立 `L2VlanNetwork`。ZSVirt 的 `APIGetL2NetworkTypesMsg` 可读取该类型是否已注册，`APICreateL2VlanNetworkMsg` 使用独立 VLAN 创建路由。SDK 补丁保留其异步回执。CLI 核对 VLAN、物理接口、Zone、交换机后端和标签绑定。按名称或 UUID 更新及删除时，核对通用 L2 和 VLAN 专用库存。删除先查询集群、宿主机、L3 和内核接口依赖，再确认两个视图均已移除该 UUID。

原生 vSwitch 下的 VLAN 使用 `create port-group --vlan`。独立 VLAN、原生 vSwitch 和端口组创建消息都缺少通用 `isolated` 和 `pvlan` 字段。底层 L2 端口组单独创建的消息已标记弃用，服务端推荐通过原生端口组创建。

独立 VLAN 沿用 `l2-network attach-cluster` 和 `l2-network detach-cluster`，提交 `APIAttachL2NetworkToClusterMsg` 或 `APIDetachL2NetworkFromClusterMsg`。两种消息由 `L2VlanNetwork` 继承的处理器接收。服务端 `VmCascadeExtension` 通过底层 L2、L3、网卡及 VM 的集群处理解绑。CLI 按相同关系检查目标集群内的网卡，并通过宿主机核对内核接口的集群。确认后读回通用 L2 和 VLAN 视图，验证目标集群及其他原有关联。

原生 vSwitch 创建通过 `L2NetworkManagerImpl` 以新 vSwitch 的 L2 UUID 绑定标签。`VirtualSwitchApiInterceptor` 只接受与物理接口成对出现的 uplink bonding 系统标签，并将 `active-backup` 哈希策略规范为 `null`。CLI 按原 UUID 核对该系统标签、用户标签及异步创建的标签模板绑定。

`describe vswitch` 为原生 vSwitch 提供按 UUID 的独立读回。核对通用 L2 与原生 vSwitch，按父 UUID 查找端口组、底层 L2 和集群关系。bonding 查询限定 L2 资源类型和标签前缀，返回模式及哈希策略，便于核对实际配置。

`port-group add-ip-range` 使用已核对的原生端口组 L3 UUID。IPv4 和 IPv6 各有显式区间及 CIDR 接口。IPv6 对应 `APIAddIpv6RangeMsg` 和 `APIAddIpv6RangeByNetworkCidrMsg`，读回校验地址模式、前缀与区间。合成契约覆盖请求及回执，实际写入需使用专用测试端口组。

固定服务端的四种 IP 段新增处理器均在 `L3BasicNetwork` 以所属 L3 UUID 调用标签管理。`port-group add-ip-range` 和 `l3-network add-ip-range` 将 `tagUuids`、`userTags` 和 `systemTags` 传给 SDK，预览显示拥有者 UUID。通过 `Tag2ManagerImpl` 异步绑定的模板以所属 L3 UUID 和 `tagPatternUuid` 查询。

参考 L3 的 DNS、主机路由、IP 段和元数据变更可使用 `--fields` 选择列。原生命令按指定顺序显示绑定与操作结果。创建两个 IPv4 区间时，表格逐行显示已核对的新 UUID 和父端口组 UUID。

五条 `l3-network` 配置子命令按通用 L3 清单的类型选择目标，支持 `portGroup` 和 `L3BasicNetwork`。CLI 核对原生端口组的父 vSwitch 或普通 L3 的 Zone，并在提交前后核对底层 L2。兼容分组 `l2-network` 和 `l3-network` 都允许在子命令前传入 `--dry-run` 与 `--fields`。`delete ip-range` 可以按 UUID 或唯一段名称推导所属 L3，也可以用 `--l3-network` 限定名称查找。CLI 核对归属和已分配地址，删除后独立读回原段和所属网络。

参考网卡和 L2 集群操作继承 `--fields`。原生 VM 网卡和 vSwitch 集群绑定操作提供表格选列，可核对端口组、底层 L2、网卡或集群的精确身份。预览显示已有绑定或请求值，成功后显示经读回确认的结果。

## 网络服务接口差异

| 场景 | 服务端消息证据 | ZSVirt CLI 路径 |
| --- | --- | --- |
| 安全组挂接 | `APIAttachSecurityGroupToL3NetworkMsg`、`APIAddVmNicToSecurityGroupMsg` | `security-group attach-l3` 和 `detach-l3` 支持普通 L3 与原生端口组。挂接要求目标提供 SecurityGroup 服务，`add-nic` 核对精确网卡及其所属 L3。 |
| VIP 与 EIP | `APICreateVipMsg`、`APIGetEipAttachableVmNicsMsg` | `create vip --l3-network` 核对普通 L3 或原生端口组及所属地址区间，`eip attach` 校验候选与来宾地址。 |
| 端口转发 | `APICreatePortForwardingRuleMsg`、`PortForwardingManagerImpl` | `create port-forwarding` 支持服务端的 IPv4、TCP/UDP 与同长度端口映射。 |
| 负载均衡 | `APICreateLoadBalancerMsg`、`APICreateLoadBalancerListenerMsg`、`APICreateLoadBalancerServerGroupMsg` | `create load-balancer` 接受单个 VIP，由 VIP 决定地址族。监听器提供服务端定义的证书、健康检查、ACL 和 TLS 策略字段。 |
| 虚拟路由 | `APIQueryVirtualRouterVmMsg`、`APIQueryVirtualRouterVRouterRouteTableRefMsg`、`APIQueryVRouterRouteTableMsg`、`APIQueryVRouterRouteEntryMsg` | `describe virtual-router` 按 `virtualRouterVmUuid` 和 `routeTableUuid` 核对路由表。用 `get vrouter-route-tables` 和 `get vrouter-route-entries` 查询配置。 |

固定参考 CLI 的双 VIP、HTTP 版本、TCP Proxy Protocol、压缩算法及服务器组 IP 版本等选项缺少对应的当前 ZSVirt 创建消息字段。ZSVirt 的 `APICreateSecurityGroupMsg` 缺少 `vswitchType`，安全组通过已启用 SecurityGroup 服务的 L3 绑定。EIP、端口转发和负载均衡沿用服务端的 VIP、候选网卡及服务提供方规则。固定参考的虚拟路由入口提供目录查询，ZSVirt 另有按路由器 UUID 查询路由表的入口。管理对象和关系通过合成测试，现场流量需按部署单独验收。

固定参考的 EIP、端口转发、安全组和负载均衡命令继承 `--fields`。原生挂解绑、成员关系及安全组规则操作支持表格选列。可检查所选网卡、实际绑定、成员状态、端口映射或规则和所属安全组的 UUID。

`eip detach` 和 `port-forwarding detach` 沿用固定参考的资源名称或 UUID 入口。解绑消息只接收 EIP 或规则 UUID。CLI 先读回 `vmNicUuid` 及其所属 VM，提交前复核原绑定，提交后核对该关系已移除。`--nic` 和 `--vm` 可固定预期绑定。

[中文使用指南](../usage-zh.md) · [English usage guide](../usage-en.md)

## 身份管理接口差异

| 固定参考能力 | ZSVirt 原生契约 |
| --- | --- |
| 账号创建、更新、删除 | `APICreateAccountMsg`、`APIUpdateAccountMsg`、`APIDeleteAccountMsg`。原生更新使用 `PUT /accounts/{uuid}`。 |
| 角色和策略 | `APICreateRoleMsg` 和 `APIUpdateRoleMsg` 接受内嵌原生语句。可用 `role attach-account` 和 `role detach-account` 管理直接授权。 |
| 原生账号分组和授权来源 | `APIQueryAccountGroupMsg` 提供层级查询。`describe account-group` 使用树接口的第 0 层查询直接成员，并通过 `APIGetRolesForAccountGroupMsg` 核对直接授权和父组继承授权。PowerShell 对应 `Get-ZSVirtAccountGroup`。 |
| 原生账号组生命周期 | `APICreateAccountGroupMsg`、`APIUpdateAccountGroupMsg` 和 `APIDeleteAccountGroupMsg` 支持创建根组或子组、修改元数据和删除。服务先持久化组再挂接父组，客户端用预分配 UUID 检查残留。删除通过树、角色和资源接口检查依赖。 |
| 原生账号角色授权读回 | `APIQueryRoleAccountRefMsg` 返回账号角色关联。`describe account` 和 `Get-ZSVirtAccount -IncludeRoleGrants` 可读回直接授权，另可按 `accountPermissionFrom` 查询每条账号组来源。 |
| 独立 User、Policy、IAM2 Project 和 Organization | 固定 SDK 与服务源码缺少对应 CRUD 和项目生命周期消息。独立策略链接与参考角色的 IAM2 identity 字段需对应服务端契约。 |

[原生权限操作中文示例](../usage-zh.md#管理原生账号与角色) · [Native identity examples in English](../usage-en.md#manage-native-accounts-and-roles)

## 规格和镜像接口差异

| 固定参考能力 | ZSVirt 原生契约 |
| --- | --- |
| 创建计算和磁盘规格 | `ConfigurationManagerImpl` 会保存磁盘规格的 `sortKey`。计算规格请求虽然有该字段，固定服务源码的创建处理器不会保存自定义值。 |
| 镜像恢复和永久清理 | `APIRecoverImageMsg` 和 `APIExpungeImageMsg` 按存储副本执行。永久清理使用 `PUT /images/{uuid}/actions`。CLI 检查目标副本和其余副本。 |
| ImageStore 镜像元数据同步 | `APISyncImageMsg` 对整个 ImageStore 执行。命令要求确认存储范围，单独读回指定镜像的副本。 |
| 从卷或快照创建数据卷模板 | `APICreateDataVolumeTemplateFromVolumeMsg` 允许服务端选目标存储。快照对应的 `APICreateDataVolumeTemplateFromVolumeSnapshotMsg` 要求显式指定。 |
| ImageGroup 查询、从镜像创建与永久清理 | 固定 SDK 和 ZSVirt 源码缺少参考 `/imagegroups` 对应的原生契约。`/image-replication-groups` 用于存储复制，资源模型是 ImageReplicationGroup。 |
| 部署根卷模板和数据卷模板 | `APICreateVmInstanceMsg.diskAOs` 接收 `templateUuid`。`create instance --image ... --data-disk-template ...` 直接组合部署。`VolumeManagerImpl` 将模板 UUID 保留在数据卷的 `rootImageUuid`，CLI 据此核对来源和容量。 |

## 存储与 VM 备份清理

| 固定参考能力 | ZSVirt 原生契约 |
| --- | --- |
| 添加本地及 NFS 主存储 | `APIAddLocalPrimaryStorageMsg` 和 `APIAddNfsPrimaryStorageMsg` 继承 URL、Zone、名称及标签字段。SDK 的回执入口接受完整参数。 |
| 管理存储挂接 | 主存储以集群 UUID 和主存储 UUID 定位，备份存储以 Zone UUID 和备份存储 UUID 定位。CLI 独立读回存储绑定，变更主存储前核对集群的 Zone。 |
| 添加 ImageStore | `APIAddImageStoreBackupStorageMsg` 包含 SSH 参数和已有镜像导入开关。CLI 从文件或 stdin 读取口令，预览和结果省略连接信息。 |
| 删除 VM 备份 | `APIDeleteVmBackupMsg` 使用组 UUID。服务端发布的任务终态可能没有逐卷结果，CLI 按组和成员 UUID 读回，确认原记录消失或标记为 `Deleted`。 |

主存储和备份存储的新增、挂接、解除挂接和更新支持参考的 `--fields` 表格选列。表格按指定顺序展示字段，并沿用存储清单投影。可选字段包含相关集群或 Zone 与 `operationStatus`。输出省略存储地址和连接凭据。

## VM 来宾脚本

固定参考的 `get vm-scripts` 和 `get vm-script-records` 分别查询 `/scripts` 和 `/scripts/records`。创建、更新、删除与执行使用 GuestVmScript 消息。固定 SDK `v1.1.3` 和 ZSVirt 源码 `d057ed443f12e4ebc03f286751917a1448560ab6` 缺少这组路由及来宾脚本记录类型。原生的 `/vm-instances/{vmInstanceUuid}/xml-hook-script` 是 VM XML 配置钩子，无法提供来宾脚本库和运行记录。

## KVM 宿主机与监控告警

| 固定参考能力 | ZSVirt 原生契约 |
| --- | --- |
| 添加、更新和删除宿主机 | `APIAddKVMHostMsg`、`APIUpdateHostMsg`、`APIDeleteHostMsg`。添加核对 KVM 集群，SSH 口令由文件或 stdin 输入。删除前查询该宿主机的 VM 和本地存储引用。 |
| 创建和删除告警 | `APICreateAlarmMsg` 和 `APIDeleteAlarmMsg` 使用 `/zwatch/alarms` 路径。创建读回阈值、标签和通知动作。聚合类型写入服务端 `AlarmVO`，当前 `AlarmInventory` 不返回这个字段。 |
