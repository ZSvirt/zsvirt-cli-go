# ZSVirt CLI 使用手册

[English](usage-en.md) · [简体中文](usage-zh.md) · [文档目录](README.zh-CN.md)

## 连接与诊断

参照[项目说明](../README.zh-CN.md)选择制品并核验安装结果。从源码独立构建时，固定 SDK 支持离线命令。联网需要支持 `WithAPITransport` 的 SDK，VM 启动还需要提交回执接口。可以用忽略的本地 Go 工作区与具备接口的 SDK 检出做联调。

默认配置文件为 `~/.zsvirt-cli/config.yaml`。可通过 `ZSVIRT_CONFIG` 指定隔离文件。用 `--context` 覆盖单次调用，用 `config use-context` 修改默认连接。账号密码或 Access Key secret 通过 stdin 输入。运行前替换主机名，从已授权的来源设置 `ACCESS_KEY_ID`。

```sh
zsvirt login https://manager.example.test --context-name lab --no-switch --username operator --password-stdin --save-password=false
zsvirt login https://manager.example.test --context-name lab-key --no-switch --access-key-id "$ACCESS_KEY_ID" --access-key-secret-stdin
zsvirt config get-contexts -o json
zsvirt --context lab doctor -o json --error-format json
```

stdin 输入以 EOF 结束。`doctor --offline` 核查本地配置。在线诊断需可用的会话或密钥，以及查询区域的权限。HTTPS 使用系统信任链，也可以用 `ZSVIRT_CA_FILE` 指定可信的 PEM CA 证书包。只给主机名时默认 HTTP 8080，显式 URL 采用其协议和端口。

管理 API 对参与签名的 `Date` 请求头有时区要求时，可给 AK/SK 命令设置 `ZSVIRT_API_TIMEZONE`。使用 `Asia/Shanghai`、`Europe/Berlin` 等 IANA 时区名。`UTC` 使用标准 `GMT` 形式。无效值会在发送签名请求前报错。设置仅作用于当前 CLI 进程，默认使用本机时区。

```sh
ZSVIRT_API_TIMEZONE=UTC zsvirt --context lab get zones -o json
```

## 查询资源

读操作需要相应资源权限。JSON 查询默认输出资源数组。`--limit` 设置每页大小，`--all-pages` 默认按 UUID 遍历分页，`--fields` 选择输出字段。`memorySizeBytes` 上报时为整数，保留显式零，缺失时为 `null`。用 UUID 精确查询单个资源。

`--group-by` 先读取符合过滤条件的完整清单，再按一个输出字段的值分组。每组保留排序后遇到的第一条资源。默认按资源身份排序，`--fields` 可以省略分组字段。`--start` 和普通 `--limit` 作用于分组后的结果，`--all-pages` 下 `--limit` 用于原始分页。`--count` 和 `--reply-with-count` 返回完整分组数。

在 `-o table` 下，VM 克隆和迁移、卷挂载、卸载、扩容和恢复、快照创建和回滚，以及 ISO 操作可以用 `--fields` 选列。`operationStatus` 显示操作结果，`status` 显示可读到的资源状态。预览展示已知的身份，尚无数据的列留空。JSON 和 YAML 保持完整结果结构。

Zone、集群、宿主机、规格、卷、原生 vSwitch、网络服务和身份资源的元数据更新也支持表格选列。选中的元数据在预览中显示提议值，成功执行后显示读回确认的值。

```sh
zsvirt --context lab get hosts --limit 10 -o json --error-format json
zsvirt --context lab get instances --all-pages --fields uuid,name,state,memorySizeBytes -o json --error-format json
zsvirt --context lab get instances --group-by state --reply-with-count --fields state,uuid -o json
zsvirt --context lab describe instance "$VM_UUID" --uuid-only -o json --error-format json
zsvirt --context lab get l2-networks -q "zoneUuid=$ZONE_UUID" --fields uuid,name,type,virtualNetworkId -o json
zsvirt --context lab get l3-networks -q "l2NetworkUuid=$L2_UUID" --fields uuid,name,type,l2NetworkUuid -o json
zsvirt --context lab get port-groups --vswitch "$VSWITCH_UUID" -o json --error-format json
zsvirt --context lab describe nic "$NIC_UUID" -o json --error-format json
zsvirt --context lab update cluster "$CLUSTER_UUID" --description 'Example cluster' --dry-run --fields uuid,zoneUuid,description,operationStatus
zsvirt --context lab update volume "$VOLUME_UUID" --description 'Example volume' --dry-run --fields uuid,vmInstanceUuid,description,operationStatus
```

L2 和 L3 命令查询通用网络目录，包含这些目录中的原生资源。`virtualNetworkId` 保留服务端上报值，未上报时为 `null`。兼容字段 `vlan` 优先使用上报的 VLAN，其次取虚拟网络 ID，两者均缺失时为零。用 `get vswitches` 和 `get port-groups` 查看原生交换机和端口组属性。

NIC 绑定在可获得时展示 L3 UUID、原生端口组、底层 L2 UUID 和父 vSwitch。`resolved` 表示绑定完整且可读。其余值为 `unbound`、`not_port_group`、`restricted`、`not_found` 和 `incomplete`。名称重复时使用父子资源 UUID。

目录支持区域、镜像、计算规格、磁盘规格、主存储、镜像存储、快照、IP 段、账号、身份角色、后台任务、安全组、VIP、EIP 和负载均衡。其他盘点包括 CD-ROM、快照组、卷备份、监听器和服务器组、转发和安全规则、虚拟路由器及规格、告警和管理节点。后台任务行保留 UUID 和状态，省略请求数据。身份角色来自 ZSVirt 身份接口。

实例、网卡、磁盘、光驱、后台任务、快照、快照组和卷备份清单支持 `--pagination`。JSON 和 YAML 会返回包含 `items` 和总数 `total` 的对象。

```sh
zsvirt --context lab get images --all-pages --fields uuid,name,mediaType,status -o json --error-format json
zsvirt --context lab get snapshots -q "volumeUuid=$VOLUME_UUID" --pagination --fields uuid,volumeUuid,state,status -o json --error-format json
zsvirt --context lab get ip-ranges -q "l3NetworkUuid=$PORT_GROUP_UUID" -o json --error-format json
zsvirt --context lab get long-jobs --fields uuid,state,jobName,targetResourceUuid -o json --error-format json
```

## 启动一台 VM 并观察状态

在 `instance`、`update`、`security-group` 和 `eip` 等分组中，子命令支持的 `--dry-run` 和 `--fields` 可以放在分组名后，也可以放在子命令后。例如，`instance --dry-run start` 和 `instance start --dry-run` 都会预览启动。`instance` 动作的 `--yes` 也支持这两种位置。

确认所选身份有启动权限，目标是允许操作且已关机的 VM。按精确 UUID 预览、确认一次，再观察状态。

```sh
zsvirt --context lab instance start "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab instance start "$VM_UUID" --uuid-only --yes -o json --error-format json
zsvirt --context lab wait instance "$VM_UUID" --uuid-only --for Running -o json --error-format json
```

启动成功表示 API 操作完成。独立的等待命令确认观察到的 VM 管理面状态。来宾就绪需要单独证实。若响应丢失或等待超时，先用同一 context 和 UUID 读回，再决定是否重试。诊断会指明提交、任务或资源阶段。临时测试应使用已授权的管理入口恢复初态，读回后清理。

## 关机、重启、暂停和恢复

这些操作同样按 UUID 选择目标，先预览后确认。联网需要对应的 SDK 生命周期回执接口。

| 命令 | 初始状态 | 预期读回状态 |
| --- | --- | --- |
| `instance stop` | Running | Stopped |
| `instance restart` | Running | Running |
| `instance pause` | Running | Paused |
| `instance resume` | Paused | Running |

关机请求优雅关机，默认 `--stop-ha=true`。操作后检查 HA 策略和实际状态。重启要先确认 API 任务完成，再读回 Running。仅观察到 Running 无法证明重启发生。

```sh
zsvirt --context lab instance stop "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab instance stop "$VM_UUID" --uuid-only --yes -o json --error-format json
zsvirt --context lab wait instance "$VM_UUID" --uuid-only --for Stopped -o json --error-format json
```

## 创建和删除单台 VM

`create`、`delete` 和 `expunge` 的 `--dry-run` 可以放在子命令前或后。这三个分组也接受旧脚本里的 `-v` 或 `--verbose`，仍按所选格式输出。

`create instance` 接受新 VM UUID、一个镜像和一个或多个原生端口组。镜像、计算规格和端口组可用精确名称或 UUID 选择。使用 `--instance-offering` 选择计算规格，也可以同时指定 `--cpu` 和 `--memory`。同时提供计算规格和显式参数时，服务端使用规格的 CPU 和内存。用 `--default-port-group` 从指定的端口组中选择默认端口组。指定多个端口组且省略默认参数时，使用第一个。所选 context 需要这些资源及父 vSwitch 的查询权限，以及创建 VM 的权限。预览会完成这些只读检查，并检查新 UUID 是否已使用。默认策略为 `InstantStart`。使用 `CreateStopped` 可先创建关机状态的 VM。若创建超时，保留同一 UUID 用于读回。

```sh
zsvirt --context lab create --dry-run instance example-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID" --strategy CreateStopped
zsvirt --context lab create instance example-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID" --strategy CreateStopped --yes
zsvirt --context lab wait instance "$VM_UUID" --uuid-only --for Stopped
zsvirt --context lab update instance "$VM_UUID" --uuid-only --description 'Example VM' --dry-run
```

脚本可加 `--uuid-only -o json`，并提供新资源 UUID、各资源的精确 UUID、显式创建策略，以及 `--dry-run` 或 `--yes`。返回 JSON 的 `operation` 为 `create`，`items` 只有一项。预览返回 UUID 和 `skipped`。创建并读回成功后返回 `succeeded` 和 VM 清单。`--l3-network` 和 `--default-l3-network` 支持普通 L3 与原生端口组。选择普通 L3 时，CLI 会核对 Zone 和底层 L2 的集群挂接，创建后读回新 VM 的网卡。

```sh
zsvirt --context lab create instance example-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --l3-network "$PORT_GROUP_UUID" --strategy CreateStopped --uuid-only --dry-run -o json --error-format json
```

用 `--zone`、`--cluster`、`--host` 和 `--primary-storage` 的精确名称或 UUID 限定放置位置。指定宿主机时，可从该宿主机确定集群。指定的资源须位于同一 Zone，根盘主存储和端口组的 vSwitch 须挂接到选定集群。宿主机和主存储须已启用并连接。创建后会读回 VM 和根盘来核对放置。遇到重名时请提供精确 UUID。

用 `--no-network` 配合 `--primary-storage` 以及 `--cluster` 或 `--host` 创建无网卡 VM。该模式与 `--port-group` 互斥。

```sh
zsvirt --context lab create instance isolated-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab create instance isolated-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --yes
zsvirt --context lab create instance placed-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID,$SECOND_PORT_GROUP_UUID" --default-port-group "$SECOND_PORT_GROUP_UUID" --zone "$ZONE_UUID" --host "$HOST_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
```

用 `--root-disk-size` 或 `--root-disk-offering` 配置根盘。以 ISO 创建时至少指定一项，同时指定时以根盘规格为准。使用根卷模板时，根盘容量至少等于模板容量。用 `--data-disk-size` 和 `--data-disk-offering` 增加数据盘。两种参数均可重复指定或使用逗号分隔的列表，每一项对应一块盘，重复规格也会创建多块盘。

内存和磁盘容量支持整数字节和整数二进制单位。预览显示实际采用的容量。创建后会读回指定的规格，并核对所请求磁盘的归属、容量和所选规格。结果未确认时，先查询同一个 VM UUID 再决定是否重试。

```sh
zsvirt --context lab create instance sized-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --cpu 2 --memory 2GiB --root-disk-size 20GiB --data-disk-size 10GiB,12GiB --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
```

用 `--data-disk-template` 在部署根盘镜像的同时，从模板创建已有数据的数据盘。每个模板须为已启用且 Ready 的 `DataVolumeTemplate`，并有 Ready 的备份存储副本。可重复指定参数或提供逗号分隔列表。创建后会核对新盘的容量和来源模板 UUID。YAML 或 JSON 文件中使用 `dataDiskTemplates` 指定相同输入。

```sh
zsvirt --context lab create instance templated-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --data-disk-template "$DATA_TEMPLATE_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab get disks --vm "$VM_UUID" --fields uuid,rootImageUuid,sizeBytes -o json
```

用 `-f` 读取单个 YAML 或 JSON 规格。支持平铺字段，也支持含 `metadata` 和 `spec` 的 `Instance` 文档。显式命令行参数及位置参数中的名称覆盖文件值。用 `l3Networks` 和 `defaultL3Network` 选择普通 L3 或原生端口组。`portGroups` 和 `defaultPortGroup` 选择原生端口组。用名称预览时可看到解析后的 UUID。

使用以下 `vm.yaml` 前替换 UUID 占位符。文件和命令均省略资源 UUID 时，每次执行会生成新的 UUID。用 `metadata.uuid`、`resourceUuid` 或 `--resource-uuid` 可让预览、创建和读回使用同一标识。

```yaml
kind: Instance
apiVersion: v1
metadata:
  name: example-vm
  uuid: "VM_UUID"
spec:
  image: "IMAGE_UUID"
  cpuNum: 2
  memorySize: 2GiB
  noNetwork: true
  cluster: "CLUSTER_UUID"
  primaryStorage: "PRIMARY_STORAGE_UUID"
  strategy: CreateStopped
```

```sh
zsvirt --context lab create instance -f vm.yaml --dry-run
zsvirt --context lab create instance -f vm.yaml --yes
```

文件可用 `tagUuids`、`systemTags` 和 `userTags` 指定 VM 标签。`rootVolumeSystemTags` 和 `dataVolumeSystemTags` 分别应用于根盘和请求的每块数据盘。

`update instance` 和 `instance update` 接受 `--name`、`--description`、`--cpu`、`--memory`、`--reserved-memory`、`--platform` 和 `--guest-os-type`。显式传入空描述可清除描述。内存支持整数字节和整数二进制单位，用 `--reserved-memory 0` 清除预留。预留内存不能超过调整后的总内存。

关机状态可以增加或减少 CPU 和内存。运行中只能扩容，服务端要求相应的 CPU 或内存热插拔已启用。预览会核对当前资源并显示请求规格。任务完成后，CLI 按原 VM UUID 读回并逐项验证所请求的属性。

```sh
zsvirt --context lab update instance "$VM_UUID" --uuid-only --cpu 4 --memory 4GiB --reserved-memory 256MiB --dry-run
zsvirt --context lab instance update "$VM_UUID" --uuid-only --cpu 4 --memory 4GiB --reserved-memory 256MiB --yes -o json --error-format json
zsvirt --context lab describe instance "$VM_UUID" --uuid-only -o json
```

选择与 VM 已安装系统和虚拟硬件匹配的平台和来宾系统类型。

```sh
zsvirt --context lab update instance "$VM_UUID" --uuid-only --platform Linux --guest-os-type 'Linux (64-bit)' --dry-run
```

用 `--default-port-group` 和 `--vswitch` 指定精确 UUID，选择已挂接到该 VM 的默认端口组。CLI 在更新前后都核对父交换机、底层 L2 网络及 VM 网卡绑定。

使用 `--default-l3-network` 的脚本可以按唯一名称或 UUID 选择已挂接的普通 L3 或原生端口组。CLI 核对对应的 VM 网卡和底层 L2，并检查普通 L3 的 Zone 或端口组的父 vSwitch。启用 `--uuid-only` 时使用 UUID。

启动或关闭 VM 时，使用 `instance start` 或 `instance stop`，再用 `wait instance` 读回目标状态。参考 CLI 的 `update instance --state` 直接修改管理状态记录。

```sh
zsvirt --context lab update instance "$VM_UUID" --uuid-only --default-port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab update instance "$VM_UUID" --default-l3-network "$PORT_GROUP_UUID" --dry-run
```

`delete instance` 要求 VM 已关机。服务端策略决定 VM 进入 `Destroyed` 还是立即移除。仍处于 `Destroyed` 的 VM 可用 `instance recover` 恢复，命令会读回 `Stopped` 并核对已知的原根卷 UUID。`expunge instance` 永久移除已删除的 VM，并按原 UUID 确认查询不再返回该 VM。三个命令提交前都会复核 VM 状态及已知的根卷。确认前预览并核对保留要求。

给 `delete instance` 或 `expunge instance` 指定 `--interval`，可在 API 任务结束后继续按精确 VM UUID 轮询。提交、任务及读回共用原 `--request-timeout`。读回超时会返回结果未知，应先按原 UUID 查询再决定是否重试。

## 克隆或迁移 VM

`instance clone` 在所选 context 创建一台 VM，要求新名称尚未被使用。服务端分配克隆 UUID。`--full` 包含数据盘，`--strategy CreateStopped` 让克隆保持关机，默认策略会启动克隆。结果未知时，先在同一 context 按克隆名称精确查询，再决定是否重试。

默认克隆后，服务端可能保留源根盘快照。全量克隆后，服务端可能保留源 VM 的快照组。删除这些快照前，请核对源卷或源 VM 的 UUID 和保留要求。

宿主机迁移核对服务端候选，并读回运行中 VM 所在的宿主机。根盘位于 `LocalStorage` 的 VM 必须运行 Linux，只挂载根盘，且没有挂载 ISO。预览和执行都会检查这些条件。

存储迁移默认包含数据卷和快照。提交前，CLI 会复核所选 VM、目标的候选资格、挂载卷及纳入迁移的快照。读回会检查卷 UUID、目标存储和纳入迁移的快照位置。`--with-snapshots=false` 可能丢弃既有快照。关机 VM 迁移到本地存储时可指定目标宿主机，CLI 会核对卷的本地存储绑定。对于关机 VM 的共享存储迁移，宿主机参数用于选择操作候选，VM 仍保持关机。

```sh
zsvirt --context lab instance clone "$VM_UUID" --uuid-only --name example-clone --strategy CreateStopped --full --dry-run
zsvirt --context lab instance migrate "$VM_UUID" --uuid-only --host "$HOST_UUID" --dry-run -o table --fields sourceUuid,destinationHostUuid,operationStatus
zsvirt --context lab instance migrate-storage "$VM_UUID" --uuid-only --primary-storage "$STORAGE_UUID" --with-data-volumes=true --with-snapshots=true --dry-run
```

核对结果后用 `--yes` 提交。结果未知时先独立查询 VM 和磁盘。来宾数据需要单独验收。

## 管理 Zone 和 Cluster

在现有 Zone 中创建 Cluster。更新或删除 Cluster 时可提供精确 Zone UUID，锁定其父资源。使用 `--default` 前先核对原默认 Zone。CLI 在提交前复核当前默认 Zone，变更后确认所选 Zone 是唯一默认项。Permissive 删除提交前复核宿主机、VM、存储和网络依赖。核对每步预览后用 `--yes` 执行。

```sh
zsvirt --context lab create zone example-zone --resource-uuid "$ZONE_UUID" --dry-run
zsvirt --context lab create cluster example-cluster --zone "$ZONE_UUID" --resource-uuid "$CLUSTER_UUID" --hypervisor KVM --dry-run
zsvirt --context lab update zone "$ZONE_UUID" --default --dry-run
zsvirt --context lab update cluster "$CLUSTER_UUID" --zone "$ZONE_UUID" --description 'Example cluster' --dry-run
zsvirt --context lab delete cluster "$CLUSTER_UUID" --zone "$ZONE_UUID" --dry-run
zsvirt --context lab delete zone "$ZONE_UUID" --dry-run
```

## 添加、更新或删除 KVM 宿主机

```sh
zsvirt host add-kvm example-host --cluster "$CLUSTER_UUID" --management-ip "$HOST_ADDRESS" --password-file "$SSH_PASSWORD_FILE" --resource-uuid "$HOST_UUID" --uuid-only --dry-run
zsvirt host add-kvm example-host --cluster "$CLUSTER_UUID" --management-ip "$HOST_ADDRESS" --password-stdin --resource-uuid "$HOST_UUID" --uuid-only --dry-run --fields uuid,clusterUuid,operationStatus
zsvirt get hosts -q "uuid=$HOST_UUID" --fields uuid,clusterUuid,zoneUuid,state,status -o json
zsvirt update host "$HOST_UUID" --cluster "$CLUSTER_UUID" --description "Example KVM host" --uuid-only --dry-run
zsvirt delete host "$HOST_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
```

将宿主机添加到 KVM 集群。管理地址支持 IPv4 或主机名，SSH 口令从文件或 stdin 读取。使用 `--password-stdin` 写入时需要 `--yes`。核对宿主机和集群 UUID 后，将 `--dry-run` 换成 `--yes` 确认。更新也支持修改名称和管理地址。删除提交前复核宿主机所属集群及 Zone，并检查 VM 和本地存储引用。删除完成后，确认宿主机已移除且集群保留。操作结果省略 SSH 凭据和管理地址。

## 管理原生 vSwitch

在现有 Zone 中创建 vSwitch，可选择 LinuxBridge、OvsDpdk 或 MacVlan。标准交换机使用 `--distributed=false`。指定物理接口时需同时提供对应的 uplink bonding 系统标签。VLAN 由端口组设置。

使用 `--physical-interface` 时同时传入一个 `--system-tag uplink::bonding::<mode>::<hash-policy>`。`active-backup` 的有效哈希策略为 `null`，`802.3ad` 支持 `layer2`、`layer2+3` 和 `layer3+4`。`--user-tag` 指定标签文本，`--tag` 指定已有标签模板 UUID。预览显示预定的 vSwitch UUID、标签数量以及生效的绑定参数。提交后 CLI 按新 vSwitch UUID 核对请求中的标签绑定。结果未知时，先查询同一 vSwitch 和标签再决定是否重试。

`describe vswitch` 接受精确 UUID，同时核对原生 vSwitch 和通用 L2 记录。详情显示端口组所用的底层 L2，以及底层 L2 与 vSwitch 的集群列表是否一致。uplink 状态为 `configured` 时显示已保存的 bonding 模式与哈希策略。`unconfigured` 表示没有接口和 bonding 标签，`missing` 表示有接口但查不到对应标签，`restricted` 表示当前身份没有标签读取权限。用 `get user-tags --resource` 按同一 UUID 查用户标签和标签模板绑定。

选择同一 Zone 的集群。服务端会将绑定同步到底层 L2 端口组，CLI 读回两层记录。在目标集群中仍有 VM 网卡或主机内核接口使用端口组时，CLI 会拒绝解绑。删除前还会检查剩余主机和端口组。核对预览后用 `--yes` 确认执行。

```sh
zsvirt --context lab create vswitch example-switch --zone "$ZONE_UUID" --resource-uuid "$VSWITCH_UUID" --dry-run
zsvirt --context lab create vswitch example-switch --zone "$ZONE_UUID" --resource-uuid "$VSWITCH_UUID" --physical-interface example-bond --system-tag uplink::bonding::802.3ad::layer2+3 --user-tag example-owner --dry-run -o json
zsvirt --context lab describe vswitch "$VSWITCH_UUID" -o json
zsvirt --context lab get user-tags --resource "$VSWITCH_UUID" --all-pages -o json
zsvirt --context lab update vswitch "$VSWITCH_UUID" --description 'Example switch' --dry-run
zsvirt --context lab vswitch attach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab vswitch detach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab vswitch detach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run --fields clusterUuid,attachedClusterUuids,operationStatus
zsvirt --context lab delete vswitch "$VSWITCH_UUID" --dry-run
```

集群绑定命令支持用 `--fields` 选择表格列。`attachedClusterUuids` 在预览时显示当前绑定，变更后显示读回确认的绑定。

已有 L2 脚本可以用 `update l2-network`、`delete l2-network`、`l2-network attach-cluster` 和 `l2-network detach-cluster` 操作原生 vSwitch。使用名称时，名称须在 L2 清单中唯一。CLI 核对原生 vSwitch 与同 UUID 的 L2 记录，沿用 vSwitch 命令的归属检查、确认和读回。

```sh
zsvirt --context lab update l2-network "$VSWITCH_UUID" --description 'Example switch' --dry-run
zsvirt --context lab l2-network attach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab l2-network detach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab delete l2-network "$VSWITCH_UUID" --dry-run
```

## 管理独立 L2 VLAN

`create l2-network` 用于服务端已注册 `L2VlanNetwork` 的部署，要求指定 Zone、物理接口和 1 至 4094 的 VLAN。命令支持用户标签、标签模板和系统标签。服务端的这个接口缺少 `--isolated` 和 `--pvlan` 对应的字段。原生 vSwitch 下的 VLAN 用 `create port-group` 创建。

`update l2-network` 和 `delete l2-network` 可以按 UUID 或唯一 L2 名称选择独立 VLAN。CLI 核对通用 L2 与 VLAN 专用清单。删除要求 VLAN 已脱离集群和宿主机，且没有 L3 或主机内核接口依赖。下列创建预览使用未占用的 `NEW_L2_UUID`，更新和删除预览使用已有的 `VLAN_L2_UUID`。

`l2-network attach-cluster` 和 `l2-network detach-cluster` 接受 VLAN 和集群的 UUID 或唯一名称；两者必须属于同一个 Zone。省略 `--l2-provider-type` 时由服务端选择，可显式指定 `LinuxBridge`。解绑前会检查目标集群中使用该 VLAN 的 VM 网卡和主机内核接口，因为解绑会触发服务端级联。CLI 读回两个 L2 视图和集群，确认仅目标集群的关系发生变化。已有所需关系时返回 `skipped`。结果未知时先查询原 VLAN UUID 及集群关系。

```sh
zsvirt --context lab create l2-network example-vlan --zone "$ZONE_UUID" --physical-interface example-uplink --vlan 120 --resource-uuid "$NEW_L2_UUID" --dry-run
zsvirt --context lab update l2-network "$VLAN_L2_UUID" --description 'Example VLAN' --dry-run
zsvirt --context lab l2-network attach-cluster "$VLAN_L2_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
zsvirt --context lab l2-network detach-cluster "$VLAN_L2_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run --fields vlan,clusterUuid,attachedClusterUuids,operationStatus
zsvirt --context lab delete l2-network "$VLAN_L2_UUID" --dry-run
```

## 创建、更新和删除原生端口组

通过 `--vswitch` 锁定父资源。创建时可以指定 VLAN 和 ACCESS 或 TRUNK 模式，也可以通过 `--l2-network` 按 UUID 或唯一名称复用原生底层 L2。底层网络须属于所选 vSwitch。复用时 CLI 读取底层 L2 的 VLAN、模式和范围，显式 VLAN 参数须与其一致。脚本需要跨重试保留预定标识时使用 `--resource-uuid`。读回会核对端口组及其同一 vSwitch 下的底层 L2 网络。修改元数据保留现有网络关系和 VLAN。删除使用服务端 permissive 模式，先检查 VM 网卡、主机内核接口和 VIP 占用。底层 L2 网络由服务端依据其关联决定保留或移除。

创建时用 `--tag`、`--user-tag` 或 `--system-tag` 给新端口组设置标签。预览显示新端口组 UUID 和请求的标签数量。CLI 按该 UUID 核对用户标签与标签模板绑定。系统标签可能在创建过程中被服务端消费。提交后若标签读回失败，先按同一 UUID 查询端口组和标签，再决定是否重试。

`--system` 选择 `System` 分类。创建系统端口组时需要 `--l2-network`，因为服务端按指定的 L2 网络同步已挂接宿主机的管理服务。要将系统端口组改为普通端口组，请同时传入 `--system=false` 和 `--category Private` 或 `--category Public`。CLI 读回确认这两个字段。用 `describe port-group` 查询当前分类。

```sh
zsvirt --context lab create port-group example-group --vswitch "$VSWITCH_UUID" --resource-uuid "$PORT_GROUP_UUID" --vlan 120 --dry-run
zsvirt --context lab create port-group example-reuse-l2 --vswitch "$VSWITCH_UUID" --l2-network "$L2_NETWORK_UUID" --resource-uuid "$PORT_GROUP_UUID" --dry-run -o json
zsvirt --context lab create port-group example-group --vswitch "$VSWITCH_UUID" --resource-uuid "$PORT_GROUP_UUID" --vlan 120 --user-tag example-label --dry-run -o json
zsvirt --context lab create port-group example-system --vswitch "$VSWITCH_UUID" --l2-network "$L2_NETWORK_UUID" --system --dry-run
zsvirt --context lab update port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --description 'Example port group' --dry-run
zsvirt --context lab update port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --system=false --category Public --dry-run --fields system,category,operationStatus
zsvirt --context lab delete port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
```

迁移脚本可直接使用 `create l3-network`、`update l3-network` 和 `delete l3-network` 操作原生端口组。创建需要 `--l2-network`，可指定原生底层 L2 的 UUID 或唯一 L2 名称。选中原生底层 L2 时，省略 `--type` 会推导为 `portGroup`。更新和删除接受端口组 UUID 或唯一 L3 名称。CLI 核对端口组、底层 L2 和父交换机之间的关联。可用 `--vswitch` 校验预期的父交换机 UUID。删除沿用原生命令的占用检查。

```sh
zsvirt --context lab create l3-network example-reuse-l2 --l2-network "$L2_NETWORK_UUID" --type portGroup --dry-run
zsvirt --context lab update l3-network "$PORT_GROUP_UUID" --description 'Example port group' --dry-run
zsvirt --context lab delete l3-network "$PORT_GROUP_UUID" --dry-run
```

## 管理普通 L3 网络

用同一组旧命令管理 `L3BasicNetwork`。创建时用 `--l2-network` 选择已存在的独立 VLAN 或无 VLAN L2，CLI 核对类型注册并从 L2 读回 Zone。`--type=L3BasicNetwork` 可显式锁定类型，省略时按底层 L2 类型推导。`--vswitch` 和 VLAN 参数用于原生端口组。普通 L3 支持 `--ip-version`、`--enable-ipam`、分类和标签。

更新和删除接受 UUID 或唯一 L3 名称，核对底层 L2 和 Zone。删除前检查系统分类、VM 网卡、VIP 和主机内核接口。结果未知时，用原 UUID 和底层 L2 关系读回，再决定是否重试。

```sh
zsvirt --context lab create l3-network example-basic --l2-network "$VLAN_L2_UUID" --type L3BasicNetwork --resource-uuid "$NEW_L3_UUID" --dry-run
zsvirt --context lab update l3-network "$BASIC_L3_UUID" --description 'Example basic L3' --dry-run
zsvirt --context lab delete l3-network "$BASIC_L3_UUID" --dry-run
```

## 修改普通 L3 的 DNS、路由和 IP 段

`l3-network add-dns`、`remove-dns`、`add-host-route`、`remove-host-route` 和 `add-ip-range` 可按普通 L3 的 UUID 或唯一名称选择目标。DNS 支持 IPv4 与 IPv6，主机路由使用 IPv4 前缀和下一跳。IP 段支持 IPv4 或 IPv6 区间与 CIDR，标签应用于所属 L3。CLI 核对底层 L2 和 Zone。出现未知结果时，按相同 L3 UUID 读回对应配置。

`delete ip-range` 接受 IP 段 UUID 或唯一名称。可用 `--l3-network` 将范围限定到特定 L3；省略时从匹配的段读回其所属网络。遇到重名时，可指定所属 L3 或精确段 UUID。删除会检查已分配地址，并核对段已移除且所属网络仍可查询。

```sh
zsvirt --context lab l3-network add-dns "$BASIC_L3_UUID" --dns 2001:db8::53 --dry-run
zsvirt --context lab l3-network add-host-route "$BASIC_L3_UUID" --prefix 198.51.100.0/24 --nexthop 192.0.2.1 --dry-run
zsvirt --context lab l3-network add-ip-range "$BASIC_L3_UUID" --name example-range --cidr 192.0.2.0/24 --dry-run
zsvirt --context lab delete ip-range "$RANGE_UUID" --l3-network "$BASIC_L3_UUID" --dry-run
```

## 修改端口组的 DNS、路由和 IP 段

用 `port-group` 命令变更时，传入精确端口组和父 vSwitch UUID。DNS 接受 IPv4 和 IPv6 地址。主机路由使用 IPv4 前缀和下一跳。通过 `describe port-group` 读回 DNS 和路由。更换已有前缀的下一跳时，先移除该前缀，再添加新路由。

已有脚本可以用 `l3-network add-dns`、`remove-dns`、`add-host-route`、`remove-host-route` 和 `add-ip-range` 按精确 UUID 或唯一 L3 名称选择原生端口组。CLI 会核对父 vSwitch 及底层 L2。脚本已有父 vSwitch UUID 时，可用 `--vswitch` 将操作限定在该交换机。

DNS、路由、IP 段和端口组元数据变更可以用 `--fields` 选择表格列。`operationStatus` 表示操作结果。IP 段的 `uuid` 标识该段，`portGroupUuid` 标识所属端口组。IPv4 CIDR 拆段后，每个已核对的 IP 段单独占一行。预览显示请求范围和已在本地分配的 UUID。

添加 IPv4 段时，可使用 CIDR，或显式指定起止地址和子网掩码。显式添加普通 IP 段时，网关须位于同一子网且在分配区间之外。网关将 IPv4 CIDR 分成两段时，服务端分配两个 UUID，CLI 会分别读回。

添加 IPv6 段时，通过 `--address-mode` 选择 `Stateful-DHCP`、`Stateless-DHCP` 或 `SLAAC`。有状态 DHCP 支持 8 至 126 位前缀，无状态 DHCP 和 SLAAC 要求 `/64`。CIDR 已包含前缀长度，普通段的网关由服务端推导。显式 IPv6 区间使用 `--start-ip`、`--end-ip`、`--gateway` 和 `--prefix-len`，类型为 `Normal`。CLI 读回父资源、地址模式、前缀和区间。结果未知时，先按 IP 段名称和所属端口组查询，再决定是否重试。删除前检查已分配地址，完成后确认原 IP 段已移除且父资源仍可查询。

```sh
zsvirt --context lab describe port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" -o json
zsvirt --context lab port-group add-dns "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dns 2001:db8::53 --dry-run
zsvirt --context lab port-group add-dns "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dns 2001:db8::53 --dry-run --fields dns,uuid,operationStatus
zsvirt --context lab port-group add-host-route "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --prefix 198.51.100.0/24 --nexthop 192.0.2.1 --dry-run
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-range --cidr 192.0.2.0/24 --gateway 192.0.2.100 --dry-run
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-range --cidr 192.0.2.0/24 --gateway 192.0.2.100 --dry-run --fields portGroupUuid,networkCidr,rangeCount,operationStatus
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-ipv6 --cidr 2001:db8::/64 --address-mode SLAAC --dry-run
zsvirt --context lab get ip-ranges example-range -q "l3NetworkUuid=$PORT_GROUP_UUID" -o json
zsvirt --context lab delete ip-range "$RANGE_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab l3-network --dry-run add-dns "$PORT_GROUP_UUID" --dns 2001:db8::53
zsvirt --context lab l3-network remove-host-route "$PORT_GROUP_UUID" --prefix 198.51.100.0/24 --dry-run
zsvirt --context lab l3-network add-ip-range "$PORT_GROUP_UUID" --name example-range --cidr 192.0.2.0/24 --dry-run
```

`port-group add-ip-range` 的 IPv4 和 IPv6 路径都支持 `--tag`、`--user-tag` 和 `--system-tag`。服务端把标签写到父端口组。预览显示 `tagTargetUuid` 和 `tagCount`。创建后 CLI 按该 UUID 核对普通用户标签和标签模板绑定。系统标签可能在创建过程中被服务端消费。结果未知时，先查询 IP 段和父端口组的标签，再决定是否重试。

```sh
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-range --cidr 192.0.2.0/24 --user-tag example-label --dry-run -o json
zsvirt --context lab get user-tags --resource "$PORT_GROUP_UUID" --fields resourceUuid,tag,tagPatternUuid -o json
```

## 添加和移除原生端口组绑定

指定 VM、端口组及所属 vSwitch 的 UUID。添加前核对端口组、交换机和该 VM 在端口组上的既有 NIC。移除前核对精确 NIC、VM、端口组和交换机关系。添加成功会返回 NIC UUID 和完整绑定。移除成功会确认原 NIC UUID 查不到。仅对获准的资源执行。

挂载时可用 `--static-ip` 指定 IPv4 或 IPv6 地址，用 `--driver-type` 指定平台支持的驱动，用 `--mac` 指定单播 MAC 地址。预览会显示请求值，提交后 CLI 从网卡清单读回核对。读回确认的是管理面配置。来宾连通性需单独验证。

```sh
zsvirt --context lab instance attach-port-group "$VM_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab instance attach-port-group "$VM_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --static-ip 192.0.2.11 --driver-type virtio --mac 02:00:00:00:00:11 --dry-run
zsvirt --context lab instance detach-port-group "$VM_UUID" --nic "$NIC_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab instance detach-port-group "$VM_UUID" --nic "$NIC_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run --fields nicUuid,l2NetworkUuid,bindingStatus,operationStatus
```

用 `--fields` 选择表格中的绑定身份和操作状态。挂载前 `nicUuid` 为空。移除前 `bindingStatus` 显示已核对的绑定状态。移除并读回确认后，仍可显示已移除的网卡和原底层 L2 UUID。挂载还可选 `requestedStaticIp`、`requestedDriverType` 和 `requestedMac` 列。

确认变更后可用 `--yes` 执行。结果未知时先按原身份读回，再决定是否重试。

脚本可用 `--uuid-only -o json`，同时指定 `--dry-run` 或 `--yes`。预览核对 UUID 后返回 `status: skipped`。变更读回通过后返回 `status: succeeded` 和网卡 `uuid`。`attach-nic` 的 `targetUuid` 是 VM，`detach-nic` 的 `targetUuid` 是网卡。提交或读回失败时，先检查退出码，再按可用的绑定身份核查后决定是否重试。

```sh
zsvirt --context lab instance attach-port-group "$VM_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --uuid-only --dry-run -o json --error-format json
zsvirt --context lab instance detach-port-group "$VM_UUID" --nic "$NIC_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --uuid-only --dry-run -o json --error-format json
```

`instance attach-l3` 和 `instance detach-l3` 可通过 `--l3-network` 按唯一名称或 UUID 选择普通 L3 或原生端口组。挂接普通 L3 时，底层 L2 必须处于 VM 的 Zone 并挂接到其集群。端口组路径会核对父 vSwitch 和底层 L2。按网络解绑要求该 VM 只有一张网卡匹配，也可用 `--nic` 指定精确 UUID。启用 `--uuid-only` 时，挂接需要 VM 和 L3 UUID。解绑需要 VM 和网卡 UUID，可从绑定推导 L3。两种操作的精确 JSON 回执与原生命令相同。结果中的已核对普通 L3 绑定包含 `l3NetworkUuid` 和 `l2NetworkUuid`。

```sh
zsvirt --context lab instance attach-l3 "$VM_UUID" --l3-network "$PORT_GROUP_UUID" --dry-run
zsvirt --context lab instance detach-l3 "$VM_UUID" --l3-network "$PORT_GROUP_UUID" --dry-run
zsvirt --context lab instance attach-l3 "$VM_UUID" --l3-network "$BASIC_L3_UUID" --dry-run
zsvirt --context lab update instance "$VM_UUID" --default-l3-network "$BASIC_L3_UUID" --dry-run
zsvirt --context lab instance detach-l3 "$VM_UUID" --nic "$NIC_UUID" --uuid-only --dry-run -o json --error-format json
```

## 管理安全组和规则

根据当前资源状态预览每步写操作。核对后使用 `--yes` 写入，再将读回的 UUID 用于后续步骤。L3 必须提供 SecurityGroup 网络服务。网卡使用精确 UUID。解绑网络前先移除网卡成员。CLI 会保留系统默认规则，并在删除安全组前检查其他组的引用。查询规则时，`--security-group` 接受安全组名称或 UUID。重名时使用精确 UUID。

`attach-l3` 和 `detach-l3` 可用 `--l3-network` 按唯一名称或 UUID 选择普通 L3 或原生端口组。普通 L3 会核对底层 L2 和 Zone。TCP 和 UDP 规则需要同时提供目标端口区间的两端。IPv6 规则使用 `--ip-version 6`。单条规则可选择 CIDR 或远端安全组。删除规则时传入精确规则 UUID。

用 `--fields` 选择表格中的成员关系、规则参数和 `operationStatus`。`member` 在预览时显示当前成员关系，在变更后显示读回确认的关系。规则操作用 `securityGroupUuid` 标识所属安全组。新增规则后，CLI 从操作回执识别规则 UUID，再按该 UUID 独立读回。结果未知时，先核对所属安全组的规则，再决定是否重试。

```sh
zsvirt --context lab create security-group example-group --resource-uuid "$SECURITY_GROUP_UUID" --dry-run
zsvirt --context lab security-group attach-port-group "$SECURITY_GROUP_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab security-group attach-l3 "$SECURITY_GROUP_UUID" --l3-network "$BASIC_L3_UUID" --dry-run --fields l3NetworkUuid,l2NetworkUuid,zoneUuid,operationStatus
zsvirt --context lab security-group add-rule "$SECURITY_GROUP_UUID" --type Ingress --protocol TCP --start-port 443 --end-port 443 --cidr 192.0.2.0/24 --dry-run
zsvirt --context lab security-group add-nic "$SECURITY_GROUP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab security-group add-nic "$SECURITY_GROUP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields uuid,nicUuid,member,operationStatus
zsvirt --context lab security-group add-rule "$SECURITY_GROUP_UUID" --type Ingress --protocol TCP --start-port 443 --end-port 443 --dry-run --fields securityGroupUuid,ruleUuid,dstPortRange,operationStatus
zsvirt --context lab get security-group-rules --security-group "$SECURITY_GROUP_UUID" -o json
zsvirt --context lab security-group remove-nic "$SECURITY_GROUP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab security-group delete-rule "$RULE_UUID" --security-group "$SECURITY_GROUP_UUID" --dry-run
zsvirt --context lab security-group detach-port-group "$SECURITY_GROUP_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab security-group detach-l3 "$SECURITY_GROUP_UUID" --l3-network "$BASIC_L3_UUID" --dry-run
zsvirt --context lab delete security-group "$SECURITY_GROUP_UUID" --dry-run
```

## 分配 VIP 并绑定 EIP

用 `--l3-network` 为 VIP 选择公网普通 L3 或原生端口组，也可用 `--port-group` 指定原生端口组。需要从指定分配区间申请固定地址时，传入 `--required-ip` 和精确的 `--ip-range` UUID。CLI 核对区间属于所选 L3。EIP 绑定独立来宾网络上的候选网卡，且 VIP 与来宾地址须使用同一 IP 版本。网卡有多个地址时，可通过 `--used-ip` 指定分配记录 UUID。

绑定 EIP 时使用精确的网卡 UUID。解绑时，CLI 可以从所选 EIP 读回当前网卡及其所属 VM。用 `--nic` 或 `--vm` 可限定预期绑定。已解绑的 EIP 返回 `skipped`，提交前会复核绑定。清理时先解绑并删除 EIP，再删除 VIP。结果未知时，先在同一 context 下按原 UUID 查询再决定是否重试。实际流量需独立验证。

`update vip`、`update eip` 和 `update security-group` 用于修改名称或描述。脚本可沿用 `eips`、`pf`、`sg` 和 `lb` 分组别名。

表格中的 `nicUuid` 是所选网卡，`vmNicUuid` 是已观察到的绑定，`requestedGuestIp` 是绑定时选用的来宾地址。解绑确认后，已观察到的绑定为空。

```sh
zsvirt --context lab create vip example-vip --resource-uuid "$VIP_UUID" --port-group "$PUBLIC_PORT_GROUP_UUID" --vswitch "$PUBLIC_VSWITCH_UUID" --ip-version 4 --dry-run
zsvirt --context lab create vip example-vip --resource-uuid "$VIP_UUID" --l3-network "$PUBLIC_L3_UUID" --ip-range "$RANGE_UUID" --ip-version 4 --dry-run
zsvirt --context lab create eip example-eip --resource-uuid "$EIP_UUID" --vip "$VIP_UUID" --dry-run
zsvirt --context lab eip attach "$EIP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab eip attach "$EIP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields vipUuid,nicUuid,vmNicUuid,requestedGuestIp,operationStatus
zsvirt --context lab get eips -q "vipUuid=$VIP_UUID" -o json
zsvirt --context lab eip detach "$EIP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab eip detach "$EIP_UUID" --dry-run
zsvirt --context lab delete eip "$EIP_UUID" --dry-run
zsvirt --context lab delete vip "$VIP_UUID" --dry-run
```

## 转发 IPv4 端口

选用已启用的 IPv4 VIP，并选择独立来宾网络上的网卡。协议使用 TCP 或 UDP。VIP 与来宾端口区间的长度必须相同。可通过 `--allowed-cidr` 限制来源 IPv4 前缀。逐步预览并确认范围，再用 `--yes` 执行。删除规则前先解绑。解绑时省略 `--nic` 会使用规则当前的网卡，提交前会复核绑定。管理接口读回完成后，单独验证 TCP 或 UDP 流量。

挂解绑也支持用 `--fields` 选择 VIP、所选网卡、已观察到的网卡及端口映射。

```sh
zsvirt --context lab create port-forwarding example-forwarding --resource-uuid "$RULE_UUID" --vip "$IPV4_VIP_UUID" --protocol TCP --vip-port 8443 --private-port 443 --allowed-cidr 203.0.113.0/24 --dry-run
zsvirt --context lab port-forwarding attach "$RULE_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab get port-forwarding-rules -q "vipUuid=$IPV4_VIP_UUID" -o json
zsvirt --context lab port-forwarding detach "$RULE_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab port-forwarding detach "$RULE_UUID" --dry-run
zsvirt --context lab port-forwarding detach "$RULE_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields nicUuid,vmNicUuid,vipPortStart,privatePortStart,operationStatus
zsvirt --context lab delete port-forwarding "$RULE_UUID" --dry-run
```

## 创建负载均衡并管理监听器后端

按 UUID 选择一个已启用的 VIP。原生创建接口接受一个 VIP，可在分配 VIP 时选择地址族。监听器支持 TCP、UDP、HTTP 和 HTTPS。HTTPS 需要已存在的证书 UUID。使用 HTTP 健康检查时传入 URI。监听器参数覆盖原生证书、健康检查、ACL 和 TLS 策略。

网卡加入或移除的是监听器的默认服务器组。若监听器还没有服务器组，服务端会在加入第一张网卡时创建。写操作后，CLI 核对监听器、父负载均衡、网卡归属和服务器组。示例中单独创建的服务器组初始为空。删除监听器前先移除成员，再删除自定义组和父负载均衡。实际流量和健康状态需独立验证。

查询监听器和服务器组时，`--load-balancer` 接受父负载均衡的名称或 UUID。重名时使用精确 UUID。

后端网卡操作支持用 `--fields` 选择表格中的监听器、父负载均衡、网卡和成员状态 `member`。

```sh
zsvirt --context lab create load-balancer example-lb --resource-uuid "$LB_UUID" --vip "$VIP_UUID" --dry-run
zsvirt --context lab create load-balancer-listener example-listener --resource-uuid "$LISTENER_UUID" --load-balancer "$LB_UUID" --protocol HTTP --port 8080 --instance-port 80 --health-check-protocol HTTP --health-check-uri /health --dry-run
zsvirt --context lab create load-balancer-server-group example-group --resource-uuid "$GROUP_UUID" --load-balancer "$LB_UUID" --dry-run
zsvirt --context lab load-balancer add-nic "$LISTENER_UUID" --load-balancer "$LB_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab load-balancer add-nic "$LISTENER_UUID" --load-balancer "$LB_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields loadBalancerUuid,listenerUuid,nicUuid,member,operationStatus
zsvirt --context lab get load-balancer-listeners --load-balancer "$LB_UUID" -o json
zsvirt --context lab get load-balancer-server-groups --load-balancer "$LB_UUID" -o json
zsvirt --context lab load-balancer remove-nic "$LISTENER_UUID" --load-balancer "$LB_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab delete load-balancer-listener "$LISTENER_UUID" --load-balancer "$LB_UUID" --dry-run
zsvirt --context lab delete load-balancer-server-group "$GROUP_UUID" --load-balancer "$LB_UUID" --dry-run
zsvirt --context lab delete load-balancer "$LB_UUID" --dry-run
```

## 查看虚拟路由

先列出虚拟路由器及规格，再用路由器的 UUID 查询挂载的路由表。`describe virtual-router` 会逐条核对绑定归属，并按精确的表 UUID 读回详情。空的 `routeTables` 表示查询未返回可见的绑定。所需查询失败时，命令会报告错误。

用 `--route-table` 接受的表名或 UUID 限定路由条目。表名重复时使用精确 UUID。`destination` 和 `target` 来自管理清单。实际转发需单独验证流量。

```sh
zsvirt --context lab get virtual-routers --all-pages -o json
zsvirt --context lab describe virtual-router "$ROUTER_UUID" -o json --error-format json
zsvirt --context lab get vrouter-route-tables --all-pages -o json
zsvirt --context lab get vrouter-route-entries --route-table "$ROUTE_TABLE_UUID" --all-pages --fields uuid,routeTableUuid,destination,target,distance -o json
```

## 创建规格和更新卷元数据

```sh
zsvirt create disk-offering "$DISK_OFFERING" --size 20GiB --sort-key 10 --dry-run
zsvirt create instance-offering "$COMPUTE_OFFERING" --cpu 2 --memory 4GiB --reserved-memory 0 --yes
zsvirt create disk-offering --file "$OFFERING_SPEC" --yes
zsvirt update instance-offering "$COMPUTE_OFFERING" --description "General purpose" --yes
zsvirt update disk-offering "$DISK_OFFERING" --description "Data volume" --yes
zsvirt update volume "$VOLUME_UUID" --uuid-only --description "Application data" --yes
```

规格文件支持单个平铺 YAML 或 JSON 对象，也支持包含 `kind`、`metadata` 和 `spec` 的文档。磁盘规格使用 `DiskOffering` 和 `diskSize`，计算规格使用 `InstanceOffering`、`cpuNum`、`memorySize` 及可选的 `reservedMemorySize`。显式命令参数覆盖文件内容。容量支持整数字节和二进制单位。当前服务端会保存磁盘规格的自定义排序值。计算规格指定非零排序值会在提交前报错。更新卷元数据后会读回容量、主存储、磁盘规格和 VM 挂载关系。期间若出现或解除挂载，CLI 会报告结果未知。

## 导入和管理镜像副本

```sh
zsvirt create image --file "$IMAGE_SPEC" --image-storage "$IMAGE_STORAGE_UUID" --dry-run
zsvirt create image --file "$IMAGE_SPEC" --image-storage "$IMAGE_STORAGE_UUID" --yes
zsvirt get images --q "uuid=$IMAGE_UUID" --fields uuid,status,backupStorageStates -o json
zsvirt update image "$IMAGE_UUID" --uuid-only --description "Test image" --yes
zsvirt image sync "$IMAGE_UUID" --image-storage "$IMAGE_STORAGE_UUID" --uuid-only --dry-run -o table --fields imageStoreUuid,scope,operationStatus
zsvirt delete image "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt image recover "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt delete image "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt expunge image "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt image create-from-volume "$VOLUME_UUID" --name "Data template" --uuid-only --dry-run
zsvirt image create-from-snapshot "$SNAPSHOT_UUID" --name "Snapshot template" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
```

镜像文件支持包含 `name` 和 `url` 的平铺 YAML 或 JSON 对象，也支持包含 `metadata` 和 `spec` 的 `kind: Image` 文档。导入需要指定目标存储。私有源地址保存在本地文件。命令结果和 `backupStorageStates` 提供存储 UUID 与副本状态。删除操作选择 Ready 副本，恢复操作选择 Deleted 副本，永久清理移除 Deleted 副本。省略备份存储时会选中所有符合条件的副本。

同步作用于所选 ImageStore 的全部镜像元数据。省略 `--image-storage` 时，CLI 要求镜像只有一个已知副本。可用 `--image-storage` 显式选择存储，包括在该存储缺少镜像副本记录时。同步会跳过已有副本记录。若已有副本处于 Deleted，请用 `image recover`。提交前 CLI 会重新核对存储和所选副本状态。任务完成后，CLI 核对该镜像在所选存储上的 Ready 副本。

从卷或快照创建的镜像都是数据卷模板，源对象应为 Enabled 且 Ready。从卷创建时可以由服务端选择备份存储。从快照创建时至少指定一个备份存储。CLI 会读回新模板的 Ready 副本，并检查源卷的位置和挂载关系，以及快照的归属与快照树。

镜像同步、恢复、元数据更新和两种模板创建命令支持用 `--fields` 为 `-o table` 选列。同步时可选 `imageStoreUuid` 和 `scope`，查看受影响的存储和同步范围。创建模板时，`uuid` 是新镜像，`sourceUuid` 是源卷或快照。

## 创建、挂载、扩容和卸载数据卷

创建时指定新 UUID，并提供容量或磁盘规格 UUID。挂载和卸载使用同一 context 的精确 VM 和卷身份。这些命令适用于单挂载数据卷。扩容仅增大容量，支持字节数或 16GiB 等整数二进制单位。扩容后在来宾内确认块设备的新容量，并按需使用来宾操作系统的工具扩展分区或文件系统。

用 `describe volume` 查看准确的字节容量，并解析关联的 VM、主存储和云盘规格。

显式选择 LocalStorage 时，加上 `--host "$HOST_UUID"`。宿主机须已启用并连接，其集群须挂接到所选主存储。创建后，CLI 会核对卷实际落盘的主存储和宿主机。

按 `--uuid-only -o json` 创建时须指定 `--dry-run` 或 `--yes`，返回 `operation: create-volume`、`targetUuid` 和 `status`。CLI 确认数据卷未挂载并核对容量与放置后，返回 `uuid` 字段。若结果无法确认，先按传入的 UUID 查询，再决定是否重试。

用 `--tag` 指定已有的简单标签 UUID，用 `--user-tag` 指定标签文本，两者均可重复。所选 context 需要读取标签定义与卷标签绑定的权限。CLI 按新卷 UUID 核对两类绑定，并在请求期限内等待读回仍在应用的绑定。`--system-tag` 将创建选项传给服务端，部分选项会在创建时被消费。用 `--host` 和 `--primary-storage` 指定 LocalStorage 宿主机。

```sh
zsvirt --context lab create volume example-data --resource-uuid "$VOLUME_UUID" --size 8GiB --primary-storage "$STORAGE_UUID" --dry-run
zsvirt --context lab create volume example-data --resource-uuid "$VOLUME_UUID" --size 8GiB --uuid-only --dry-run -o json --error-format json
zsvirt --context lab create volume example-data --resource-uuid "$VOLUME_UUID" --size 8GiB --tag "$TAG_UUID" --user-tag example-owner --dry-run
zsvirt --context lab get user-tags --resource "$VOLUME_UUID" --all-pages -o json
zsvirt --context lab volume attach "$VOLUME_UUID" --instance "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab describe volume "$VOLUME_UUID" --uuid-only -o json
zsvirt --context lab volume resize "$VOLUME_UUID" --uuid-only --size 16GiB --dry-run -o table --fields uuid,sizeBytes,operationStatus
zsvirt --context lab volume detach "$VOLUME_UUID" --instance "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab instance attach-volume "$VM_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab instance detach-volume "$VM_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
```

核对目标后，用 `--yes` 确认。卸载会读回卷仍可查询且已解除 VM 绑定。超时或读回冲突时，使用相同 UUID 检查后再决定是否重试。

### 扩容关机 VM 的根盘

使用状态为 Ready 的根卷 UUID，可用 `--instance` 锁定预期的所属 VM。CLI 要求 VM 已关机，并核对 VM 清单中的根卷 UUID 与操作目标一致。申请增量至少为 4 MiB。服务端将总容量向上对齐到 4 MiB，预览以字节列出对齐后的容量。提交前，CLI 会再次核对 VM 状态、根卷归属和容量。已达到目标容量时跳过提交。任务结束后，CLI 核对实际容量，并从卷和 VM 两侧读回归属。启动 VM 后，在来宾内检查块设备的新容量。

```sh
zsvirt --context lab get disks --vm "$VM_UUID" --fields uuid,type,sizeBytes -o json
zsvirt --context lab volume resize "$ROOT_VOLUME_UUID" --instance "$VM_UUID" --uuid-only --size 24GiB --dry-run
zsvirt --context lab describe volume "$ROOT_VOLUME_UUID" --uuid-only -o json
```

### 删除或恢复数据卷

`delete volume` 要求数据卷已卸载，并遵循服务端删除策略。操作后读回 `Deleted` 记录或确认记录已移除。记录仍为 `Deleted` 时可以恢复。`volume recover` 按同一 UUID 读回 `Ready` 或 `NotInstantiated`。`expunge volume` 要求 `Deleted` 状态，永久清理后验证原 UUID 无法查询。

```sh
zsvirt --context lab delete volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab get volumes -q "uuid=$VOLUME_UUID" --fields uuid,status,vmInstanceUuid -o json
zsvirt --context lab volume recover "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab expunge volume "$VOLUME_UUID" --uuid-only --dry-run
```

## 添加和挂接存储

```sh
zsvirt primary-storage add-local example-local --zone "$ZONE_UUID" --url "$LOCAL_STORAGE_PATH" --dry-run
zsvirt primary-storage add-nfs example-nfs --zone "$ZONE_UUID" --url "$NFS_EXPORT" --resource-uuid "$PRIMARY_STORAGE_UUID" --dry-run
zsvirt primary-storage attach-cluster "$PRIMARY_STORAGE_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
zsvirt get primary-storages -q "uuid=$PRIMARY_STORAGE_UUID" --fields uuid,type,zoneUuid,attachedClusterUuids -o json
zsvirt update primary-storage "$PRIMARY_STORAGE_UUID" --description "Example NFS export" --uuid-only --dry-run
zsvirt primary-storage detach-cluster "$PRIMARY_STORAGE_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
zsvirt delete primary-storage "$PRIMARY_STORAGE_UUID" --uuid-only --dry-run
zsvirt backup-storage add-image-store example-images --hostname "$IMAGE_STORAGE_HOST" --url "$IMAGE_STORAGE_PATH" --password-file "$SSH_PASSWORD_FILE" --dry-run
zsvirt backup-storage attach-zone "$IMAGE_STORAGE_UUID" --zone "$ZONE_UUID" --uuid-only --dry-run
zsvirt get image-storages -q "uuid=$IMAGE_STORAGE_UUID" --fields uuid,type,attachedZoneUuids -o json
zsvirt update backup-storage "$IMAGE_STORAGE_UUID" --description "Example image store" --uuid-only --dry-run
zsvirt backup-storage detach-zone "$IMAGE_STORAGE_UUID" --zone "$ZONE_UUID" --uuid-only --dry-run
zsvirt delete backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --dry-run
```

本地主存储使用宿主机绝对路径。NFS 使用 `host:/export`。主存储和目标集群必须属于同一 Zone，备份存储直接挂接到 Zone。CLI 会读回变更后的绑定，并核对其他绑定保留。删除前先解除挂接，并清理依赖的数据。主存储检查卷和快照引用，备份存储检查镜像和卷备份引用。

新增、挂接、解除挂接和更新命令的表格输出支持 `--fields`。`operationStatus` 表示操作结果，`status` 表示存储清单状态。预览显示已知的请求值。确认变更后表格显示已核对的清单，挂接和解除挂接还可显示选中的集群或 Zone UUID。

```sh
zsvirt primary-storage attach-cluster "$PRIMARY_STORAGE_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run --fields uuid,clusterUuid,attachedClusterUuids,operationStatus
zsvirt backup-storage detach-zone "$IMAGE_STORAGE_UUID" --zone "$ZONE_UUID" --uuid-only --dry-run --fields uuid,zoneUuid,attachedZoneUuids,operationStatus
```

ImageStore 的 SSH 口令可通过 `--password-file` 或 `--password-stdin` 读取。使用 `--password-stdin` 写入时需要 `--yes`。已有镜像可通过 `--import-images` 导入。预览和执行结果均省略连接信息及存储路径。

## 备份与恢复卷或 VM

卷和 VM 备份均使用已启用且连接正常的镜像存储。创建两种备份前，确认源 VM 处于 Running 或 Paused。卷备份需要选择挂接在该 VM 上的非共享卷。VM 备份包含符合条件的根卷和数据卷。组 UUID 和每条卷备份 UUID 各自独立，创建结果会返回供读回和恢复使用的标识。脚本可以显式指定 `--resource-uuid`，让重试沿用相同身份。

从备份创建会分配新的 VM。用 `--l3-network` 选择普通 L3 或原生端口组，或用 `--port-group` 选择原生端口组。无网卡恢复使用 `--no-network`，并指定目标集群和根盘主存储 UUID。计算规格可通过模板选择，也可同时指定 `--cpu` 和 `--memory`。原位恢复会覆盖原 VM 磁盘，要求提供已停止的原 VM 的 UUID。CLI 会核对组成员和 Ready 的存储副本，恢复后读回 VM、卷和每个所选普通 L3 的网卡。无网卡模式会核对放置和空网卡列表。来宾数据需单独验证。

用 `--fields` 为备份和恢复的表格选列。VM 备份预览显示计划的备份组和源 VM。备份成功后，已核对的成员按备份 UUID 排序，每个成员一行。`groupUuid`、`uuid` 和 `volumeUuid` 分别标识备份组、成员和源卷。恢复命令为目标 VM 输出一行，`groupUuid` 标识源备份组。

删除卷备份会要求服务端保护备份链依赖。按组 UUID 执行 `delete vm-backup` 可清理所有成员，任务结束后 CLI 单独读回组和原有成员 UUID。`retained: true` 表示标记为 `Deleted` 的记录仍可查询。记录查不到表示管理面已移除。如果部分清理后只剩数据卷备份，按卷备份 UUID 逐个核对和清理。确认写入前先预览，确认后将 `--dry-run` 换成 `--yes`。结果未知时，先按返回的备份、组或 VM UUID 查询，再决定是否重试。

```sh
zsvirt --context lab volume backup "$VOLUME_UUID" --backup-storage "$STORE_UUID" --name example-volume --resource-uuid "$BACKUP_UUID" --mode full --dry-run
zsvirt --context lab instance backup "$VM_UUID" --backup-storage "$STORE_UUID" --name example-vm --resource-uuid "$BACKUP_GROUP_UUID" --dry-run -o table --fields groupUuid,vmUuid,operationStatus
zsvirt --context lab get volume-backups -q "groupUuid=$BACKUP_GROUP_UUID" --all-pages -o json
zsvirt --context lab instance create-from-backup "$BACKUP_GROUP_UUID" --name recovered-copy --resource-uuid "$NEW_VM_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab instance create-from-backup "$BACKUP_GROUP_UUID" --name basic-copy --resource-uuid "$NEW_VM_UUID" --instance-offering "$OFFERING_UUID" --l3-network "$BASIC_L3_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab instance create-from-backup "$BACKUP_GROUP_UUID" --name isolated-copy --resource-uuid "$NEW_VM_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab instance revert-backup "$BACKUP_GROUP_UUID" --instance "$VM_UUID" --dry-run
zsvirt --context lab delete volume-backup "$BACKUP_UUID" --volume "$VOLUME_UUID" --dry-run
zsvirt --context lab delete vm-backup "$BACKUP_GROUP_UUID" --instance "$VM_UUID" --dry-run
```

## 插入或弹出 ISO

用 VM 和 CD-ROM UUID 确定光驱。待插入的镜像须为 Ready、Enabled 的 ISO。弹出时会核对指定光驱及已挂载的介质，完成后读回光驱。遇到非 ISO 占用或光驱无法唯一确定时，重新查询后再决定是否重试。

```sh
zsvirt --context lab get cdroms --vm "$VM_UUID" -o json
zsvirt --context lab instance attach-iso "$VM_UUID" --cdrom "$CDROM_UUID" --iso "$ISO_UUID" --uuid-only --dry-run -o table --fields cdromUuid,requestedIsoUuid,operationStatus
zsvirt --context lab instance detach-iso "$VM_UUID" --cdrom "$CDROM_UUID" --iso "$ISO_UUID" --uuid-only --dry-run
```

## 创建、回滚和删除快照

创建快照需要 Ready 卷。创建快照组时，CLI 会核对指定 VM 的 Ready 根卷。可以用 `--resource-uuid` 指定新 UUID，省略时由 CLI 生成。结果未知时，先用返回的 UUID 读回，再决定是否重试。`--with-memory` 要求 VM 处于 Running 或 Paused，并且服务端支持内存快照。

回滚会覆盖磁盘内容。回滚单个快照前，停止该卷挂载的所有 VM。组回滚会检查 VM、根卷和当前所有组成员，再逐卷核对结果。卷读回用于核对最新快照和当前树，来宾数据须单独验证。删除要求快照 Ready 且为叶子，使用单快照范围。删除组内成员可能影响快照组的可用性。删除快照组会逐成员核对结果，并读回确认指定组及组内快照已移除。

```sh
zsvirt --context lab snapshot create "$VOLUME_UUID" --name before-change --resource-uuid "$SNAPSHOT_UUID" --uuid-only --dry-run -o table --fields uuid,volumeUuid,operationStatus
zsvirt --context lab snapshot revert "$SNAPSHOT_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab delete snapshot "$SNAPSHOT_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab snapshot create-group "$VM_UUID" --name before-change --resource-uuid "$GROUP_UUID" --uuid-only --dry-run
zsvirt --context lab snapshot revert-group "$GROUP_UUID" --instance "$VM_UUID" --dry-run
zsvirt --context lab delete snapshot-group "$GROUP_UUID" --instance "$VM_UUID" --dry-run
```

## 观察镜像、卷与后台任务状态

`wait image` 和 `wait volume` 接受状态或就绪标记。`wait long-job` 默认等待 `Succeeded`，可以在获准的 context 下跟踪已知任务 UUID。任务走到其他终态时，命令以冲突退出码返回，JSON 或 YAML 包含观察到的状态。后续轮询固定使用解析出的 UUID，输出省略请求和结果载荷。

```sh
zsvirt --context lab wait image "$IMAGE_UUID" --uuid-only --for Ready -o json --error-format json
zsvirt --context lab wait volume "$VOLUME_UUID" --uuid-only --for Ready -o json --error-format json
zsvirt --context lab wait long-job "$JOB_UUID" --uuid-only --timeout 2m -o json --error-format json
```

## 恢复或清理长任务

对支持恢复且处于 Suspended 的任务使用 `job resume`。结果包含 API 动作后的观测状态。用等待命令确认任务终态。`job clean` 用于支持清理且处于 Canceling 的任务，完成后读回 Canceled。任务动作的预览是离线的。超时后先按原任务 UUID 查询，再决定是否重试。

恢复中断的 ImageStore 上传任务后，通过上传界面从记录的偏移继续传输文件，再等待任务到达 `Succeeded`。

用 `describe long-job` 按精确 UUID 查询任务元数据，使用 `--fields` 选择字段。可读字段省略任务输入和结果载荷。

```sh
zsvirt --context lab describe long-job "$JOB_UUID" --fields uuid,state,jobName -o json
zsvirt --context lab get long-jobs -q "uuid=$JOB_UUID" -o json --error-format json
zsvirt --context lab job resume "$JOB_UUID" --uuid-only --dry-run
zsvirt --context lab job resume "$JOB_UUID" --uuid-only --yes -o json --error-format json
zsvirt --context lab wait long-job "$JOB_UUID" --uuid-only --for Succeeded -o json --error-format json
```

## 查看云资源用量

`monitor usage` 输出分配容量和主机使用率。容量包括 vCPU、内存字节、主存储逻辑字节和物理字节。ZSVirt 以管理服务端的时钟确定最近 15 分钟的采样窗口。主机使用率取已连接主机上最新的 CPU 和内存配对采样，并返回采样时间、已连接主机数和配对采样主机数。样本缺失或分母为零时，百分比为 `null`。

```sh
zsvirt --context lab monitor usage --section capacity -o json --error-format json
zsvirt --context lab monitor usage --section load -o json --error-format json
```

## 创建或删除监控告警

```sh
zsvirt create alarm example-idle --namespace ZStack/VM --metric CPUIdleUtilization --operator LessThanOrEqualTo --threshold 10 --period 60 --label "VMUuid=$VM_UUID" --action "$SNS_ACTION_UUID:sns" --resource-uuid "$ALARM_UUID" --dry-run
zsvirt get alarms -q "uuid=$ALARM_UUID" --fields uuid,namespace,metricName,threshold,period,state -o json
zsvirt delete alarm "$ALARM_UUID" --uuid-only --dry-run
```

阈值需要显式指定，支持零。指标标签使用 `key=value`，通知动作使用已有目标的 UUID。动作只给 UUID 时使用 `sns`。预览使用所选 context 按 UUID 读取每个 SNS 主题。创建告警时，服务端会校验指标名称、周期和通知目标。创建后 CLI 会读回阈值和绑定。显式指定空标签值（`key=`）时，读回值必须是空字符串。实际通知投递可在部署环境中验证。

## 查看审计与事件元数据

审计记录、事件和全局配置元数据按数字 ID 分页。CLI 请求选中的元数据以及分页和分组所需字段。审计查询包含 `operatorAccountUuid` 或 `resourceName` 时使用本地筛选，以兼容只在完整记录中返回这些字段的部署。输出仅包含元数据。请使用有对应查询权限的身份。

```sh
zsvirt --context lab get audits --all-pages --limit 20 --fields id,apiName,resourceUuid,success -o json --error-format json
zsvirt --context lab get events --limit 20 --fields id,namespace,name,createTime -o json --error-format json
zsvirt --context lab get global-configs --fields id,category,name -o json --error-format json
```

## 管理原生账号与角色

部署启用原生账号组后，用 `get account-groups` 查询账号组、父组及根组 UUID。`describe account-group` 列出直接成员和直接授予的角色。加上 `--include-inherited-roles` 后，可按父组 UUID 查看继承的角色。查询使用所选 context 的权限，返回身份元数据。

```sh
zsvirt --context lab get account-groups --all-pages --fields uuid,name,parentUuid,rootGroupUuid -o json
zsvirt --context lab describe account-group "$ACCOUNT_GROUP_UUID" --uuid-only --include-inherited-roles -o json
```

用 `describe account` 查看某个账号的直接角色授权。加上 `--include-inherited-roles` 后，还会返回继承授权及对应的 `sourceGroupUuid`。同一角色可通过多个来源授予，结果保留各来源 UUID。

访问被拒绝时返回 `authentication_failed` 和退出码 3。异步任务返回权限拒绝时也使用这个结果。

```sh
zsvirt --context lab describe account "$ACCOUNT_UUID" --uuid-only --include-inherited-roles -o json
```

省略 `--parent` 创建原生根账号组。创建子组时，指定父组的精确 UUID。`update account-group` 更新名称或描述并校验组层级。创建时可固定 `--resource-uuid`，若服务端报告挂接父组失败，可按该 UUID 读回。

```sh
zsvirt --context lab create account-group example-root --resource-uuid "$ROOT_GROUP_UUID" --dry-run
zsvirt --context lab create account-group example-child --parent "$ROOT_GROUP_UUID" --resource-uuid "$ACCOUNT_GROUP_UUID" --dry-run
zsvirt --context lab update account-group "$ACCOUNT_GROUP_UUID" --uuid-only --description 'Example description' --dry-run
zsvirt --context lab delete account-group "$ACCOUNT_GROUP_UUID" --uuid-only --dry-run
```

删除前会检查子组、直接成员、直接角色和直接共享资源。服务端采用级联删除，请在确认前协调对账号组及其授权的其他变更。脚本核对预览后，可用 `--yes` 确认执行。

选择已保存的管理员 context。账号密码通过 stdin 或私有文件输入。stdin 读到 EOF，CLI 对密码做摘要后提交管理接口。变更后可用该账号另开会话验证登录，再撤销验证会话。

直接授权时指定精确角色和账号 UUID。解绑直授保留继承权限。自定义角色接受原生语句的 JSON 数组。示例授予账号查询动作，实际作用域由管理端规则决定。文件可包含对象或原生语句字符串，效果使用 `Allow` 或 `Exclude`。更新时通过 `--statements-file` 替换整组语句，空数组会清空语句。

删除使用 Permissive 模式并检查已绑定角色和所属资源。删除角色还会检查账号组上的直接授权，包括没有成员的账号组。所选 context 需要能读取这些授权。核对预览后用 `--yes` 执行。固定 ZSVirt 服务提供原生账号和内嵌角色语句。独立用户、策略以及 IAM2 组织和项目需对应服务 API。

```sh
zsvirt --context lab create account example-operator --resource-uuid "$ACCOUNT_UUID" --password-stdin --dry-run
printf '%s' "$ACCOUNT_PASSWORD" | zsvirt --context lab create account example-operator --resource-uuid "$ACCOUNT_UUID" --password-stdin --yes
zsvirt --context lab update account "$ACCOUNT_UUID" --description 'Example account' --dry-run
zsvirt --context lab create role example-reader --resource-uuid "$ROLE_UUID" --statements-file "$STATEMENTS_FILE" --dry-run
zsvirt --context lab get roles -q "uuid=$ROLE_UUID" --fields uuid,name,policies -o json
zsvirt --context lab role attach-account "$ROLE_UUID" --account "$ACCOUNT_UUID" --uuid-only --dry-run
zsvirt --context lab role detach-account "$ROLE_UUID" --account "$ACCOUNT_UUID" --uuid-only --dry-run
zsvirt --context lab delete role "$ROLE_UUID" --uuid-only --dry-run
zsvirt --context lab delete account "$ACCOUNT_UUID" --uuid-only --dry-run
```

```json
[
  {
    "name": "query-account",
    "effect": "Allow",
    "actions": ["org.zstack.header.identity.APIQueryAccountMsg"]
  }
]
```

## 查询标签和更新全局配置

用 `get tags` 查询资源标签定义。更新全局配置时选择精确的类别和名称。敏感值通过 `--value-stdin` 输入，并用 `--yes` 确认。输入会读到 EOF，保留末尾换行。提交前，CLI 会重新核对配置键的身份和可读取的值，使用 `--yes` 时也会进行这项检查。发现变化时返回冲突。预览和执行结果仅包含配置键及状态。管理端屏蔽或转换值时，先按相同配置键核对结果，再决定是否重试。

```sh
zsvirt --context lab get tags --all-pages --fields uuid,name,type -o json
zsvirt --context lab get user-tags --resource "$VM_UUID" --all-pages --fields uuid,resourceUuid,tag -o json
zsvirt --context lab get global-configs --category "$CATEGORY" --fields category,name,description -o json
zsvirt --context lab global-config set "$CATEGORY.$KEY" --value-stdin --dry-run -o json
zsvirt --context lab global-config set "$CATEGORY.$KEY" --value-stdin --dry-run --fields category,name,operationStatus
printf '%s' "$NEW_VALUE" | zsvirt --context lab global-config set "$CATEGORY.$KEY" --value-stdin --yes -o json
```

用 `get user-tags --resource "$VM_UUID"` 读回 `create instance --user-tag` 等选项写入的绑定。结果包含绑定 UUID 和资源 UUID。用 `get tags` 查看标签定义。

## 使用 ZQL 查询

将语句作为一个参数传入。`zql` 默认输出 JSON，保留服务端的结果集、计数、`returnWith` 及 JSON 数字精度。请求使用所选 context 的凭据。服务端解析 `query`、`count`、`sum` 和 `search` 并检查权限。CLI 在请求前拒绝嵌套的 `getapi` 调用。按需选择字段，并用 `limit` 控制返回行数。

```sh
zsvirt --context lab --error-format json zql 'query vmInstance.uuid,name limit 5; count vmInstance' --request-timeout 30s
```

## 注销

用 `zsvirt --context lab logout` 撤销账号会话和清除本地凭据。Access Key 注销清除本地连接凭据，密钥撤销由服务端管理。

[命令参考](reference/commands.md) · [脚本示例](../examples/README.md)
