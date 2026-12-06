# CLI command reference

Generated from zsvirt help. Run `make docs` to refresh the Markdown and JSON index.

[English manual](../usage-en.md) · [简体中文使用手册](../usage-zh.md)

## Index

- [zsvirt](#zsvirt)
- [zsvirt backup-storage](#zsvirt-backup-storage)
- [zsvirt backup-storage add-image-store](#zsvirt-backup-storage-add-image-store)
- [zsvirt backup-storage attach-zone](#zsvirt-backup-storage-attach-zone)
- [zsvirt backup-storage detach-zone](#zsvirt-backup-storage-detach-zone)
- [zsvirt completion](#zsvirt-completion)
- [zsvirt completion bash](#zsvirt-completion-bash)
- [zsvirt completion fish](#zsvirt-completion-fish)
- [zsvirt completion powershell](#zsvirt-completion-powershell)
- [zsvirt completion zsh](#zsvirt-completion-zsh)
- [zsvirt config](#zsvirt-config)
- [zsvirt config current-context](#zsvirt-config-current-context)
- [zsvirt config delete-context](#zsvirt-config-delete-context)
- [zsvirt config get-contexts](#zsvirt-config-get-contexts)
- [zsvirt config rename-context](#zsvirt-config-rename-context)
- [zsvirt config use-context](#zsvirt-config-use-context)
- [zsvirt config view](#zsvirt-config-view)
- [zsvirt create](#zsvirt-create)
- [zsvirt create account](#zsvirt-create-account)
- [zsvirt create account-group](#zsvirt-create-account-group)
- [zsvirt create alarm](#zsvirt-create-alarm)
- [zsvirt create cluster](#zsvirt-create-cluster)
- [zsvirt create disk-offering](#zsvirt-create-disk-offering)
- [zsvirt create eip](#zsvirt-create-eip)
- [zsvirt create image](#zsvirt-create-image)
- [zsvirt create instance](#zsvirt-create-instance)
- [zsvirt create instance-offering](#zsvirt-create-instance-offering)
- [zsvirt create l2-network](#zsvirt-create-l2-network)
- [zsvirt create l3-network](#zsvirt-create-l3-network)
- [zsvirt create load-balancer](#zsvirt-create-load-balancer)
- [zsvirt create load-balancer-listener](#zsvirt-create-load-balancer-listener)
- [zsvirt create load-balancer-server-group](#zsvirt-create-load-balancer-server-group)
- [zsvirt create port-forwarding](#zsvirt-create-port-forwarding)
- [zsvirt create port-group](#zsvirt-create-port-group)
- [zsvirt create role](#zsvirt-create-role)
- [zsvirt create security-group](#zsvirt-create-security-group)
- [zsvirt create vip](#zsvirt-create-vip)
- [zsvirt create volume](#zsvirt-create-volume)
- [zsvirt create vswitch](#zsvirt-create-vswitch)
- [zsvirt create zone](#zsvirt-create-zone)
- [zsvirt delete](#zsvirt-delete)
- [zsvirt delete account](#zsvirt-delete-account)
- [zsvirt delete account-group](#zsvirt-delete-account-group)
- [zsvirt delete alarm](#zsvirt-delete-alarm)
- [zsvirt delete backup-storage](#zsvirt-delete-backup-storage)
- [zsvirt delete cluster](#zsvirt-delete-cluster)
- [zsvirt delete eip](#zsvirt-delete-eip)
- [zsvirt delete host](#zsvirt-delete-host)
- [zsvirt delete image](#zsvirt-delete-image)
- [zsvirt delete instance](#zsvirt-delete-instance)
- [zsvirt delete ip-range](#zsvirt-delete-ip-range)
- [zsvirt delete l3-network](#zsvirt-delete-l3-network)
- [zsvirt delete load-balancer](#zsvirt-delete-load-balancer)
- [zsvirt delete load-balancer-listener](#zsvirt-delete-load-balancer-listener)
- [zsvirt delete load-balancer-server-group](#zsvirt-delete-load-balancer-server-group)
- [zsvirt delete port-forwarding](#zsvirt-delete-port-forwarding)
- [zsvirt delete port-group](#zsvirt-delete-port-group)
- [zsvirt delete primary-storage](#zsvirt-delete-primary-storage)
- [zsvirt delete role](#zsvirt-delete-role)
- [zsvirt delete security-group](#zsvirt-delete-security-group)
- [zsvirt delete snapshot](#zsvirt-delete-snapshot)
- [zsvirt delete snapshot-group](#zsvirt-delete-snapshot-group)
- [zsvirt delete vip](#zsvirt-delete-vip)
- [zsvirt delete vm-backup](#zsvirt-delete-vm-backup)
- [zsvirt delete volume](#zsvirt-delete-volume)
- [zsvirt delete volume-backup](#zsvirt-delete-volume-backup)
- [zsvirt delete vswitch](#zsvirt-delete-vswitch)
- [zsvirt delete zone](#zsvirt-delete-zone)
- [zsvirt describe](#zsvirt-describe)
- [zsvirt describe account](#zsvirt-describe-account)
- [zsvirt describe account-group](#zsvirt-describe-account-group)
- [zsvirt describe instance](#zsvirt-describe-instance)
- [zsvirt describe long-job](#zsvirt-describe-long-job)
- [zsvirt describe nic](#zsvirt-describe-nic)
- [zsvirt describe port-group](#zsvirt-describe-port-group)
- [zsvirt describe virtual-router](#zsvirt-describe-virtual-router)
- [zsvirt describe volume](#zsvirt-describe-volume)
- [zsvirt describe vswitch](#zsvirt-describe-vswitch)
- [zsvirt doctor](#zsvirt-doctor)
- [zsvirt eip](#zsvirt-eip)
- [zsvirt eip attach](#zsvirt-eip-attach)
- [zsvirt eip detach](#zsvirt-eip-detach)
- [zsvirt expunge](#zsvirt-expunge)
- [zsvirt expunge image](#zsvirt-expunge-image)
- [zsvirt expunge instance](#zsvirt-expunge-instance)
- [zsvirt expunge volume](#zsvirt-expunge-volume)
- [zsvirt get](#zsvirt-get)
- [zsvirt get account-groups](#zsvirt-get-account-groups)
- [zsvirt get accounts](#zsvirt-get-accounts)
- [zsvirt get alarms](#zsvirt-get-alarms)
- [zsvirt get audits](#zsvirt-get-audits)
- [zsvirt get cdroms](#zsvirt-get-cdroms)
- [zsvirt get clusters](#zsvirt-get-clusters)
- [zsvirt get disk-offerings](#zsvirt-get-disk-offerings)
- [zsvirt get disks](#zsvirt-get-disks)
- [zsvirt get eips](#zsvirt-get-eips)
- [zsvirt get events](#zsvirt-get-events)
- [zsvirt get global-configs](#zsvirt-get-global-configs)
- [zsvirt get hosts](#zsvirt-get-hosts)
- [zsvirt get image-storages](#zsvirt-get-image-storages)
- [zsvirt get images](#zsvirt-get-images)
- [zsvirt get instance-offerings](#zsvirt-get-instance-offerings)
- [zsvirt get instances](#zsvirt-get-instances)
- [zsvirt get ip-ranges](#zsvirt-get-ip-ranges)
- [zsvirt get l2-networks](#zsvirt-get-l2-networks)
- [zsvirt get l3-networks](#zsvirt-get-l3-networks)
- [zsvirt get load-balancer-listeners](#zsvirt-get-load-balancer-listeners)
- [zsvirt get load-balancer-server-groups](#zsvirt-get-load-balancer-server-groups)
- [zsvirt get load-balancers](#zsvirt-get-load-balancers)
- [zsvirt get long-jobs](#zsvirt-get-long-jobs)
- [zsvirt get management-nodes](#zsvirt-get-management-nodes)
- [zsvirt get nics](#zsvirt-get-nics)
- [zsvirt get port-forwarding-rules](#zsvirt-get-port-forwarding-rules)
- [zsvirt get port-groups](#zsvirt-get-port-groups)
- [zsvirt get primary-storages](#zsvirt-get-primary-storages)
- [zsvirt get roles](#zsvirt-get-roles)
- [zsvirt get security-group-rules](#zsvirt-get-security-group-rules)
- [zsvirt get security-groups](#zsvirt-get-security-groups)
- [zsvirt get snapshot-groups](#zsvirt-get-snapshot-groups)
- [zsvirt get snapshots](#zsvirt-get-snapshots)
- [zsvirt get tags](#zsvirt-get-tags)
- [zsvirt get user-tags](#zsvirt-get-user-tags)
- [zsvirt get vips](#zsvirt-get-vips)
- [zsvirt get virtual-router-offerings](#zsvirt-get-virtual-router-offerings)
- [zsvirt get virtual-routers](#zsvirt-get-virtual-routers)
- [zsvirt get volume-backups](#zsvirt-get-volume-backups)
- [zsvirt get vrouter-route-entries](#zsvirt-get-vrouter-route-entries)
- [zsvirt get vrouter-route-tables](#zsvirt-get-vrouter-route-tables)
- [zsvirt get vswitches](#zsvirt-get-vswitches)
- [zsvirt get zones](#zsvirt-get-zones)
- [zsvirt global-config](#zsvirt-global-config)
- [zsvirt global-config set](#zsvirt-global-config-set)
- [zsvirt help](#zsvirt-help)
- [zsvirt host](#zsvirt-host)
- [zsvirt host add-kvm](#zsvirt-host-add-kvm)
- [zsvirt image](#zsvirt-image)
- [zsvirt image create-from-snapshot](#zsvirt-image-create-from-snapshot)
- [zsvirt image create-from-volume](#zsvirt-image-create-from-volume)
- [zsvirt image recover](#zsvirt-image-recover)
- [zsvirt image sync](#zsvirt-image-sync)
- [zsvirt instance](#zsvirt-instance)
- [zsvirt instance attach-iso](#zsvirt-instance-attach-iso)
- [zsvirt instance attach-port-group](#zsvirt-instance-attach-port-group)
- [zsvirt instance attach-volume](#zsvirt-instance-attach-volume)
- [zsvirt instance backup](#zsvirt-instance-backup)
- [zsvirt instance clone](#zsvirt-instance-clone)
- [zsvirt instance create-from-backup](#zsvirt-instance-create-from-backup)
- [zsvirt instance detach-iso](#zsvirt-instance-detach-iso)
- [zsvirt instance detach-port-group](#zsvirt-instance-detach-port-group)
- [zsvirt instance detach-volume](#zsvirt-instance-detach-volume)
- [zsvirt instance migrate](#zsvirt-instance-migrate)
- [zsvirt instance migrate-storage](#zsvirt-instance-migrate-storage)
- [zsvirt instance pause](#zsvirt-instance-pause)
- [zsvirt instance recover](#zsvirt-instance-recover)
- [zsvirt instance restart](#zsvirt-instance-restart)
- [zsvirt instance resume](#zsvirt-instance-resume)
- [zsvirt instance revert-backup](#zsvirt-instance-revert-backup)
- [zsvirt instance start](#zsvirt-instance-start)
- [zsvirt instance stop](#zsvirt-instance-stop)
- [zsvirt instance update](#zsvirt-instance-update)
- [zsvirt job](#zsvirt-job)
- [zsvirt job clean](#zsvirt-job-clean)
- [zsvirt job resume](#zsvirt-job-resume)
- [zsvirt l2-network](#zsvirt-l2-network)
- [zsvirt l2-network attach-cluster](#zsvirt-l2-network-attach-cluster)
- [zsvirt l2-network detach-cluster](#zsvirt-l2-network-detach-cluster)
- [zsvirt l3-network](#zsvirt-l3-network)
- [zsvirt l3-network add-dns](#zsvirt-l3-network-add-dns)
- [zsvirt l3-network add-host-route](#zsvirt-l3-network-add-host-route)
- [zsvirt l3-network add-ip-range](#zsvirt-l3-network-add-ip-range)
- [zsvirt l3-network remove-dns](#zsvirt-l3-network-remove-dns)
- [zsvirt l3-network remove-host-route](#zsvirt-l3-network-remove-host-route)
- [zsvirt load-balancer](#zsvirt-load-balancer)
- [zsvirt load-balancer add-nic](#zsvirt-load-balancer-add-nic)
- [zsvirt load-balancer remove-nic](#zsvirt-load-balancer-remove-nic)
- [zsvirt login](#zsvirt-login)
- [zsvirt logout](#zsvirt-logout)
- [zsvirt monitor](#zsvirt-monitor)
- [zsvirt monitor usage](#zsvirt-monitor-usage)
- [zsvirt port-forwarding](#zsvirt-port-forwarding)
- [zsvirt port-forwarding attach](#zsvirt-port-forwarding-attach)
- [zsvirt port-forwarding detach](#zsvirt-port-forwarding-detach)
- [zsvirt port-group](#zsvirt-port-group)
- [zsvirt port-group add-dns](#zsvirt-port-group-add-dns)
- [zsvirt port-group add-host-route](#zsvirt-port-group-add-host-route)
- [zsvirt port-group add-ip-range](#zsvirt-port-group-add-ip-range)
- [zsvirt port-group remove-dns](#zsvirt-port-group-remove-dns)
- [zsvirt port-group remove-host-route](#zsvirt-port-group-remove-host-route)
- [zsvirt primary-storage](#zsvirt-primary-storage)
- [zsvirt primary-storage add-local](#zsvirt-primary-storage-add-local)
- [zsvirt primary-storage add-nfs](#zsvirt-primary-storage-add-nfs)
- [zsvirt primary-storage attach-cluster](#zsvirt-primary-storage-attach-cluster)
- [zsvirt primary-storage detach-cluster](#zsvirt-primary-storage-detach-cluster)
- [zsvirt role](#zsvirt-role)
- [zsvirt role attach-account](#zsvirt-role-attach-account)
- [zsvirt role detach-account](#zsvirt-role-detach-account)
- [zsvirt sandbox](#zsvirt-sandbox)
- [zsvirt sandbox cancel](#zsvirt-sandbox-cancel)
- [zsvirt sandbox connect](#zsvirt-sandbox-connect)
- [zsvirt sandbox create](#zsvirt-sandbox-create)
- [zsvirt sandbox destroy](#zsvirt-sandbox-destroy)
- [zsvirt sandbox events](#zsvirt-sandbox-events)
- [zsvirt sandbox exec](#zsvirt-sandbox-exec)
- [zsvirt sandbox execution](#zsvirt-sandbox-execution)
- [zsvirt sandbox get](#zsvirt-sandbox-get)
- [zsvirt sandbox list](#zsvirt-sandbox-list)
- [zsvirt sandbox read](#zsvirt-sandbox-read)
- [zsvirt sandbox wait](#zsvirt-sandbox-wait)
- [zsvirt sandbox write](#zsvirt-sandbox-write)
- [zsvirt security-group](#zsvirt-security-group)
- [zsvirt security-group add-nic](#zsvirt-security-group-add-nic)
- [zsvirt security-group add-rule](#zsvirt-security-group-add-rule)
- [zsvirt security-group attach-port-group](#zsvirt-security-group-attach-port-group)
- [zsvirt security-group delete-rule](#zsvirt-security-group-delete-rule)
- [zsvirt security-group detach-port-group](#zsvirt-security-group-detach-port-group)
- [zsvirt security-group remove-nic](#zsvirt-security-group-remove-nic)
- [zsvirt skill](#zsvirt-skill)
- [zsvirt skill export](#zsvirt-skill-export)
- [zsvirt skill install](#zsvirt-skill-install)
- [zsvirt snapshot](#zsvirt-snapshot)
- [zsvirt snapshot create](#zsvirt-snapshot-create)
- [zsvirt snapshot create-group](#zsvirt-snapshot-create-group)
- [zsvirt snapshot revert](#zsvirt-snapshot-revert)
- [zsvirt snapshot revert-group](#zsvirt-snapshot-revert-group)
- [zsvirt update](#zsvirt-update)
- [zsvirt update account](#zsvirt-update-account)
- [zsvirt update account-group](#zsvirt-update-account-group)
- [zsvirt update backup-storage](#zsvirt-update-backup-storage)
- [zsvirt update cluster](#zsvirt-update-cluster)
- [zsvirt update disk-offering](#zsvirt-update-disk-offering)
- [zsvirt update eip](#zsvirt-update-eip)
- [zsvirt update host](#zsvirt-update-host)
- [zsvirt update image](#zsvirt-update-image)
- [zsvirt update instance](#zsvirt-update-instance)
- [zsvirt update instance-offering](#zsvirt-update-instance-offering)
- [zsvirt update l3-network](#zsvirt-update-l3-network)
- [zsvirt update port-group](#zsvirt-update-port-group)
- [zsvirt update primary-storage](#zsvirt-update-primary-storage)
- [zsvirt update role](#zsvirt-update-role)
- [zsvirt update security-group](#zsvirt-update-security-group)
- [zsvirt update vip](#zsvirt-update-vip)
- [zsvirt update volume](#zsvirt-update-volume)
- [zsvirt update vswitch](#zsvirt-update-vswitch)
- [zsvirt update zone](#zsvirt-update-zone)
- [zsvirt version](#zsvirt-version)
- [zsvirt volume](#zsvirt-volume)
- [zsvirt volume attach](#zsvirt-volume-attach)
- [zsvirt volume backup](#zsvirt-volume-backup)
- [zsvirt volume detach](#zsvirt-volume-detach)
- [zsvirt volume recover](#zsvirt-volume-recover)
- [zsvirt volume resize](#zsvirt-volume-resize)
- [zsvirt vswitch](#zsvirt-vswitch)
- [zsvirt vswitch attach-cluster](#zsvirt-vswitch-attach-cluster)
- [zsvirt vswitch detach-cluster](#zsvirt-vswitch-detach-cluster)
- [zsvirt wait](#zsvirt-wait)
- [zsvirt wait image](#zsvirt-wait-image)
- [zsvirt wait instance](#zsvirt-wait-instance)
- [zsvirt wait long-job](#zsvirt-wait-long-job)
- [zsvirt wait volume](#zsvirt-wait-volume)
- [zsvirt zql](#zsvirt-zql)

## zsvirt

```text
Manage ZSVirt resources

Usage:
  zsvirt [flags]
  zsvirt [command]

Available Commands:
  backup-storage  Manage backup-storage
  completion      Generate the autocompletion script for the specified shell
  config          Manage CLI configuration and contexts
  create          Create resources
  delete          Delete resources according to server policy
  describe        Describe a resource and its relationships
  doctor          Check configuration and API access without changing credentials
  eip             Manage eip NIC bindings
  expunge         Permanently remove deleted resources
  get             List resources
  global-config   Change an exact global configuration key
  help            Help about any command
  host            Manage hosts
  image           Manage image backup storage copies
  instance        Manage virtual machine instances
  job             Manage background jobs
  l2-network      Change cluster membership for a vSwitch or standalone L2 VLAN
  l3-network      Manage basic L3 networks and native port groups
  load-balancer   Manage listener backend NICs
  login           Log in or save credentials for a context
  logout          Revoke the saved session and clear selected credentials
  monitor         Read cloud capacity and host load
  port-forwarding Manage port-forwarding NIC bindings
  port-group      Manage settings of native port groups
  primary-storage Manage primary-storage
  role            Manage direct account role grants
  sandbox         Create, inspect and operate tenant sandboxes
  security-group  Manage security group relationships and rules
  skill           Install or export a bundled ZSVirt Skill
  snapshot        Manage volume snapshots and VM snapshot groups
  update          Update resource properties
  version         Show zsvirt version
  volume          Manage data volumes
  vswitch         Change native vSwitch cluster membership
  wait            Wait for a resource state
  zql             Run read-only ZQL and print the JSON result sets

Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -h, --help                  help for zsvirt
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt [command] --help" for more information about a command.
```

## zsvirt backup-storage

```text
Manage backup-storage

Usage:
  zsvirt backup-storage [command]

Aliases:
  backup-storage, bs, image-storage

Available Commands:
  add-image-store Add ImageStoreBackupStorage storage and verify its inventory
  attach-zone     attach backup-storage and verify the result
  detach-zone     detach backup-storage and verify the result

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for backup-storage

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt backup-storage [command] --help" for more information about a command.
```

## zsvirt backup-storage add-image-store

```text
Add ImageStoreBackupStorage storage and verify its inventory

Usage:
  zsvirt backup-storage add-image-store <name> [flags]

Flags:
  -d, --description string         Storage description
      --dry-run                    Verify the storage scope without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for add-image-store
      --hostname string            ImageStore host name or address
      --import-images              Import images already in the store
      --password-file string       Read the SSH password from a local file
      --password-stdin             Read the SSH password from standard input
      --request-timeout duration   Deadline for lookup, provisioning and readback (default 15m0s)
      --resource-uuid string       New storage UUID (generated when omitted)
      --ssh-port int               ImageStore SSH port (default 22)
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --type string                Native storage type
      --url string                 Storage path or NFS export
      --user-tag strings           User tags
      --username string            ImageStore SSH user (default "root")
      --uuid-only                  Require a Zone UUID
  -y, --yes                        Confirm adding storage

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt backup-storage attach-zone

```text
attach backup-storage and verify the result

Usage:
  zsvirt backup-storage attach-zone <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify resource identities without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for attach-zone
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation
      --zone string                Target zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt backup-storage detach-zone

```text
detach backup-storage and verify the result

Usage:
  zsvirt backup-storage detach-zone <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify resource identities without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for detach-zone
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation
      --zone string                Target zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt completion

```text
Generate the autocompletion script for zsvirt for the specified shell.
See each sub-command's help for details on how to use the generated script.

Usage:
  zsvirt completion [command]

Available Commands:
  bash        Generate the autocompletion script for bash
  fish        Generate the autocompletion script for fish
  powershell  Generate the autocompletion script for powershell
  zsh         Generate the autocompletion script for zsh

Flags:
  -h, --help   help for completion

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt completion [command] --help" for more information about a command.
```

## zsvirt completion bash

```text
Generate the autocompletion script for the bash shell.

This script depends on the 'bash-completion' package.
If it is not installed already, you can install it via your OS's package manager.

To load completions in your current shell session:

	source <(zsvirt completion bash)

To load completions for every new session, execute once:

#### Linux:

	zsvirt completion bash > /etc/bash_completion.d/zsvirt

#### macOS:

	zsvirt completion bash > $(brew --prefix)/etc/bash_completion.d/zsvirt

You will need to start a new shell for this setup to take effect.

Usage:
  zsvirt completion bash

Flags:
  -h, --help              help for bash
      --no-descriptions   disable completion descriptions

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt completion fish

```text
Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

	zsvirt completion fish | source

To load completions for every new session, execute once:

	zsvirt completion fish > ~/.config/fish/completions/zsvirt.fish

You will need to start a new shell for this setup to take effect.

Usage:
  zsvirt completion fish [flags]

Flags:
  -h, --help              help for fish
      --no-descriptions   disable completion descriptions

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt completion powershell

```text
Generate the autocompletion script for powershell.

To load completions in your current shell session:

	zsvirt completion powershell | Out-String | Invoke-Expression

To load completions for every new session, add the output of the above command
to your powershell profile.

Usage:
  zsvirt completion powershell [flags]

Flags:
  -h, --help              help for powershell
      --no-descriptions   disable completion descriptions

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt completion zsh

```text
Generate the autocompletion script for the zsh shell.

If shell completion is not already enabled in your environment you will need
to enable it.  You can execute the following once:

	echo "autoload -U compinit; compinit" >> ~/.zshrc

To load completions in your current shell session:

	source <(zsvirt completion zsh)

To load completions for every new session, execute once:

#### Linux:

	zsvirt completion zsh > "${fpath[1]}/_zsvirt"

#### macOS:

	zsvirt completion zsh > $(brew --prefix)/share/zsh/site-functions/_zsvirt

You will need to start a new shell for this setup to take effect.

Usage:
  zsvirt completion zsh [flags]

Flags:
  -h, --help              help for zsh
      --no-descriptions   disable completion descriptions

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt config

```text
Manage CLI configuration and contexts

Usage:
  zsvirt config [command]

Available Commands:
  current-context Print the effective context name
  delete-context
  get-contexts    List saved contexts
  rename-context
  use-context
  view            Show configuration with credentials redacted

Flags:
  -h, --help   help for config

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt config [command] --help" for more information about a command.
```

## zsvirt config current-context

```text
Print the effective context name

Usage:
  zsvirt config current-context [flags]

Flags:
  -h, --help   help for current-context

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt config delete-context

```text
Usage:
  zsvirt config delete-context <name> [flags]

Flags:
  -h, --help   help for delete-context

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt config get-contexts

```text
List saved contexts

Usage:
  zsvirt config get-contexts [flags]

Aliases:
  get-contexts, contexts

Flags:
  -h, --help   help for get-contexts

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt config rename-context

```text
Usage:
  zsvirt config rename-context <old-name> <new-name> [flags]

Flags:
  -h, --help   help for rename-context

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt config use-context

```text
Usage:
  zsvirt config use-context <name> [flags]

Flags:
  -h, --help   help for use-context

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt config view

```text
Show configuration with credentials redacted

Usage:
  zsvirt config view [flags]

Flags:
  -h, --help   help for view

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt create

```text
Create resources

Usage:
  zsvirt create [command]

Available Commands:
  account                    create a native account and read it back
  account-group              create a native account group and read it back
  alarm                      Create a monitoring alarm
  cluster                    create a cluster and verify its scope
  disk-offering              Create a disk-offering from flags or a specification
  eip                        create a eip and verify its inventory
  image                      Import an image into explicit backup storage
  instance                   Create one VM with an exact UUID
  instance-offering          Create a instance-offering from flags or a specification
  l2-network                 Create a standalone L2 VLAN network
  l3-network                 create a basic L3 network or native port group
  load-balancer              create a load-balancer and verify its inventory
  load-balancer-listener     create a load-balancer-listener and verify its inventory
  load-balancer-server-group create a load-balancer-server-group and verify its inventory
  port-forwarding            create a port-forwarding and verify its inventory
  port-group                 Create a native port group on an exact vSwitch
  role                       create a native role and read it back
  security-group             create a security-group and verify its inventory
  vip                        create a vip and verify its inventory
  volume                     Create one data volume with an exact UUID
  vswitch                    create a native vSwitch and read it back
  zone                       create a zone and verify its scope

Flags:
      --dry-run   Preview the action without writing
  -h, --help      help for create
  -v, --verbose   Accept the reference CLI verbose flag for script compatibility

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt create [command] --help" for more information about a command.
```

## zsvirt create account

```text
create a native account and read it back

Usage:
  zsvirt create account <name> [flags]

Flags:
  -d, --description string         New description
      --dry-run                    Verify scope without writing
  -h, --help                       help for account
      --password-file string       Read the password from a local file
      --password-stdin             Read the new password exactly through EOF
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --resource-uuid string       New UUID (generated when omitted)
      --state string               Account state (Enabled, Disabled or Staled)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --type string                Account type (Normal or SystemAdmin) (default "Normal")
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create account-group

```text
create a native account group and read it back

Usage:
  zsvirt create account-group <name> [flags]

Flags:
  -d, --description string         Group description (an empty string clears it)
      --dry-run                    Verify the group scope without writing
  -h, --help                       help for account-group
      --parent string              Exact parent group UUID (omit to create a root group)
      --request-timeout duration   Deadline for lookups, tasks and readback (default 2m0s)
      --resource-uuid string       New UUID (generated when omitted)
  -y, --yes                        Confirm the account group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create alarm

```text
Create a monitoring alarm

Usage:
  zsvirt create alarm <name> [flags]

Flags:
      --action strings             Existing notification action UUID[:type] (default type sns)
  -d, --description string         Alarm description
      --dry-run                    Verify the alarm scope without writing
      --emergency-level string     Emergency level (Emergent, Important or Normal)
      --enable-recovery            Enable recovery notification
  -h, --help                       help for alarm
      --label stringArray          Metric label in key=value form (repeatable)
      --metric string              Metric name
      --namespace string           Metric namespace
      --operator string            Native comparison operator
      --period int                 Metric period in seconds
      --repeat-count int           Repeat count (default -1)
      --repeat-interval int        Repeat interval in seconds
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --resource-uuid string       New alarm UUID (generated when omitted)
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --threshold float            Nonnegative metric threshold
      --type string                Alarm aggregation (Any or Average)
      --user-tag strings           User tags
  -y, --yes                        Confirm creating the alarm and binding its actions

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create cluster

```text
create a cluster and verify its scope

Usage:
  zsvirt create cluster <name> [flags]

Flags:
      --architecture string        CPU architecture (x86_64, aarch64, mips64el or loongarch64)
  -d, --description string         Resource description
      --dry-run                    Verify the requested scope without writing
  -h, --help                       help for cluster
      --hypervisor string          Hypervisor (KVM, Simulator, baremetal, baremetal2 or xdragon) (default "KVM")
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --resource-uuid string       New UUID (generated when omitted)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --type string                Cluster type (zstack, baremetal or baremetal2)
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the topology change
      --zone string                Parent zone name or UUID (required for creation)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create disk-offering

```text
Create a disk-offering from flags or a specification

Usage:
  zsvirt create disk-offering [name] [flags]

Flags:
      --allocator-strategy string   Server allocator strategy
  -d, --description string          Offering description
      --dry-run                     Verify scope without writing
  -f, --file string                 YAML or JSON offering specification
  -h, --help                        help for disk-offering
      --request-timeout duration    Deadline for lookup, task and readback (default 2m0s)
      --resource-uuid string        New offering UUID (generated when omitted)
  -s, --size string                 Disk size (bytes or a binary unit)
      --sort-key int                Sort key (persisted for disk offerings)
      --system-tag strings          System tags
      --tag strings                 Existing tag UUIDs
      --type string                 Offering type
      --user-tag strings            User tags
  -y, --yes                         Confirm creation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create eip

```text
create a eip and verify its inventory

Usage:
  zsvirt create eip <name> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
  -h, --help                       help for eip
      --nic string                 Optional exact guest NIC UUID
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --resource-uuid string       New resource UUID (generated when omitted)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --used-ip string             Exact allocated address UUID on the NIC
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for resource selectors
      --vip string                 VIP name or UUID
      --vm string                  Optional exact owner VM UUID when selecting a NIC
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create image

```text
Import an image into explicit backup storage

Usage:
  zsvirt create image [name] [flags]

Flags:
      --architecture string        Image architecture (default "x86_64")
  -d, --description string         Image description
      --dry-run                    Check the image and backup storage scope without importing
  -f, --file string                YAML or JSON image specification
      --format string              Image format (default "qcow2")
      --guest-os-type string       Guest operating system type
  -h, --help                       help for image
      --image-storage strings      Backup storage names or UUIDs
      --media-type string          Image media type (default "RootVolumeTemplate")
      --platform string            Image platform
      --request-timeout duration   Deadline for lookup, import and readback (default 30m0s)
      --resource-uuid string       New image UUID (generated when omitted)
      --system                     Import a system image
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --url string                 Image source URL or server-local path
      --user-tag strings           User tags
      --uuid-only                  Require UUIDs for backup storage selectors
      --virtio                     Set VirtIO support
  -y, --yes                        Confirm the image import

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create instance

```text
Create one VM with an exact UUID

Usage:
  zsvirt create instance [name] [flags]

Flags:
      --cluster string               Destination cluster name or UUID
      --cpu int                      Number of vCPUs for explicit sizing
      --data-disk-offering strings   Exact data disk offering UUIDs (repeatable)
      --data-disk-size strings       Data disk sizes in bytes or binary units (repeatable)
      --data-disk-template strings   Exact data volume template UUIDs (repeatable)
      --default-l3-network string    Default from the requested L3 networks
      --default-port-group string    Default from the requested native port groups
  -d, --description string           VM description
      --dry-run                      Preview one creation without sending a write request
  -f, --file string                  YAML or JSON VM specification
  -h, --help                         help for instance
      --host string                  Destination host name or UUID
      --image string                 Image name or UUID
      --instance-offering string     Compute offering name or UUID
      --l3-network strings           Basic L3 or native port group names or UUIDs
      --memory string                Memory in bytes or binary units, for example 2GiB
      --no-network                   Create without a network adapter
      --port-group strings           Native port group names or UUIDs
      --primary-storage string       Root primary storage name or UUID
      --request-timeout duration     Deadline for lookup, creation and API job polling (default 2m0s)
      --resource-uuid string         Exact UUID for the new VM
      --root-disk-offering string    Exact root disk offering UUID
      --root-disk-size string        Root disk capacity in bytes or binary units, for example 20GiB
      --strategy string              VM creation strategy (InstantStart or CreateStopped) (default "InstantStart")
      --system-tag strings           VM system tags
      --tag strings                  Existing tag UUIDs
      --type string                  VM type (UserVm or ApplianceVm)
      --user-tag strings             VM user tags
      --uuid-only                    Use exact UUIDs with a fixed JSON creation result
  -y, --yes                          Confirm VM creation
      --zone string                  Destination Zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create instance-offering

```text
Create a instance-offering from flags or a specification

Usage:
  zsvirt create instance-offering [name] [flags]

Flags:
      --allocator-strategy string   Server allocator strategy
  -c, --cpu int                     Number of virtual CPUs
  -d, --description string          Offering description
      --dry-run                     Verify scope without writing
  -f, --file string                 YAML or JSON offering specification
  -h, --help                        help for instance-offering
  -m, --memory string               VM memory (bytes or a binary unit)
      --request-timeout duration    Deadline for lookup, task and readback (default 2m0s)
      --reserved-memory string      Reserved memory (bytes or a binary unit)
      --resource-uuid string        New offering UUID (generated when omitted)
      --sort-key int                Sort key (persisted for disk offerings)
      --system-tag strings          System tags
      --tag strings                 Existing tag UUIDs
      --type string                 Offering type
      --user-tag strings            User tags
  -y, --yes                         Confirm creation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create l2-network

```text
Create a standalone L2 VLAN network

Usage:
  zsvirt create l2-network <name> [flags]

Flags:
  -d, --description string          Network description
      --dry-run                     Verify the proposed VLAN without writing
  -h, --help                        help for l2-network
      --physical-interface string   Physical interface for the standalone VLAN
      --request-timeout duration    Deadline for lookup, submission and readback (default 2m0s)
      --resource-uuid string        New L2 network UUID (generated when omitted)
      --system-tag strings          System tags
      --tag strings                 Existing tag pattern UUIDs
      --type string                 Network type (L2VlanNetwork) (default "L2VlanNetwork")
      --user-tag strings            User tags
      --vlan int                    VLAN from 1 through 4094
      --vswitch-type string         Switch backend (LinuxBridge, OvsDpdk or MacVlan) (default "LinuxBridge")
  -y, --yes                         Confirm VLAN creation
      --zone string                 Zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create l3-network

```text
create a basic L3 network or native port group

Usage:
  zsvirt create l3-network <name> [flags]

Flags:
      --category string            Network category (Private, Public or System)
  -d, --description string         Port group description
      --dns-domain string          Port group DNS domain
      --dry-run                    Verify the selected scope without writing
      --enable-ipam                Enable IP management (default true)
  -h, --help                       help for l3-network
      --ip-version int             IP version (4 or 6)
      --l2-network string          Exact name or UUID of the backing L2 network
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --resource-uuid string       New port group UUID (generated when omitted)
      --system                     Set system network classification
      --system-tag strings         System tags for the new port group
      --tag strings                Existing tag pattern UUIDs to attach to the new port group
      --type string                L3BasicNetwork or portGroup (inferred from the backing L2 type)
      --user-tag strings           User tags for the new port group
      --vlan int                   VLAN (0 through 4094, required unless reusing an L2 network)
      --vlan-mode string           VLAN mode (ACCESS or TRUNK) (default "ACCESS")
      --vlan-ranges string         Trunk VLANs and ranges, comma-separated
      --vswitch string             Exact parent vSwitch UUID for a native port group (inferred when omitted)
  -y, --yes                        Confirm the port group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create load-balancer

```text
create a load-balancer and verify its inventory

Usage:
  zsvirt create load-balancer <name> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
  -h, --help                       help for load-balancer
      --request-timeout duration   Deadline for lookups, job and readback (default 2m0s)
      --resource-uuid string       New exact UUID (generated when omitted)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --type string                Load balancer type (Shared or SLB) (default "Shared")
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for resource selectors
      --vip string                 VIP name or UUID
  -y, --yes                        Confirm the operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create load-balancer-listener

```text
create a load-balancer-listener and verify its inventory

Usage:
  zsvirt create load-balancer-listener <name> [flags]

Flags:
      --acl strings                     Exact ACL UUIDs
      --acl-status string               ACL status (enable or disable)
      --acl-type string                 ACL type (white or black)
      --certificate string              Exact certificate UUID
  -d, --description string              Resource description
      --dry-run                         Verify scope without writing
      --health-check-http-code string   Expected HTTP health check code
      --health-check-method string      HTTP health check verb (GET or HEAD)
      --health-check-protocol string    Health check protocol (TCP, UDP or HTTP)
      --health-check-uri string         HTTP health check URI
  -h, --help                            help for load-balancer-listener
      --instance-port int               Backend port (defaults to listener port)
      --load-balancer string            Parent load balancer name or UUID
      --port int                        Public listener port
      --protocol string                 Listener protocol (TCP, UDP, HTTP or HTTPS) (default "tcp")
      --request-timeout duration        Deadline for lookups, job and readback (default 2m0s)
      --resource-uuid string            New exact UUID (generated when omitted)
      --security-policy-type string     TLS security policy supported by the server
      --system-tag strings              System tags to pass to the server
      --tag strings                     Existing tag UUIDs
      --user-tag strings                User tags to pass to the server
      --uuid-only                       Require UUIDs for resource selectors
  -y, --yes                             Confirm the operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create load-balancer-server-group

```text
create a load-balancer-server-group and verify its inventory

Usage:
  zsvirt create load-balancer-server-group <name> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
  -h, --help                       help for load-balancer-server-group
      --load-balancer string       Parent load balancer name or UUID
      --request-timeout duration   Deadline for lookups, job and readback (default 2m0s)
      --resource-uuid string       New exact UUID (generated when omitted)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create port-forwarding

```text
create a port-forwarding and verify its inventory

Usage:
  zsvirt create port-forwarding <name> [flags]

Flags:
      --allowed-cidr string        Allowed IPv4 CIDR
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
  -h, --help                       help for port-forwarding
      --nic string                 Optional exact guest NIC UUID
      --private-port int           First guest port (inclusive)
      --private-port-end int       Last guest port (inclusive)
      --protocol string            Forwarding protocol (TCP or UDP)
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --resource-uuid string       New resource UUID (generated when omitted)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for resource selectors
      --vip string                 IPv4 VIP name or UUID
      --vip-port int               First public port (inclusive)
      --vip-port-end int           Last public port (inclusive)
      --vm string                  Optional exact owner VM UUID when selecting a NIC
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create port-group

```text
Create a native port group on an exact vSwitch

Usage:
  zsvirt create port-group <name> [flags]

Flags:
      --category string            Network category (Private, Public or System)
  -d, --description string         Port group description
      --dns-domain string          Port group DNS domain
      --dry-run                    Verify the selected scope without writing
      --enable-ipam                Enable IP management (default true)
  -h, --help                       help for port-group
      --ip-version int             IP version (4 or 6)
      --l2-network string          Exact name or UUID of a backing L2 port group to reuse
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --resource-uuid string       New port group UUID (generated when omitted)
      --system                     Set system network classification
      --system-tag strings         System tags for the new port group
      --tag strings                Existing tag pattern UUIDs to attach to the new port group
      --user-tag strings           User tags for the new port group
      --vlan int                   VLAN (0 through 4094, required unless reusing an L2 network)
      --vlan-mode string           VLAN mode (ACCESS or TRUNK) (default "ACCESS")
      --vlan-ranges string         Trunk VLANs and ranges, comma-separated
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the port group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create role

```text
create a native role and read it back

Usage:
  zsvirt create role <name> [flags]

Flags:
  -d, --description string         New description
      --dry-run                    Verify scope without writing
  -h, --help                       help for role
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --resource-uuid string       New UUID (generated when omitted)
      --statements-file string     JSON array of native role statements; on update replaces the full set
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create security-group

```text
create a security-group and verify its inventory

Usage:
  zsvirt create security-group <name> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
  -h, --help                       help for security-group
      --ip-version int             IP family (4 or 6)
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --resource-uuid string       New resource UUID (generated when omitted)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create vip

```text
create a vip and verify its inventory

Usage:
  zsvirt create vip <name> [flags]

Flags:
      --allocator-strategy string   Server IP allocator strategy
  -d, --description string          Resource description
      --dry-run                     Verify scope without writing
  -h, --help                        help for vip
      --ip-range string             Exact IP range UUID
      --ip-version int              IP family (4 or 6)
      --l3-network string           Basic L3 network or native port group name or UUID
      --port-group string           Native port group name or UUID
      --request-timeout duration    Deadline for lookup, job and readback (default 2m0s)
      --required-ip string          Allocate a specific IP address
      --resource-uuid string        New resource UUID (generated when omitted)
      --system-tag strings          System tags to pass to the server
      --tag strings                 Existing tag UUIDs
      --user-tag strings            User tags to pass to the server
      --uuid-only                   Require UUIDs for resource selectors
      --vswitch string              Optional exact parent vSwitch UUID
  -y, --yes                         Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create volume

```text
Create one data volume with an exact UUID

Usage:
  zsvirt create volume <name> [flags]

Flags:
  -d, --description string         Volume description
      --disk-offering string       Exact disk offering UUID
      --dry-run                    Verify the intended change without writing
  -h, --help                       help for volume
      --host string                Exact host UUID for explicit LocalStorage placement
      --primary-storage string     Exact primary storage UUID
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --resource-uuid string       Required UUID for the new volume
      --size string                Positive size in bytes or using a binary suffix, for example 20G
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing simple tag UUIDs
      --user-tag strings           User tags to bind to the volume
      --uuid-only                  Use exact UUIDs with a fixed JSON creation result
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create vswitch

```text
create a native vSwitch and read it back

Usage:
  zsvirt create vswitch <name> [flags]

Flags:
  -d, --description string          vSwitch description
      --distributed                 Create a distributed vSwitch (default true)
      --dry-run                     Verify scope without writing
  -h, --help                        help for vswitch
      --physical-interface string   Uplink bonding name
      --request-timeout duration    Deadline for queries, task and readback (default 2m0s)
      --resource-uuid string        New vSwitch UUID (generated when omitted)
      --system-tag strings          Uplink bonding system tag for the physical interface
      --tag strings                 Existing tag pattern UUIDs to attach to the new vSwitch
      --type string                 Native network type (default "virtualSwitch")
      --user-tag strings            User tags to bind to the new vSwitch
      --uuid-only                   Require UUIDs for resource selectors
      --vswitch-type string         Switch backend (LinuxBridge, OvsDpdk or MacVlan) (default "LinuxBridge")
  -y, --yes                         Confirm the vSwitch operation
      --zone string                 Zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt create zone

```text
create a zone and verify its scope

Usage:
  zsvirt create zone <name> [flags]

Flags:
      --default                    Set the default zone flag
  -d, --description string         Resource description
      --dry-run                    Verify the requested scope without writing
  -h, --help                       help for zone
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --resource-uuid string       New UUID (generated when omitted)
      --system-tag strings         System tags to pass to the server
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags to pass to the server
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the topology change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete

```text
Delete resources according to server policy

Usage:
  zsvirt delete [command]

Available Commands:
  account                    delete a native account and read it back
  account-group              Delete an account group after checking that it is empty
  alarm                      Delete an alarm and verify its removal
  backup-storage             delete backup-storage and verify the result
  cluster                    delete a cluster and verify its scope
  eip                        delete a eip and verify its inventory
  host                       delete a host and verify its inventory
  image                      delete an image and verify its inventory
  instance                   Delete one VM and report its API operation result
  ip-range                   Delete an unused IP range from its verified L3 network
  l3-network                 delete a basic L3 network or native port group
  load-balancer              delete a load-balancer and verify its inventory
  load-balancer-listener     delete a load-balancer-listener and verify its inventory
  load-balancer-server-group delete a load-balancer-server-group and verify its inventory
  port-forwarding            delete a port-forwarding and verify its inventory
  port-group                 Delete an unoccupied port group on its verified vSwitch
  primary-storage            delete primary-storage and verify the result
  role                       delete a native role and read it back
  security-group             delete a security-group and verify its inventory
  snapshot                   Delete one snapshot without deleting its chain
  snapshot-group             Delete the snapshots in a group
  vip                        delete a vip and verify its inventory
  vm-backup                  Delete the members of a VM backup group
  volume                     Delete a detached data volume under the server's policy
  volume-backup              Delete one volume backup by UUID
  vswitch                    delete a native vSwitch and read it back
  zone                       delete a zone and verify its scope

Flags:
      --dry-run   Preview the action without writing
  -h, --help      help for delete
  -v, --verbose   Accept the reference CLI verbose flag for script compatibility

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt delete [command] --help" for more information about a command.
```

## zsvirt delete account

```text
delete a native account and read it back

Usage:
  zsvirt delete account <name-or-uuid> [flags]

Flags:
      --delete-mode string         Server deletion mode (Permissive) (default "Permissive")
      --dry-run                    Verify scope without writing
  -h, --help                       help for account
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete account-group

```text
Delete an account group after checking that it is empty

Usage:
  zsvirt delete account-group <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the group scope without writing
  -h, --help                       help for account-group
      --request-timeout duration   Deadline for lookups, tasks and readback (default 2m0s)
      --uuid-only                  Require an exact group UUID
  -y, --yes                        Confirm the account group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete alarm

```text
Delete an alarm and verify its removal

Usage:
  zsvirt delete alarm <name-or-uuid> [flags]

Aliases:
  alarm, alarms

Flags:
      --dry-run                    Verify alarm identity without writing
  -h, --help                       help for alarm
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require an exact alarm UUID
  -y, --yes                        Confirm deleting the alarm

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete backup-storage

```text
delete backup-storage and verify the result

Usage:
  zsvirt delete backup-storage <name-or-uuid> [flags]

Aliases:
  backup-storage, bs, image-storage, backup-storages, image-storages

Flags:
      --dry-run                    Verify resource identities without writing
  -h, --help                       help for backup-storage
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete cluster

```text
delete a cluster and verify its scope

Usage:
  zsvirt delete cluster <name-or-uuid> [flags]

Flags:
      --delete-mode string         Server deletion mode (Permissive) (default "Permissive")
      --dry-run                    Verify the requested scope without writing
  -h, --help                       help for cluster
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the topology change
      --zone string                Parent zone name or UUID (required for creation)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete eip

```text
delete a eip and verify its inventory

Usage:
  zsvirt delete eip <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for eip
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete host

```text
delete a host and verify its inventory

Usage:
  zsvirt delete host <name-or-uuid> [flags]

Flags:
      --cluster string             Expected cluster name or UUID
      --dry-run                    Verify the host and cluster scope without writing
  -h, --help                       help for host
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the host operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete image

```text
delete an image and verify its inventory

Usage:
  zsvirt delete image <name-or-uuid> [flags]

Flags:
      --backup-storage strings     Backup storage names or UUIDs (all eligible copies when omitted)
      --delete-mode string         Server deletion mode (Permissive) (default "Permissive")
      --dry-run                    Verify the selected image and backup storage scope without writing
  -h, --help                       help for image
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require UUIDs for image and storage selectors
  -y, --yes                        Confirm the image action

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete instance

```text
Delete one VM and report its API operation result

Usage:
  zsvirt delete instance <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a delete without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for instance
      --interval duration          Poll for confirmed removal at this interval when specified
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete ip-range

```text
Delete an unused IP range from its verified L3 network

Usage:
  zsvirt delete ip-range <name-or-uuid> [flags]

Aliases:
  ip-range, ip-ranges

Flags:
      --dry-run                    Verify the selected scope without writing
  -h, --help                       help for ip-range
      --l3-network string          Owning L3 UUID or unique name (inferred when omitted)
      --port-group string          Exact owning port group UUID (pair with --vswitch)
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID for a native port group
  -y, --yes                        Confirm the IP range change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete l3-network

```text
delete a basic L3 network or native port group

Usage:
  zsvirt delete l3-network <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the selected scope without writing
  -h, --help                       help for l3-network
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID for a native port group (inferred when omitted)
  -y, --yes                        Confirm the port group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete load-balancer

```text
delete a load-balancer and verify its inventory

Usage:
  zsvirt delete load-balancer <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for load-balancer
      --request-timeout duration   Deadline for lookups, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete load-balancer-listener

```text
delete a load-balancer-listener and verify its inventory

Usage:
  zsvirt delete load-balancer-listener <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for load-balancer-listener
      --load-balancer string       Parent load balancer name or UUID
      --request-timeout duration   Deadline for lookups, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete load-balancer-server-group

```text
delete a load-balancer-server-group and verify its inventory

Usage:
  zsvirt delete load-balancer-server-group <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for load-balancer-server-group
      --load-balancer string       Parent load balancer name or UUID
      --request-timeout duration   Deadline for lookups, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete port-forwarding

```text
delete a port-forwarding and verify its inventory

Usage:
  zsvirt delete port-forwarding <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for port-forwarding
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete port-group

```text
Delete an unoccupied port group on its verified vSwitch

Usage:
  zsvirt delete port-group <uuid> [flags]

Flags:
      --dry-run                    Verify the selected scope without writing
  -h, --help                       help for port-group
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the port group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete primary-storage

```text
delete primary-storage and verify the result

Usage:
  zsvirt delete primary-storage <name-or-uuid> [flags]

Aliases:
  primary-storage, ps, primary-storages

Flags:
      --dry-run                    Verify resource identities without writing
  -h, --help                       help for primary-storage
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete role

```text
delete a native role and read it back

Usage:
  zsvirt delete role <name-or-uuid> [flags]

Flags:
      --delete-mode string         Server deletion mode (Permissive) (default "Permissive")
      --dry-run                    Verify scope without writing
  -h, --help                       help for role
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete security-group

```text
delete a security-group and verify its inventory

Usage:
  zsvirt delete security-group <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for security-group
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete snapshot

```text
Delete one snapshot without deleting its chain

Usage:
  zsvirt delete snapshot <snapshot-name-or-uuid> [flags]

Aliases:
  snapshot, snapshots

Flags:
      --dry-run                    Verify target identities without writing
  -h, --help                       help for snapshot
      --request-timeout duration   Deadline for lookup, API job and readback (default 2m0s)
      --uuid-only                  Require an exact target UUID
      --volume string              Expected parent volume UUID
  -y, --yes                        Confirm the snapshot operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete snapshot-group

```text
Delete the snapshots in a group

Usage:
  zsvirt delete snapshot-group <group-uuid> [flags]

Flags:
      --dry-run                    Verify target identities without writing
  -h, --help                       help for snapshot-group
      --instance string            Expected VM UUID
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
  -y, --yes                        Confirm the snapshot operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete vip

```text
delete a vip and verify its inventory

Usage:
  zsvirt delete vip <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for vip
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete vm-backup

```text
Delete the members of a VM backup group

Usage:
  zsvirt delete vm-backup <group-uuid> [flags]

Flags:
      --dry-run                    Verify identities and readiness without writing
  -h, --help                       help for vm-backup
      --instance string            Expected original VM UUID
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
  -y, --yes                        Confirm the backup operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete volume

```text
Delete a detached data volume under the server's policy

Usage:
  zsvirt delete volume <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
  -h, --help                       help for volume
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require an exact volume UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete volume-backup

```text
Delete one volume backup by UUID

Usage:
  zsvirt delete volume-backup <uuid> [flags]

Flags:
      --dry-run                    Verify identities and readiness without writing
  -h, --help                       help for volume-backup
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
      --volume string              Expected original volume UUID
  -y, --yes                        Confirm the backup operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete vswitch

```text
delete a native vSwitch and read it back

Usage:
  zsvirt delete vswitch <name-or-uuid> [flags]

Aliases:
  vswitch, l2-network, l2-networks

Flags:
      --dry-run                    Verify scope without writing
  -h, --help                       help for vswitch
      --request-timeout duration   Deadline for queries, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the vSwitch operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt delete zone

```text
delete a zone and verify its scope

Usage:
  zsvirt delete zone <name-or-uuid> [flags]

Flags:
      --delete-mode string         Server deletion mode (Permissive) (default "Permissive")
      --dry-run                    Verify the requested scope without writing
  -h, --help                       help for zone
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the topology change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt describe

```text
Describe a resource and its relationships

Usage:
  zsvirt describe [command]

Available Commands:
  account        Describe an account and its role grants
  account-group  Describe account group membership and role grants
  instance       Describe instance and related resources
  long-job       Describe the selected long job's metadata
  nic            Show a VM NIC and its port group and vSwitch
  port-group     Describe port group relationships, DNS and host routes
  virtual-router Describe a virtual router and its attached route tables
  volume         Describe volume and related resources
  vswitch        Show an exact vSwitch, its port groups and uplink bonding

Flags:
  -h, --help   help for describe

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt describe [command] --help" for more information about a command.
```

## zsvirt describe account

```text
Describe an account and its role grants

Usage:
  zsvirt describe account <name-or-uuid> [flags]

Flags:
  -h, --help                       help for account
      --include-inherited-roles    Include role grants inherited from account groups
      --request-timeout duration   Deadline for the account and role grant queries (default 30s)
      --uuid-only                  Require an exact UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe account-group

```text
Describe account group membership and role grants

Usage:
  zsvirt describe account-group <name-or-uuid> [flags]

Flags:
  -h, --help                       help for account-group
      --include-inherited-roles    Read role grants inherited from parent groups
      --request-timeout duration   Deadline for the group and its related queries (default 30s)
      --uuid-only                  Require an exact account group UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe instance

```text
Describe instance and related resources

Usage:
  zsvirt describe instance <name-or-uuid> [flags]

Flags:
      --fields strings             Use the corresponding get command for field projection
  -h, --help                       help for instance
      --request-timeout duration   Deadline for detail and related resource queries (default 30s)
      --uuid-only                  Require an exact UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe long-job

```text
Describe the selected long job's metadata

Usage:
  zsvirt describe long-job <uuid> [flags]

Aliases:
  long-job, job, longjob

Flags:
      --fields strings             Return comma-separated job metadata fields
  -h, --help                       help for long-job
      --request-timeout duration   Deadline for the exact job lookup (default 30s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe nic

```text
Show a VM NIC and its port group and vSwitch

Usage:
  zsvirt describe nic <uuid> [flags]

Flags:
  -h, --help                       help for nic
      --request-timeout duration   Deadline for NIC and related resource queries (default 30s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe port-group

```text
Describe port group relationships, DNS and host routes

Usage:
  zsvirt describe port-group <uuid> [flags]

Flags:
  -h, --help                       help for port-group
      --request-timeout duration   Deadline for port group detail and relationship lookups (default 30s)
      --vswitch string             Exact parent vSwitch UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe virtual-router

```text
Describe a virtual router and its attached route tables

Usage:
  zsvirt describe virtual-router <uuid> [flags]

Flags:
  -h, --help                       help for virtual-router
      --request-timeout duration   Deadline for router and attached route table queries (default 30s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe volume

```text
Describe volume and related resources

Usage:
  zsvirt describe volume <name-or-uuid> [flags]

Flags:
      --fields strings             Use the corresponding get command for field projection
  -h, --help                       help for volume
      --request-timeout duration   Deadline for detail and related resource queries (default 30s)
      --uuid-only                  Require an exact UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt describe vswitch

```text
Show an exact vSwitch, its port groups and uplink bonding

Usage:
  zsvirt describe vswitch <uuid> [flags]

Flags:
  -h, --help                       help for vswitch
      --request-timeout duration   Deadline for vSwitch and relationship lookups (default 30s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt doctor

```text
Check configuration and API access without changing credentials

Usage:
  zsvirt doctor [flags]

Flags:
  -h, --help                       help for doctor
      --offline                    Check local configuration without contacting the server
      --request-timeout duration   Deadline for remote diagnostic checks (default 30s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt eip

```text
Manage eip NIC bindings

Usage:
  zsvirt eip [command]

Aliases:
  eip, eips

Available Commands:
  attach      attach a eip NIC and read back its binding
  detach      detach a eip NIC and read back its binding

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for eip

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt eip [command] --help" for more information about a command.
```

## zsvirt eip attach

```text
attach a eip NIC and read back its binding

Usage:
  zsvirt eip attach <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select service, NIC or operation columns in table output
  -h, --help                       help for attach
      --nic string                 Exact NIC UUID for the binding
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --used-ip string             Exact IP allocation UUID on the guest NIC
      --uuid-only                  Require an exact resource UUID
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the binding change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt eip detach

```text
detach a eip NIC and read back its binding

Usage:
  zsvirt eip detach <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select service, NIC or operation columns in table output
  -h, --help                       help for detach
      --nic string                 Expected exact NIC UUID (defaults to the current binding)
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require an exact resource UUID
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the binding change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt expunge

```text
Permanently remove deleted resources

Usage:
  zsvirt expunge [command]

Available Commands:
  image       expunge an image and verify its inventory
  instance    Expunge one VM and report its API operation result
  volume      Permanently remove a deleted data volume

Flags:
      --dry-run   Preview the action without writing
  -h, --help      help for expunge
  -v, --verbose   Accept the reference CLI verbose flag for script compatibility

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt expunge [command] --help" for more information about a command.
```

## zsvirt expunge image

```text
expunge an image and verify its inventory

Usage:
  zsvirt expunge image <name-or-uuid> [flags]

Flags:
      --backup-storage strings     Backup storage names or UUIDs (all eligible copies when omitted)
      --dry-run                    Verify the selected image and backup storage scope without writing
  -h, --help                       help for image
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require UUIDs for image and storage selectors
  -y, --yes                        Confirm the image action

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt expunge instance

```text
Expunge one VM and report its API operation result

Usage:
  zsvirt expunge instance <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a expunge without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for instance
      --interval duration          Poll for confirmed removal at this interval when specified
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt expunge volume

```text
Permanently remove a deleted data volume

Usage:
  zsvirt expunge volume <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
  -h, --help                       help for volume
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require an exact volume UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
  -v, --verbose               Accept the reference CLI verbose flag for script compatibility
      --version               Show zsvirt version
```

## zsvirt get

```text
List resources

Usage:
  zsvirt get [command]

Available Commands:
  account-groups              List native account groups
  accounts                    List accounts
  alarms                      List monitoring alarms
  audits                      List audit record metadata
  cdroms                      List VM CD-ROM devices
  clusters                    List compute clusters
  disk-offerings              List disk offerings
  disks                       List disk volumes
  eips                        List elastic IPs
  events                      List event record metadata
  global-configs              List global configuration metadata
  hosts                       List physical hosts
  image-storages              List image and backup storage
  images                      List images
  instance-offerings          List VM compute offerings
  instances                   List VM instances
  ip-ranges                   List network IP ranges
  l2-networks                 List Layer 2 network inventory
  l3-networks                 List Layer 3 network inventory
  load-balancer-listeners     List load balancer listeners
  load-balancer-server-groups List load balancer server groups
  load-balancers              List load balancers
  long-jobs                   List background jobs
  management-nodes            List management nodes
  nics                        List VM network interfaces
  port-forwarding-rules       List port forwarding rules
  port-groups                 List port groups
  primary-storages            List primary storage
  roles                       List identity roles
  security-group-rules        List security group rules
  security-groups             List security groups
  snapshot-groups             List volume snapshot groups
  snapshots                   List volume snapshots
  tags                        List resource tag patterns
  user-tags                   List user tag bindings
  vips                        List virtual IPs
  virtual-router-offerings    List virtual router offerings
  virtual-routers             List virtual routers
  volume-backups              List volume backups
  vrouter-route-entries       List virtual-router route entries
  vrouter-route-tables        List virtual-router routing tables
  vswitches                   List virtual switches
  zones                       List zones

Flags:
  -h, --help   help for get

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt get [command] --help" for more information about a command.
```

## zsvirt get account-groups

```text
List native account groups

Usage:
  zsvirt get account-groups [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for account-groups
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get accounts

```text
List accounts

Usage:
  zsvirt get accounts [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for accounts
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get alarms

```text
List monitoring alarms

Usage:
  zsvirt get alarms [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for alarms
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get audits

```text
List audit record metadata

Usage:
  zsvirt get audits [api-name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for audits
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get cdroms

```text
List VM CD-ROM devices

Usage:
  zsvirt get cdroms [name] [flags]

Aliases:
  cdroms, cdrom, cd-roms

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for cdroms
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset
      --vm string                  Filter by VM name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get clusters

```text
List compute clusters

Usage:
  zsvirt get clusters [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for clusters
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get disk-offerings

```text
List disk offerings

Usage:
  zsvirt get disk-offerings [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for disk-offerings
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get disks

```text
List disk volumes

Usage:
  zsvirt get disks [name] [flags]

Aliases:
  disks, volumes

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for disks
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset
      --vm string                  Filter by VM name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get eips

```text
List elastic IPs

Usage:
  zsvirt get eips [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for eips
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get events

```text
List event record metadata

Usage:
  zsvirt get events [namespace] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for events
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get global-configs

```text
List global configuration metadata

Usage:
  zsvirt get global-configs [name] [flags]

Aliases:
  global-configs, global-config, configs, config

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --category string            Filter by configuration category
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for global-configs
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get hosts

```text
List physical hosts

Usage:
  zsvirt get hosts [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for hosts
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get image-storages

```text
List image and backup storage

Usage:
  zsvirt get image-storages [name] [flags]

Aliases:
  image-storages, image-storage, backup-storage, backup-storages

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for image-storages
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get images

```text
List images

Usage:
  zsvirt get images [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for images
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get instance-offerings

```text
List VM compute offerings

Usage:
  zsvirt get instance-offerings [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for instance-offerings
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get instances

```text
List VM instances

Usage:
  zsvirt get instances [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
  -c, --cluster string             Filter by cluster name or UUID
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for instances
  -H, --host string                Filter by host name or UUID
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset
  -z, --zone string                Filter by zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get ip-ranges

```text
List network IP ranges

Usage:
  zsvirt get ip-ranges [name] [flags]

Aliases:
  ip-ranges, ip-range, iprange

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for ip-ranges
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get l2-networks

```text
List Layer 2 network inventory

Usage:
  zsvirt get l2-networks [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for l2-networks
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get l3-networks

```text
List Layer 3 network inventory

Usage:
  zsvirt get l3-networks [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for l3-networks
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get load-balancer-listeners

```text
List load balancer listeners

Usage:
  zsvirt get load-balancer-listeners [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for load-balancer-listeners
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --load-balancer string       Filter by load balancer name or UUID
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get load-balancer-server-groups

```text
List load balancer server groups

Usage:
  zsvirt get load-balancer-server-groups [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for load-balancer-server-groups
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --load-balancer string       Filter by load balancer name or UUID
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get load-balancers

```text
List load balancers

Usage:
  zsvirt get load-balancers [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for load-balancers
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get long-jobs

```text
List background jobs

Usage:
  zsvirt get long-jobs [name] [flags]

Aliases:
  long-jobs, long-job, jobs, job

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for long-jobs
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get management-nodes

```text
List management nodes

Usage:
  zsvirt get management-nodes [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for management-nodes
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get nics

```text
List VM network interfaces

Usage:
  zsvirt get nics [flags]

Aliases:
  nics, nic, vm-nics

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for nics
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset
      --vm string                  Filter by VM name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get port-forwarding-rules

```text
List port forwarding rules

Usage:
  zsvirt get port-forwarding-rules [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for port-forwarding-rules
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get port-groups

```text
List port groups

Usage:
  zsvirt get port-groups [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for port-groups
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset
      --vswitch string             Filter by the exact parent vSwitch UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get primary-storages

```text
List primary storage

Usage:
  zsvirt get primary-storages [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for primary-storages
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get roles

```text
List identity roles

Usage:
  zsvirt get roles [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for roles
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get security-group-rules

```text
List security group rules

Usage:
  zsvirt get security-group-rules [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for security-group-rules
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --security-group string      Filter by security group name or UUID
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get security-groups

```text
List security groups

Usage:
  zsvirt get security-groups [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for security-groups
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get snapshot-groups

```text
List volume snapshot groups

Usage:
  zsvirt get snapshot-groups [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for snapshot-groups
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get snapshots

```text
List volume snapshots

Usage:
  zsvirt get snapshots [name] [flags]

Aliases:
  snapshots, snapshot, snap

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for snapshots
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get tags

```text
List resource tag patterns

Usage:
  zsvirt get tags [name] [flags]

Aliases:
  tags, tag

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for tags
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get user-tags

```text
List user tag bindings

Usage:
  zsvirt get user-tags [tag] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for user-tags
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --resource string            Filter by an exact resource UUID
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get vips

```text
List virtual IPs

Usage:
  zsvirt get vips [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for vips
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get virtual-router-offerings

```text
List virtual router offerings

Usage:
  zsvirt get virtual-router-offerings [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for virtual-router-offerings
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get virtual-routers

```text
List virtual routers

Usage:
  zsvirt get virtual-routers [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for virtual-routers
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get volume-backups

```text
List volume backups

Usage:
  zsvirt get volume-backups [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for volume-backups
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get vrouter-route-entries

```text
List virtual-router route entries

Usage:
  zsvirt get vrouter-route-entries [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for vrouter-route-entries
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --route-table string         Filter by route table name or UUID
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get vrouter-route-tables

```text
List virtual-router routing tables

Usage:
  zsvirt get vrouter-route-tables [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for vrouter-route-tables
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
      --pagination                 Include pagination metadata
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get vswitches

```text
List virtual switches

Usage:
  zsvirt get vswitches [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for vswitches
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt get zones

```text
List zones

Usage:
  zsvirt get zones [name] [flags]

Flags:
      --all-pages                  Fetch all pages; --limit is the page size
      --count                      Return only the number of matching records
      --fields strings             Select comma-separated output fields
      --group-by string            Keep the first resource per distinct output field value
  -h, --help                       help for zones
  -l, --limit int                  Maximum rows to return, or page size with --all-pages
  -q, --q stringArray              Query condition (repeatable)
      --reply-with-count           Include the total number of matching records
      --request-timeout duration   Deadline for all queries and pages (default 30s)
      --sort string                Sort results by field, for example +uuid
  -s, --start int                  Starting output offset

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt global-config

```text
Change an exact global configuration key

Usage:
  zsvirt global-config [command]

Available Commands:
  set         Set an exact key and verify its value privately

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for global-config

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt global-config [command] --help" for more information about a command.
```

## zsvirt global-config set

```text
Set an exact key and verify its value privately

Usage:
  zsvirt global-config set <category.name> [flags]

Flags:
      --dry-run                    Preview the key without writing or printing its value
      --fields strings             Select configuration key or operation columns in table output
  -h, --help                       help for set
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --value string               New configuration value
      --value-stdin                Read the exact UTF-8 value from stdin
  -y, --yes                        Confirm the configuration update

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt help

```text
Help provides help for any command in the application.
Simply type zsvirt help [path to command] for full details.

Usage:
  zsvirt help [command] [flags]

Flags:
  -h, --help   help for help

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt host

```text
Manage hosts

Usage:
  zsvirt host [command]

Available Commands:
  add-kvm     Add a KVM host to a cluster

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for host

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt host [command] --help" for more information about a command.
```

## zsvirt host add-kvm

```text
Add a KVM host to a cluster

Usage:
  zsvirt host add-kvm <name> [flags]

Flags:
      --cluster string             KVM cluster name or UUID
  -d, --description string         Host description
      --dry-run                    Verify the host and cluster scope without writing
      --fields strings             Select safe host or operation columns in table output
  -h, --help                       help for add-kvm
      --management-ip string       Management IPv4 address or hostname
      --password-file string       Read the SSH password from a local file
      --password-stdin             Read the SSH password from standard input
      --request-timeout duration   Deadline for lookup, task and readback (default 30m0s)
      --resource-uuid string       New host UUID (generated when omitted)
      --ssh-port int               SSH port (default 22)
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags
      --username string            SSH username (default "root")
      --uuid-only                  Require an exact cluster UUID
  -y, --yes                        Confirm adding the host

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt image

```text
Manage image backup storage copies

Usage:
  zsvirt image [command]

Available Commands:
  create-from-snapshot Create a data volume template from a snapshot
  create-from-volume   Create a data volume template from a volume
  recover              recover an image and verify its inventory
  sync                 Sync the selected ImageStore's image metadata

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for image

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt image [command] --help" for more information about a command.
```

## zsvirt image create-from-snapshot

```text
Create a data volume template from a snapshot

Usage:
  zsvirt image create-from-snapshot <name-or-uuid> [flags]

Flags:
      --backup-storage strings     Destination backup storage names or UUIDs
  -d, --description string         New template description
      --dry-run                    Verify scope without writing
      --fields strings             Select image or operation columns in table output
  -h, --help                       help for create-from-snapshot
      --name string                New template name
      --request-timeout duration   Deadline for lookup, task and readback (default 30m0s)
      --require-backup-storage     Require explicit storage (always required for snapshots) (default true)
      --resource-uuid string       New image UUID (generated when omitted)
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm template creation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt image create-from-volume

```text
Create a data volume template from a volume

Usage:
  zsvirt image create-from-volume <name-or-uuid> [flags]

Flags:
      --backup-storage strings     Destination backup storage names or UUIDs
  -d, --description string         New template description
      --dry-run                    Verify scope without writing
      --fields strings             Select image or operation columns in table output
  -h, --help                       help for create-from-volume
      --name string                New template name
      --request-timeout duration   Deadline for lookup, task and readback (default 30m0s)
      --require-backup-storage     Require explicit storage (always required for snapshots)
      --resource-uuid string       New image UUID (generated when omitted)
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --user-tag strings           User tags
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm template creation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt image recover

```text
recover an image and verify its inventory

Usage:
  zsvirt image recover <name-or-uuid> [flags]

Flags:
      --backup-storage strings     Backup storage names or UUIDs (all eligible copies when omitted)
      --dry-run                    Verify the selected image and backup storage scope without writing
      --fields strings             Select image or operation columns in table output
  -h, --help                       help for recover
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require UUIDs for image and storage selectors
  -y, --yes                        Confirm the image action

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt image sync

```text
Sync the selected ImageStore's image metadata

Usage:
  zsvirt image sync <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the ImageStore scope without writing
      --fields strings             Select image or operation columns in table output
  -h, --help                       help for sync
      --image-storage string       Exact ImageStore name or UUID when the image has multiple copies
      --request-timeout duration   Deadline for lookup, sync task and readback (default 5m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm syncing metadata for the entire ImageStore

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance

```text
Manage virtual machine instances

Usage:
  zsvirt instance [command]

Available Commands:
  attach-iso         Insert an ISO into a VM CD-ROM
  attach-port-group  Attach a VM to a native port group
  attach-volume      Attach a data volume to an exact VM
  backup             Back up a VM and its eligible volumes
  clone              Clone a VM and read back the new instance and its disks
  create-from-backup Create a new VM from a backup group
  detach-iso         Eject an ISO from a VM CD-ROM
  detach-port-group  Detach a VM network adapter from a native port group
  detach-volume      Detach a data volume from an exact VM
  migrate            Migrate a running VM to another host
  migrate-storage    Migrate VM disks to a candidate primary storage
  pause              Pause one VM and report its API operation result
  recover            Recover one VM and report its API operation result
  restart            Restart one VM and report its API operation result
  resume             Resume one VM and report its API operation result
  revert-backup      Restore the original VM from a backup group
  start              Start one VM and report its API operation result
  stop               Stop one VM and report its API operation result
  update             Update one VM and report its API operation result

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for instance
  -y, --yes              Confirm the action on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt instance [command] --help" for more information about a command.
```

## zsvirt instance attach-iso

```text
Insert an ISO into a VM CD-ROM

Usage:
  zsvirt instance attach-iso <vm-name-or-uuid> [flags]

Flags:
      --cdrom string               Exact CD-ROM UUID
      --dry-run                    Read back the proposed media change without writing
      --fields strings             Select CD-ROM or operation columns in table output
  -h, --help                       help for attach-iso
      --iso string                 ISO image name or UUID
      --request-timeout duration   Deadline for lookup, API job and readback (default 2m0s)
      --uuid-only                  Require exact VM, CD-ROM and ISO identities
  -y, --yes                        Confirm the ISO change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance attach-port-group

```text
Attach a VM to a native port group

Usage:
  zsvirt instance attach-port-group <vm-uuid> [flags]

Aliases:
  attach-port-group, attach-l3

Flags:
      --driver-type string         Request a NIC driver supported by the platform
      --dry-run                    Verify targets without writing
      --fields strings             Select NIC binding or operation columns in table output
  -h, --help                       help for attach-port-group
      --l3-network string          Basic L3 or native port group name or UUID for compatibility
      --mac string                 Request a custom unicast MAC address
      --port-group string          Exact parent port group UUID
      --request-timeout duration   Deadline for lookups, submission and readback (default 2m0s)
      --static-ip string           Request a static IPv4 or IPv6 address
      --uuid-only                  Return the exact device operation result in JSON
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the network binding change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance attach-volume

```text
Attach a data volume to an exact VM

Usage:
  zsvirt instance attach-volume <vm-name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
      --fields strings             Select volume or operation columns in table output
  -h, --help                       help for attach-volume
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require an exact volume UUID
      --volume string              Data volume name or UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance backup

```text
Back up a VM and its eligible volumes

Usage:
  zsvirt instance backup <name-or-uuid> [flags]

Flags:
      --backup-storage string      Backup storage name or UUID
  -d, --description string         Backup description
      --dry-run                    Verify identities and readiness without writing
      --fields strings             Select backup, VM or operation columns in table output
  -h, --help                       help for backup
      --mode string                Backup mode (auto, full or incremental)
      --name string                Backup name
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
      --resource-uuid string       UUID of the new volume backup or VM backup group
      --uuid-only                  Require exact source and storage UUIDs
  -y, --yes                        Confirm the backup operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance clone

```text
Clone a VM and read back the new instance and its disks

Usage:
  zsvirt instance clone <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the selected target without writing
      --fields strings             Select VM or operation columns in table output
      --full                       Include attached data volumes in the clone
  -h, --help                       help for clone
      --name string                Name of the new VM
      --request-timeout duration   Deadline for lookup, submission, polling and readback (default 30m0s)
      --strategy string            Clone strategy (InstantStart or CreateStopped) (default "InstantStart")
      --uuid-only                  Require exact UUIDs for existing resources
  -y, --yes                        Confirm this VM operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance create-from-backup

```text
Create a new VM from a backup group

Usage:
  zsvirt instance create-from-backup <group-uuid> [flags]

Flags:
      --backup-storage string      Backup storage name or UUID
      --cluster string             Destination cluster UUID
      --cpu int                    CPU count instead of a compute offering
  -d, --description string         New VM description
      --dry-run                    Verify identities and readiness without writing
      --fields strings             Select backup, VM or operation columns in table output
  -h, --help                       help for create-from-backup
      --instance-offering string   Compute offering name or UUID
      --l3-network strings         Basic L3 network or native port group names or UUIDs
      --memory string              Memory size to use with --cpu
      --name string                New VM name
      --no-network                 Create the restored VM without NICs
      --port-group strings         Native port group names or UUIDs
      --primary-storage string     Destination root primary storage UUID
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
      --resource-uuid string       UUID of the new VM
      --strategy string            VM creation strategy (InstantStart or CreateStopped) (default "InstantStart")
  -y, --yes                        Confirm the backup operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance detach-iso

```text
Eject an ISO from a VM CD-ROM

Usage:
  zsvirt instance detach-iso <vm-name-or-uuid> [flags]

Flags:
      --cdrom string               Exact CD-ROM UUID
      --dry-run                    Read back the proposed media change without writing
      --fields strings             Select CD-ROM or operation columns in table output
  -h, --help                       help for detach-iso
      --iso string                 ISO image name or UUID
      --request-timeout duration   Deadline for lookup, API job and readback (default 2m0s)
      --uuid-only                  Require exact VM, CD-ROM and ISO identities
  -y, --yes                        Confirm the ISO change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance detach-port-group

```text
Detach a VM network adapter from a native port group

Usage:
  zsvirt instance detach-port-group <vm-uuid> [flags]

Aliases:
  detach-port-group, detach-l3

Flags:
      --dry-run                    Verify targets without writing
      --fields strings             Select NIC binding or operation columns in table output
  -h, --help                       help for detach-port-group
      --l3-network string          Basic L3 or native port group name or UUID for compatibility
      --nic string                 Exact NIC UUID to detach
      --port-group string          Exact parent port group UUID
      --request-timeout duration   Deadline for lookups, submission and readback (default 2m0s)
      --uuid-only                  Return the exact device operation result in JSON
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the network binding change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance detach-volume

```text
Detach a data volume from an exact VM

Usage:
  zsvirt instance detach-volume <vm-name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
      --fields strings             Select volume or operation columns in table output
  -h, --help                       help for detach-volume
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require an exact volume UUID
      --volume string              Data volume name or UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance migrate

```text
Migrate a running VM to another host

Usage:
  zsvirt instance migrate <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the selected target without writing
      --fields strings             Select VM or operation columns in table output
  -h, --help                       help for migrate
      --host string                Destination host name or UUID
      --request-timeout duration   Deadline for lookup, submission, polling and readback (default 30m0s)
      --uuid-only                  Require exact UUIDs for existing resources
  -y, --yes                        Confirm this VM operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance migrate-storage

```text
Migrate VM disks to a candidate primary storage

Usage:
  zsvirt instance migrate-storage <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the selected target without writing
      --fields strings             Select VM or operation columns in table output
  -h, --help                       help for migrate-storage
      --host string                Optional destination host name or UUID
      --primary-storage string     Destination primary storage name or UUID
      --request-timeout duration   Deadline for lookup, submission, polling and readback (default 30m0s)
      --uuid-only                  Require exact UUIDs for existing resources
      --with-data-volumes          Include attached data volumes (default true)
      --with-snapshots             Include snapshots of migrated volumes (default true)
  -y, --yes                        Confirm this VM operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance pause

```text
Pause one VM and report its API operation result

Usage:
  zsvirt instance pause <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a pause without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for pause
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance recover

```text
Recover one VM and report its API operation result

Usage:
  zsvirt instance recover <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a recover without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for recover
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance restart

```text
Restart one VM and report its API operation result

Usage:
  zsvirt instance restart <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a restart without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for restart
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance resume

```text
Resume one VM and report its API operation result

Usage:
  zsvirt instance resume <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a resume without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for resume
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance revert-backup

```text
Restore the original VM from a backup group

Usage:
  zsvirt instance revert-backup <group-uuid> [flags]

Flags:
      --backup-storage string      Backup storage name or UUID
      --dry-run                    Verify identities and readiness without writing
      --fields strings             Select backup, VM or operation columns in table output
  -h, --help                       help for revert-backup
      --instance string            Required UUID of the stopped VM whose disks will be overwritten
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
  -y, --yes                        Confirm the backup operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance start

```text
Start one VM and report its API operation result

Usage:
  zsvirt instance start <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a start without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for start
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance stop

```text
Stop one VM and report its API operation result

Usage:
  zsvirt instance stop <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview a stop without sending a write request
      --fields strings             Select VM columns in table output
  -h, --help                       help for stop
      --request-timeout duration   Deadline for target lookup, submission and API job polling (default 2m0s)
      --stop-ha                    Completely shut down an HA VM (default true)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt instance update

```text
Update one VM and report its API operation result

Usage:
  zsvirt instance update <name-or-uuid> [flags]

Flags:
      --cpu int                     New number of vCPUs (1-1024)
      --default-l3-network string   Attached basic L3 or native port group name or UUID
      --default-port-group string   Exact UUID of an attached native port group
  -d, --description string          New VM description
      --dry-run                     Preview a update without sending a write request
      --fields strings              Select VM columns in table output
      --guest-os-type string        Guest operating system type
  -h, --help                        help for update
      --memory string               New memory size in bytes or binary units
      --name string                 New VM name
      --platform string             VM platform (Linux, Windows, Other, Paravirtualization, WindowsVirtio)
      --request-timeout duration    Deadline for target lookup, submission and API job polling (default 2m0s)
      --reserved-memory string      New reserved memory in bytes or binary units (0 to clear)
      --uuid-only                   Require an exact UUID
      --vswitch string              Exact parent vSwitch UUID for the default port group
  -y, --yes                         Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt job

```text
Manage background jobs

Usage:
  zsvirt job [command]

Available Commands:
  clean       Clean a Canceling background job
  resume      Resume a Suspended background job

Flags:
      --dry-run   Preview without contacting the server
  -h, --help      help for job

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt job [command] --help" for more information about a command.
```

## zsvirt job clean

```text
Clean a Canceling background job

Usage:
  zsvirt job clean <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview without contacting the server
  -h, --help                       help for clean
      --request-timeout duration   Deadline for lookup, API job and readback (default 2m0s)
      --uuid-only                  Require exact UUID without name fallback
  -y, --yes                        Confirm the long job action

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt job resume

```text
Resume a Suspended background job

Usage:
  zsvirt job resume <name-or-uuid> [flags]

Flags:
      --dry-run                    Preview without contacting the server
  -h, --help                       help for resume
      --request-timeout duration   Deadline for lookup, API job and readback (default 2m0s)
      --uuid-only                  Require exact UUID without name fallback
  -y, --yes                        Confirm the long job action

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt l2-network

```text
Change cluster membership for a vSwitch or standalone L2 VLAN

Usage:
  zsvirt l2-network [command]

Available Commands:
  attach-cluster attach-cluster for a vSwitch or standalone L2 VLAN and read it back
  detach-cluster detach-cluster for a vSwitch or standalone L2 VLAN and read it back

Flags:
      --dry-run          Verify the selected scope without writing
      --fields strings   Select columns in table output
  -h, --help             help for l2-network

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt l2-network [command] --help" for more information about a command.
```

## zsvirt l2-network attach-cluster

```text
attach-cluster for a vSwitch or standalone L2 VLAN and read it back

Usage:
  zsvirt l2-network attach-cluster <name-or-uuid> [flags]

Flags:
      --cluster string             Cluster name or UUID
  -h, --help                       help for attach-cluster
      --l2-provider-type string    L2 provider type (defaults to the server choice)
      --request-timeout duration   Deadline for queries, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the vSwitch operation

Global Flags:
      --context string        Use a saved context for this command
      --dry-run               Verify the selected scope without writing
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --fields strings        Select columns in table output
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt l2-network detach-cluster

```text
detach-cluster for a vSwitch or standalone L2 VLAN and read it back

Usage:
  zsvirt l2-network detach-cluster <name-or-uuid> [flags]

Flags:
      --cluster string             Cluster name or UUID
  -h, --help                       help for detach-cluster
      --request-timeout duration   Deadline for queries, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the vSwitch operation

Global Flags:
      --context string        Use a saved context for this command
      --dry-run               Verify the selected scope without writing
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --fields strings        Select columns in table output
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt l3-network

```text
Manage basic L3 networks and native port groups

Usage:
  zsvirt l3-network [command]

Available Commands:
  add-dns           Add a DNS server
  add-host-route    Add an IPv4 host route
  add-ip-range      Add an IPv4 or IPv6 interval or CIDR on a verified L3 network
  remove-dns        Remove a DNS server
  remove-host-route Remove an IPv4 host route

Flags:
      --dry-run          Verify the selected scope without writing
      --fields strings   Select columns in table output
  -h, --help             help for l3-network

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt l3-network [command] --help" for more information about a command.
```

## zsvirt l3-network add-dns

```text
Add a DNS server

Usage:
  zsvirt l3-network add-dns <name-or-uuid> [flags]

Flags:
      --dns string                 DNS address or IPv4 route prefix, according to the action
  -h, --help                       help for add-dns
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID for a native port group
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --dry-run               Verify the selected scope without writing
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --fields strings        Select columns in table output
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt l3-network add-host-route

```text
Add an IPv4 host route

Usage:
  zsvirt l3-network add-host-route <name-or-uuid> [flags]

Flags:
  -h, --help                       help for add-host-route
      --nexthop string             Required IPv4 next-hop address
      --prefix string              DNS address or IPv4 route prefix, according to the action
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID for a native port group
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --dry-run               Verify the selected scope without writing
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --fields strings        Select columns in table output
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt l3-network add-ip-range

```text
Add an IPv4 or IPv6 interval or CIDR on a verified L3 network

Usage:
  zsvirt l3-network add-ip-range <name-or-uuid> [flags]

Flags:
      --address-mode string        IPv6 mode (Stateful-DHCP, Stateless-DHCP or SLAAC)
      --cidr string                Canonical IPv4 or IPv6 network CIDR
  -d, --description string         IP range description
      --end-ip string              Last address in an explicit interval
      --gateway string             Gateway for explicit intervals or an IPv4 CIDR
  -h, --help                       help for add-ip-range
      --name string                Required IP range name
      --netmask string             IPv4 subnet mask
      --prefix-len int             Prefix length for an explicit IPv6 interval
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --resource-uuid string       New UUID for a single range (generated when omitted)
      --start-ip string            First address in an explicit interval
      --system-tag strings         System tags for the L3 network
      --tag strings                Existing tag pattern UUIDs to attach to the L3 network
      --type string                IP range type (Normal or AddressPool) (default "Normal")
      --user-tag strings           User tags to add to the L3 network
      --vswitch string             Exact parent vSwitch UUID for a native port group
  -y, --yes                        Confirm the IP range change

Global Flags:
      --context string        Use a saved context for this command
      --dry-run               Verify the selected scope without writing
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --fields strings        Select columns in table output
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt l3-network remove-dns

```text
Remove a DNS server

Usage:
  zsvirt l3-network remove-dns <name-or-uuid> [flags]

Flags:
      --dns string                 DNS address or IPv4 route prefix, according to the action
  -h, --help                       help for remove-dns
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID for a native port group
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --dry-run               Verify the selected scope without writing
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --fields strings        Select columns in table output
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt l3-network remove-host-route

```text
Remove an IPv4 host route

Usage:
  zsvirt l3-network remove-host-route <name-or-uuid> [flags]

Flags:
  -h, --help                       help for remove-host-route
      --prefix string              DNS address or IPv4 route prefix, according to the action
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID for a native port group
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --dry-run               Verify the selected scope without writing
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --fields strings        Select columns in table output
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt load-balancer

```text
Manage listener backend NICs

Usage:
  zsvirt load-balancer [command]

Aliases:
  load-balancer, lb

Available Commands:
  add-nic     Change one listener backend NIC and read back membership
  remove-nic  Change one listener backend NIC and read back membership

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for load-balancer

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt load-balancer [command] --help" for more information about a command.
```

## zsvirt load-balancer add-nic

```text
Change one listener backend NIC and read back membership

Usage:
  zsvirt load-balancer add-nic <listener> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select listener, backend NIC or operation columns in table output
  -h, --help                       help for add-nic
      --load-balancer string       Optional exact parent load balancer UUID
      --nic string                 Exact backend NIC UUID
      --request-timeout duration   Deadline for lookups, job and readback (default 2m0s)
      --uuid-only                  Require an exact listener UUID
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the backend NIC change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt load-balancer remove-nic

```text
Change one listener backend NIC and read back membership

Usage:
  zsvirt load-balancer remove-nic <listener> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select listener, backend NIC or operation columns in table output
  -h, --help                       help for remove-nic
      --load-balancer string       Optional exact parent load balancer UUID
      --nic string                 Exact backend NIC UUID
      --request-timeout duration   Deadline for lookups, job and readback (default 2m0s)
      --uuid-only                  Require an exact listener UUID
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the backend NIC change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt login

```text
Log in or save credentials for a context

Usage:
  zsvirt login [endpoint] [flags]

Flags:
      --access-key-id string       Access key ID for request signing
      --access-key-secret string   Access key secret for request signing
      --access-key-secret-stdin    Read a UTF-8 access key secret from stdin until EOF
      --ak string                  Alias for --access-key-id
      --context-name string        Name for the saved context (default: endpoint)
  -h, --help                       help for login
      --no-switch                  Save credentials without changing the default context
  -p, --password string            Account password
      --password-stdin             Read a UTF-8 password from stdin until EOF without saving it
      --save-password              Save the password in the private configuration file (default true)
      --sk string                  Alias for --access-key-secret
  -u, --username string            Account name

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt logout

```text
Revoke the saved session and clear selected credentials

Usage:
  zsvirt logout [flags]

Flags:
  -h, --help                       help for logout
      --local                      Clear local credentials without making a remote request
      --request-timeout duration   Deadline for revocation and configuration update (default 30s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt monitor

```text
Read cloud capacity and host load

Usage:
  zsvirt monitor [command]

Available Commands:
  usage       Show allocation capacity and sampled host load

Flags:
  -h, --help   help for monitor

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt monitor [command] --help" for more information about a command.
```

## zsvirt monitor usage

```text
Show allocation capacity and sampled host load

Usage:
  zsvirt monitor usage [flags]

Flags:
  -h, --help                       help for usage
      --request-timeout duration   Deadline for all reads (default 30s)
      --section string             Report section (all, capacity or load) (default "all")

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt port-forwarding

```text
Manage port-forwarding NIC bindings

Usage:
  zsvirt port-forwarding [command]

Aliases:
  port-forwarding, pf

Available Commands:
  attach      attach a port-forwarding NIC and read back its binding
  detach      detach a port-forwarding NIC and read back its binding

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for port-forwarding

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt port-forwarding [command] --help" for more information about a command.
```

## zsvirt port-forwarding attach

```text
attach a port-forwarding NIC and read back its binding

Usage:
  zsvirt port-forwarding attach <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select service, NIC or operation columns in table output
  -h, --help                       help for attach
      --nic string                 Exact NIC UUID for the binding
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require an exact resource UUID
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the binding change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt port-forwarding detach

```text
detach a port-forwarding NIC and read back its binding

Usage:
  zsvirt port-forwarding detach <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select service, NIC or operation columns in table output
  -h, --help                       help for detach
      --nic string                 Expected exact NIC UUID (defaults to the current binding)
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require an exact resource UUID
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the binding change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt port-group

```text
Manage settings of native port groups

Usage:
  zsvirt port-group [command]

Available Commands:
  add-dns           Add a DNS server
  add-host-route    Add an IPv4 host route
  add-ip-range      Add an IPv4 or IPv6 interval or CIDR on a verified port group
  remove-dns        Remove a DNS server
  remove-host-route Remove an IPv4 host route

Flags:
  -h, --help   help for port-group

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt port-group [command] --help" for more information about a command.
```

## zsvirt port-group add-dns

```text
Add a DNS server

Usage:
  zsvirt port-group add-dns <port-group-uuid> [flags]

Flags:
      --dns string                 DNS address or IPv4 route prefix, according to the action
      --dry-run                    Verify the selected scope without writing
      --fields strings             Select port group or operation columns in table output
  -h, --help                       help for add-dns
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt port-group add-host-route

```text
Add an IPv4 host route

Usage:
  zsvirt port-group add-host-route <port-group-uuid> [flags]

Flags:
      --dry-run                    Verify the selected scope without writing
      --fields strings             Select port group or operation columns in table output
  -h, --help                       help for add-host-route
      --nexthop string             Required IPv4 next-hop address
      --prefix string              DNS address or IPv4 route prefix, according to the action
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt port-group add-ip-range

```text
Add an IPv4 or IPv6 interval or CIDR on a verified port group

Usage:
  zsvirt port-group add-ip-range <port-group-uuid> [flags]

Flags:
      --address-mode string        IPv6 mode (Stateful-DHCP, Stateless-DHCP or SLAAC)
      --cidr string                Canonical IPv4 or IPv6 network CIDR
  -d, --description string         IP range description
      --dry-run                    Verify the selected scope without writing
      --end-ip string              Last address in an explicit interval
      --fields strings             Select IP range or operation columns in table output
      --gateway string             Gateway for explicit intervals or an IPv4 CIDR
  -h, --help                       help for add-ip-range
      --name string                Required IP range name
      --netmask string             IPv4 subnet mask
      --prefix-len int             Prefix length for an explicit IPv6 interval
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --resource-uuid string       New UUID for a single range (generated when omitted)
      --start-ip string            First address in an explicit interval
      --system-tag strings         System tags for the L3 network
      --tag strings                Existing tag pattern UUIDs to attach to the L3 network
      --type string                IP range type (Normal or AddressPool) (default "Normal")
      --user-tag strings           User tags to add to the L3 network
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the IP range change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt port-group remove-dns

```text
Remove a DNS server

Usage:
  zsvirt port-group remove-dns <port-group-uuid> [flags]

Flags:
      --dns string                 DNS address or IPv4 route prefix, according to the action
      --dry-run                    Verify the selected scope without writing
      --fields strings             Select port group or operation columns in table output
  -h, --help                       help for remove-dns
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt port-group remove-host-route

```text
Remove an IPv4 host route

Usage:
  zsvirt port-group remove-host-route <port-group-uuid> [flags]

Flags:
      --dry-run                    Verify the selected scope without writing
      --fields strings             Select port group or operation columns in table output
  -h, --help                       help for remove-host-route
      --prefix string              DNS address or IPv4 route prefix, according to the action
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the L3 network setting change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt primary-storage

```text
Manage primary-storage

Usage:
  zsvirt primary-storage [command]

Aliases:
  primary-storage, ps

Available Commands:
  add-local      Add LocalStorage storage and verify its inventory
  add-nfs        Add NFS storage and verify its inventory
  attach-cluster attach primary-storage and verify the result
  detach-cluster detach primary-storage and verify the result

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for primary-storage

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt primary-storage [command] --help" for more information about a command.
```

## zsvirt primary-storage add-local

```text
Add LocalStorage storage and verify its inventory

Usage:
  zsvirt primary-storage add-local <name> [flags]

Flags:
  -d, --description string         Storage description
      --dry-run                    Verify the storage scope without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for add-local
      --request-timeout duration   Deadline for lookup, provisioning and readback (default 15m0s)
      --resource-uuid string       New storage UUID (generated when omitted)
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --type string                Native storage type
      --url string                 Storage path or NFS export
      --user-tag strings           User tags
      --uuid-only                  Require a Zone UUID
  -y, --yes                        Confirm adding storage
      --zone string                Zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt primary-storage add-nfs

```text
Add NFS storage and verify its inventory

Usage:
  zsvirt primary-storage add-nfs <name> [flags]

Flags:
  -d, --description string         Storage description
      --dry-run                    Verify the storage scope without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for add-nfs
      --request-timeout duration   Deadline for lookup, provisioning and readback (default 15m0s)
      --resource-uuid string       New storage UUID (generated when omitted)
      --system-tag strings         System tags
      --tag strings                Existing tag UUIDs
      --type string                Native storage type
      --url string                 Storage path or NFS export
      --user-tag strings           User tags
      --uuid-only                  Require a Zone UUID
  -y, --yes                        Confirm adding storage
      --zone string                Zone name or UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt primary-storage attach-cluster

```text
attach primary-storage and verify the result

Usage:
  zsvirt primary-storage attach-cluster <name-or-uuid> [flags]

Flags:
      --cluster string             Target cluster name or UUID
      --dry-run                    Verify resource identities without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for attach-cluster
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt primary-storage detach-cluster

```text
detach primary-storage and verify the result

Usage:
  zsvirt primary-storage detach-cluster <name-or-uuid> [flags]

Flags:
      --cluster string             Target cluster name or UUID
      --dry-run                    Verify resource identities without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for detach-cluster
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt role

```text
Manage direct account role grants

Usage:
  zsvirt role [command]

Available Commands:
  attach-account attach-account a native role and read it back
  detach-account detach-account a native role and read it back

Flags:
  -h, --help   help for role

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt role [command] --help" for more information about a command.
```

## zsvirt role attach-account

```text
attach-account a native role and read it back

Usage:
  zsvirt role attach-account <role-name-or-uuid> [flags]

Flags:
      --account string             Account name or UUID to bind
      --dry-run                    Verify scope without writing
  -h, --help                       help for attach-account
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt role detach-account

```text
detach-account a native role and read it back

Usage:
  zsvirt role detach-account <role-name-or-uuid> [flags]

Flags:
      --account string             Account name or UUID to bind
      --dry-run                    Verify scope without writing
  -h, --help                       help for detach-account
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt sandbox

```text
Create, inspect and operate tenant sandboxes

Usage:
  zsvirt sandbox [flags]
  zsvirt sandbox [command]

Available Commands:
  cancel      Cancel the specified execution
  connect     Check the existing guest connection and protocol version
  create      Create a sandbox from an approved template
  destroy     Request sandbox reclamation
  events      Stream execution events as NDJSON in all output modes
  exec        Execute argv in the guest and report its result
  execution   Read the retained execution result and stderr
  get         Read the recorded sandbox metadata
  list        List one page of visible sandboxes
  read        Emit verified raw file bytes on stdout in all output modes
  wait        Wait for the guest protocol handshake
  write       Write a file atomically from raw stdin

Flags:
      --endpoint string      Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
  -h, --help                 help for sandbox
      --request-key string   Stable idempotency key for the write intent
      --timeout duration     Maximum time for the command, including waits (default 2m0s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt sandbox [command] --help" for more information about a command.
```

## zsvirt sandbox cancel

```text
Cancel the specified execution

Usage:
  zsvirt sandbox cancel SANDBOX EXECUTION [flags]

Flags:
      --dry-run   Preview locally without credentials, stdin or a request
  -h, --help      help for cancel
      --yes       Confirm the specified tenant write

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox connect

```text
Check the existing guest connection and protocol version

Usage:
  zsvirt sandbox connect SANDBOX [flags]

Flags:
  -h, --help   help for connect

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox create

```text
Create a sandbox from an approved template

Usage:
  zsvirt sandbox create TEMPLATE [flags]

Flags:
      --dry-run            Preview locally without credentials, stdin or a request
  -h, --help               help for create
      --reference string   Tenant search label for the instance
      --ttl-seconds int    Absolute time to live in seconds (1–3600) (default 900)
      --yes                Confirm the specified tenant write

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox destroy

```text
Request sandbox reclamation

Usage:
  zsvirt sandbox destroy SANDBOX [flags]

Flags:
      --dry-run   Preview locally without credentials, stdin or a request
  -h, --help      help for destroy
      --wait      Read back reclamation after acceptance
      --yes       Confirm the specified tenant write

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox events

```text
Stream execution events as NDJSON in all output modes

Usage:
  zsvirt sandbox events SANDBOX EXECUTION [flags]

Flags:
      --after uint   Last processed event cursor
  -h, --help         help for events

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox exec

```text
Execute argv in the guest and report its result

Usage:
  zsvirt sandbox exec SANDBOX -- PROGRAM [ARG...] [flags]

Flags:
      --detach    Return the execution identity without waiting
      --dry-run   Preview locally without credentials, stdin or a request
  -h, --help      help for exec
      --yes       Confirm the specified tenant write

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox execution

```text
Read the retained execution result and stderr

Usage:
  zsvirt sandbox execution SANDBOX EXECUTION [flags]

Flags:
  -h, --help   help for execution

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox get

```text
Read the recorded sandbox metadata

Usage:
  zsvirt sandbox get SANDBOX [flags]

Flags:
  -h, --help   help for get

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox list

```text
List one page of visible sandboxes

Usage:
  zsvirt sandbox list [flags]

Flags:
  -h, --help               help for list
      --limit int          Maximum rows in this page (1–100) (default 50)
      --reference string   Filter by exact tenant reference
      --start int          Zero-based offset of the page

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox read

```text
Emit verified raw file bytes on stdout in all output modes

Usage:
  zsvirt sandbox read SANDBOX NAME [flags]

Flags:
  -h, --help   help for read

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox wait

```text
Wait for the guest protocol handshake

Usage:
  zsvirt sandbox wait SANDBOX [flags]

Flags:
  -h, --help   help for wait

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt sandbox write

```text
Write a file atomically from raw stdin

Usage:
  zsvirt sandbox write SANDBOX NAME [flags]

Flags:
      --dry-run   Preview locally without credentials, stdin or a request
  -h, --help      help for write
      --yes       Confirm the specified tenant write

Global Flags:
      --context string        Use a saved context for this command
      --endpoint string       Tenant API origin (defaults to ZSVIRT_SANDBOX_ENDPOINT)
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --request-key string    Stable idempotency key for the write intent
      --timeout duration      Maximum time for the command, including waits (default 2m0s)
      --version               Show zsvirt version
```

## zsvirt security-group

```text
Manage security group relationships and rules

Usage:
  zsvirt security-group [command]

Aliases:
  security-group, sg

Available Commands:
  add-nic           Change a security group association and verify it
  add-rule          Change one security group rule and independently read it back
  attach-port-group Change a security group association and verify it
  delete-rule       Change one security group rule and independently read it back
  detach-port-group Change a security group association and verify it
  remove-nic        Change a security group association and verify it

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for security-group

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt security-group [command] --help" for more information about a command.
```

## zsvirt security-group add-nic

```text
Change a security group association and verify it

Usage:
  zsvirt security-group add-nic <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select group, association or operation columns in table output
  -h, --help                       help for add-nic
      --nic string                 Exact VM NIC UUID
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require exact UUIDs for resource selectors
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the security group association

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt security-group add-rule

```text
Change one security group rule and independently read it back

Usage:
  zsvirt security-group add-rule <name-or-uuid> [flags]

Flags:
      --action string                  Rule action (ACCEPT or DROP) (default "ACCEPT")
      --cidr string                    Match a CIDR prefix
  -d, --description string             Rule description
      --dry-run                        Verify scope without writing
      --end-port int                   Last TCP or UDP port (inclusive)
      --fields strings                 Select rule, security group or operation columns in table output
  -h, --help                           help for add-rule
      --ip-version int                 IP family (4 or 6) (default 4)
      --priority int                   Insert at a positive priority or append (-1) (default -1)
      --protocol string                Protocol (TCP, UDP, ICMP or ALL)
      --remote-security-group string   Remote security group name or UUID
      --request-timeout duration       Deadline for lookup, job and readback (default 2m0s)
      --start-port int                 First TCP or UDP port (inclusive)
      --state string                   Rule state (Enabled or Disabled) (default "Enabled")
      --type string                    Traffic direction (Ingress or Egress)
      --uuid-only                      Require exact UUIDs for resource selectors
  -y, --yes                            Confirm the security group rule change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt security-group attach-port-group

```text
Change a security group association and verify it

Usage:
  zsvirt security-group attach-port-group <name-or-uuid> [flags]

Aliases:
  attach-port-group, attach-l3

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select group, association or operation columns in table output
  -h, --help                       help for attach-port-group
      --l3-network string          Basic L3 network or native port group name or UUID
      --port-group string          Native port group name or UUID
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require exact UUIDs for resource selectors
      --vswitch string             Optional exact parent vSwitch UUID
  -y, --yes                        Confirm the security group association

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt security-group delete-rule

```text
Change one security group rule and independently read it back

Usage:
  zsvirt security-group delete-rule <rule-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select rule, security group or operation columns in table output
  -h, --help                       help for delete-rule
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --security-group string      Optional expected exact owner security group UUID
      --uuid-only                  Require exact UUIDs for resource selectors
  -y, --yes                        Confirm the security group rule change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt security-group detach-port-group

```text
Change a security group association and verify it

Usage:
  zsvirt security-group detach-port-group <name-or-uuid> [flags]

Aliases:
  detach-port-group, detach-l3

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select group, association or operation columns in table output
  -h, --help                       help for detach-port-group
      --l3-network string          Basic L3 network or native port group name or UUID
      --port-group string          Native port group name or UUID
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require exact UUIDs for resource selectors
      --vswitch string             Optional exact parent vSwitch UUID
  -y, --yes                        Confirm the security group association

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt security-group remove-nic

```text
Change a security group association and verify it

Usage:
  zsvirt security-group remove-nic <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify scope without writing
      --fields strings             Select group, association or operation columns in table output
  -h, --help                       help for remove-nic
      --nic string                 Exact VM NIC UUID
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require exact UUIDs for resource selectors
      --vm string                  Optional exact owner VM UUID
  -y, --yes                        Confirm the security group association

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt skill

```text
Install or export a bundled ZSVirt Skill

Usage:
  zsvirt skill [command]

Available Commands:
  export      Export a ZIP for local WorkBuddy Skill import
  install     Install the selected Skill or preview its destination

Flags:
  -h, --help          help for skill
      --name string   Bundled Skill (zsvirt-operations or zsvirt-sandbox) (default "zsvirt-operations")

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt skill [command] --help" for more information about a command.
```

## zsvirt skill export

```text
Export a ZIP for local WorkBuddy Skill import

Usage:
  zsvirt skill export [flags]

Flags:
      --agent string   Import target (default "workbuddy")
      --dry-run        Preview the archive destination without writing
      --file string    Path to a new ZIP file
  -h, --help           help for export

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --name string           Bundled Skill (zsvirt-operations or zsvirt-sandbox) (default "zsvirt-operations")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt skill install

```text
Install the selected Skill or preview its destination

Usage:
  zsvirt skill install [flags]

Flags:
      --agent string     Agent (codex, claude-code, cursor, copilot, deepcode or custom)
      --dest string      Override the destination's Skill parent directory
      --dry-run          Check the destination without writing
  -h, --help             help for install
      --project string   Existing project folder for project scope
      --replace          Back up the existing directory and install the bundled version
      --scope string     Installation scope (user or project) (default "user")

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --name string           Bundled Skill (zsvirt-operations or zsvirt-sandbox) (default "zsvirt-operations")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt snapshot

```text
Manage volume snapshots and VM snapshot groups

Usage:
  zsvirt snapshot [command]

Available Commands:
  create       Create a snapshot of one volume
  create-group Create a VM snapshot group
  revert       Revert a stopped or unattached volume to one snapshot
  revert-group Restore a stopped VM from a snapshot group

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for snapshot

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt snapshot [command] --help" for more information about a command.
```

## zsvirt snapshot create

```text
Create a snapshot of one volume

Usage:
  zsvirt snapshot create <volume-name-or-uuid> [flags]

Flags:
  -d, --description string         Snapshot description
      --dry-run                    Verify target identities without writing
      --fields strings             Select snapshot or operation columns in table output
  -h, --help                       help for create
      --name string                Name of the new snapshot or group
      --request-timeout duration   Deadline for lookup, API job and readback (default 2m0s)
      --resource-uuid string       Optional UUID for the new snapshot or group
      --system-tag strings         System tags
      --tag strings                Tag UUIDs
      --user-tag strings           User tags
      --uuid-only                  Require an exact target UUID
  -y, --yes                        Confirm the snapshot operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt snapshot create-group

```text
Create a VM snapshot group

Usage:
  zsvirt snapshot create-group <instance-name-or-uuid> [flags]

Flags:
  -d, --description string         Snapshot description
      --dry-run                    Verify target identities without writing
      --fields strings             Select snapshot or operation columns in table output
  -h, --help                       help for create-group
      --name string                Name of the new snapshot or group
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
      --resource-uuid string       Optional UUID for the new snapshot or group
      --system-tag strings         System tags
      --tag strings                Tag UUIDs
      --user-tag strings           User tags
      --uuid-only                  Require an exact target UUID
      --with-memory                Include VM memory
  -y, --yes                        Confirm the snapshot operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt snapshot revert

```text
Revert a stopped or unattached volume to one snapshot

Usage:
  zsvirt snapshot revert <snapshot-name-or-uuid> [flags]

Flags:
      --dry-run                    Verify target identities without writing
      --fields strings             Select snapshot or operation columns in table output
  -h, --help                       help for revert
      --request-timeout duration   Deadline for lookup, API job and readback (default 2m0s)
      --uuid-only                  Require an exact target UUID
      --volume string              Expected parent volume UUID
  -y, --yes                        Confirm the snapshot operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt snapshot revert-group

```text
Restore a stopped VM from a snapshot group

Usage:
  zsvirt snapshot revert-group <group-uuid> [flags]

Flags:
      --dry-run                    Verify target identities without writing
      --fields strings             Select snapshot or operation columns in table output
  -h, --help                       help for revert-group
      --instance string            Expected VM UUID
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
  -y, --yes                        Confirm the snapshot operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update

```text
Update resource properties

Usage:
  zsvirt update [command]

Available Commands:
  account           update a native account and read it back
  account-group     update a native account group and read it back
  backup-storage    update backup-storage and verify the result
  cluster           update a cluster and verify its scope
  disk-offering     Update disk-offering metadata and verify its inventory
  eip               update a eip and verify its inventory
  host              update a host and verify its inventory
  image             update an image and verify its inventory
  instance          Update one VM and report its API operation result
  instance-offering Update instance-offering metadata and verify its inventory
  l3-network        update a basic L3 network or native port group
  port-group        Update port group metadata on its verified vSwitch
  primary-storage   update primary-storage and verify the result
  role              update a native role and read it back
  security-group    update a security-group and verify its inventory
  vip               update a vip and verify its inventory
  volume            Update volume metadata and verify its inventory
  vswitch           update a native vSwitch and read it back
  zone              update a zone and verify its scope

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for update

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt update [command] --help" for more information about a command.
```

## zsvirt update account

```text
update a native account and read it back

Usage:
  zsvirt update account <name-or-uuid> [flags]

Flags:
  -d, --description string         New description
      --dry-run                    Verify scope without writing
      --fields strings             Select resource or operation columns in table output
  -h, --help                       help for account
      --name string                New name
      --old-password-file string   Read the old password for a password change
      --password-file string       Read the password from a local file
      --password-stdin             Read the new password exactly through EOF
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --state string               Account state (Enabled, Disabled or Staled)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update account-group

```text
update a native account group and read it back

Usage:
  zsvirt update account-group <name-or-uuid> [flags]

Flags:
  -d, --description string         Group description (an empty string clears it)
      --dry-run                    Verify the group scope without writing
      --fields strings             Select resource or operation columns in table output
  -h, --help                       help for account-group
      --name string                New group name
      --request-timeout duration   Deadline for lookups, tasks and readback (default 2m0s)
      --uuid-only                  Require an exact group UUID
  -y, --yes                        Confirm the account group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update backup-storage

```text
update backup-storage and verify the result

Usage:
  zsvirt update backup-storage <name-or-uuid> [flags]

Aliases:
  backup-storage, bs, image-storage

Flags:
  -d, --description string         New storage description
      --dry-run                    Verify resource identities without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for backup-storage
      --name string                New storage name
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update cluster

```text
update a cluster and verify its scope

Usage:
  zsvirt update cluster <name-or-uuid> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify the requested scope without writing
      --fields strings             Select resource or operation columns in table output
  -h, --help                       help for cluster
      --name string                New resource name
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the topology change
      --zone string                Parent zone name or UUID (required for creation)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update disk-offering

```text
Update disk-offering metadata and verify its inventory

Usage:
  zsvirt update disk-offering <name-or-uuid> [flags]

Flags:
  -d, --description string         New description
      --dry-run                    Verify scope without writing
      --fields strings             Select resource or operation columns in table output
  -h, --help                       help for disk-offering
      --name string                New name
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the metadata update

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update eip

```text
update a eip and verify its inventory

Usage:
  zsvirt update eip <name-or-uuid> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
      --fields strings             Select service or operation columns in table output
  -h, --help                       help for eip
      --name string                New resource name
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update host

```text
update a host and verify its inventory

Usage:
  zsvirt update host <name-or-uuid> [flags]

Flags:
      --cluster string             Expected cluster name or UUID
  -d, --description string         New host description
      --dry-run                    Verify the host and cluster scope without writing
      --fields strings             Select safe host or operation columns in table output
  -h, --help                       help for host
      --management-ip string       New management IPv4 address or hostname
      --name string                New host name
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the host operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update image

```text
update an image and verify its inventory

Usage:
  zsvirt update image <name-or-uuid> [flags]

Flags:
      --architecture string        Image architecture
  -d, --description string         New image description
      --dry-run                    Verify the selected image and backup storage scope without writing
      --fields strings             Select image or operation columns in table output
      --format string              Image format
      --guest-os-type string       Guest operating system type
  -h, --help                       help for image
      --media-type string          Image media type
      --name string                New image name
      --platform string            Image platform
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --system                     Set the system image flag
      --uuid-only                  Require UUIDs for image and storage selectors
      --virtio                     Set VirtIO support
  -y, --yes                        Confirm the image action

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update instance

```text
Update one VM and report its API operation result

Usage:
  zsvirt update instance <name-or-uuid> [flags]

Flags:
      --cpu int                     New number of vCPUs (1-1024)
      --default-l3-network string   Attached basic L3 or native port group name or UUID
      --default-port-group string   Exact UUID of an attached native port group
  -d, --description string          New VM description
      --dry-run                     Preview a update without sending a write request
      --fields strings              Select VM columns in table output
      --guest-os-type string        Guest operating system type
  -h, --help                        help for instance
      --memory string               New memory size in bytes or binary units
      --name string                 New VM name
      --platform string             VM platform (Linux, Windows, Other, Paravirtualization, WindowsVirtio)
      --request-timeout duration    Deadline for target lookup, submission and API job polling (default 2m0s)
      --reserved-memory string      New reserved memory in bytes or binary units (0 to clear)
      --uuid-only                   Require an exact UUID
      --vswitch string              Exact parent vSwitch UUID for the default port group
  -y, --yes                         Confirm the operation on the selected VM

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update instance-offering

```text
Update instance-offering metadata and verify its inventory

Usage:
  zsvirt update instance-offering <name-or-uuid> [flags]

Flags:
      --allocator-strategy string   New host allocation strategy
  -d, --description string          New description
      --dry-run                     Verify scope without writing
      --fields strings              Select resource or operation columns in table output
  -h, --help                        help for instance-offering
      --name string                 New name
      --request-timeout duration    Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                   Require an exact UUID
  -y, --yes                         Confirm the metadata update

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update l3-network

```text
update a basic L3 network or native port group

Usage:
  zsvirt update l3-network <name-or-uuid> [flags]

Flags:
      --category string            Network category (Private, Public or System)
  -d, --description string         Port group description
      --dns-domain string          Port group DNS domain
      --dry-run                    Verify the selected scope without writing
      --fields strings             Select port group or operation columns in table output
  -h, --help                       help for l3-network
      --name string                New port group name
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --system                     Set system network classification
      --vswitch string             Exact parent vSwitch UUID for a native port group (inferred when omitted)
  -y, --yes                        Confirm the port group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update port-group

```text
Update port group metadata on its verified vSwitch

Usage:
  zsvirt update port-group <uuid> [flags]

Flags:
      --category string            Network category (Private, Public or System)
  -d, --description string         Port group description
      --dns-domain string          Port group DNS domain
      --dry-run                    Verify the selected scope without writing
      --fields strings             Select port group or operation columns in table output
  -h, --help                       help for port-group
      --name string                New port group name
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --system                     Set system network classification
      --vswitch string             Exact parent vSwitch UUID
  -y, --yes                        Confirm the port group operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update primary-storage

```text
update primary-storage and verify the result

Usage:
  zsvirt update primary-storage <name-or-uuid> [flags]

Aliases:
  primary-storage, ps

Flags:
  -d, --description string         New storage description
      --dry-run                    Verify resource identities without writing
      --fields strings             Select storage or operation columns in table output
  -h, --help                       help for primary-storage
      --name string                New storage name
      --request-timeout duration   Deadline for lookup, task and readback (default 15m0s)
      --url string                 New primary storage path or export
      --uuid-only                  Require exact UUIDs
  -y, --yes                        Confirm the storage operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update role

```text
update a native role and read it back

Usage:
  zsvirt update role <name-or-uuid> [flags]

Flags:
  -d, --description string         New description
      --dry-run                    Verify scope without writing
      --fields strings             Select resource or operation columns in table output
  -h, --help                       help for role
      --name string                New name
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --statements-file string     JSON array of native role statements; on update replaces the full set
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the identity operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update security-group

```text
update a security-group and verify its inventory

Usage:
  zsvirt update security-group <name-or-uuid> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
      --fields strings             Select service or operation columns in table output
  -h, --help                       help for security-group
      --name string                New resource name
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update vip

```text
update a vip and verify its inventory

Usage:
  zsvirt update vip <name-or-uuid> [flags]

Flags:
  -d, --description string         Resource description
      --dry-run                    Verify scope without writing
      --fields strings             Select service or operation columns in table output
  -h, --help                       help for vip
      --name string                New resource name
      --request-timeout duration   Deadline for lookup, job and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the service operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update volume

```text
Update volume metadata and verify its inventory

Usage:
  zsvirt update volume <name-or-uuid> [flags]

Flags:
  -d, --description string         New description
      --dry-run                    Verify scope without writing
      --fields strings             Select resource or operation columns in table output
  -h, --help                       help for volume
      --name string                New name
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require an exact UUID
  -y, --yes                        Confirm the metadata update

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update vswitch

```text
update a native vSwitch and read it back

Usage:
  zsvirt update vswitch <name-or-uuid> [flags]

Aliases:
  vswitch, l2-network

Flags:
  -d, --description string         vSwitch description
      --dry-run                    Verify scope without writing
      --fields strings             Select vSwitch or operation columns in table output
  -h, --help                       help for vswitch
      --name string                New vSwitch name
      --request-timeout duration   Deadline for queries, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the vSwitch operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt update zone

```text
update a zone and verify its scope

Usage:
  zsvirt update zone <name-or-uuid> [flags]

Flags:
      --default                    Set the default zone flag
  -d, --description string         Resource description
      --dry-run                    Verify the requested scope without writing
      --fields strings             Select resource or operation columns in table output
  -h, --help                       help for zone
      --name string                New resource name
      --request-timeout duration   Deadline for lookup, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for existing resource selectors
  -y, --yes                        Confirm the topology change

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt version

```text
Show zsvirt version

Usage:
  zsvirt version [flags]

Flags:
  -h, --help   help for version

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt volume

```text
Manage data volumes

Usage:
  zsvirt volume [command]

Available Commands:
  attach      Attach a data volume to an exact VM
  backup      Create a volume backup
  detach      Detach a data volume from an exact VM
  recover     Recover a data volume still in Deleted status
  resize      Grow a data volume or the root volume of a stopped VM

Flags:
      --dry-run          Preview the action without writing
      --fields strings   Select columns in table output
  -h, --help             help for volume

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt volume [command] --help" for more information about a command.
```

## zsvirt volume attach

```text
Attach a data volume to an exact VM

Usage:
  zsvirt volume attach <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
      --fields strings             Select volume or operation columns in table output
  -h, --help                       help for attach
      --instance string            Exact VM UUID
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require an exact volume UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt volume backup

```text
Create a volume backup

Usage:
  zsvirt volume backup <name-or-uuid> [flags]

Flags:
      --backup-storage string      Backup storage name or UUID
  -d, --description string         Backup description
      --dry-run                    Verify identities and readiness without writing
      --fields strings             Select backup, VM or operation columns in table output
  -h, --help                       help for backup
      --mode string                Backup mode (auto, full or incremental)
      --name string                Backup name
      --request-timeout duration   Deadline for lookup, API job and readback (default 30m0s)
      --resource-uuid string       UUID of the new volume backup or VM backup group
      --uuid-only                  Require exact source and storage UUIDs
  -y, --yes                        Confirm the backup operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt volume detach

```text
Detach a data volume from an exact VM

Usage:
  zsvirt volume detach <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
      --fields strings             Select volume or operation columns in table output
  -h, --help                       help for detach
      --instance string            Exact VM UUID
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require an exact volume UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt volume recover

```text
Recover a data volume still in Deleted status

Usage:
  zsvirt volume recover <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
      --fields strings             Select volume or operation columns in table output
  -h, --help                       help for recover
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --uuid-only                  Require an exact volume UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt volume resize

```text
Grow a data volume or the root volume of a stopped VM

Usage:
  zsvirt volume resize <name-or-uuid> [flags]

Flags:
      --dry-run                    Verify the intended change without writing
      --fields strings             Select volume or operation columns in table output
  -h, --help                       help for resize
      --instance string            Exact owning VM UUID for root volume resize
      --request-timeout duration   Deadline for lookup, submission and readback (default 2m0s)
      --size string                Positive size in bytes or using a binary suffix, for example 20G
      --uuid-only                  Require an exact volume UUID
  -y, --yes                        Confirm the data volume operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt vswitch

```text
Change native vSwitch cluster membership

Usage:
  zsvirt vswitch [command]

Available Commands:
  attach-cluster attach-cluster a native vSwitch and read it back
  detach-cluster detach-cluster a native vSwitch and read it back

Flags:
  -h, --help   help for vswitch

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt vswitch [command] --help" for more information about a command.
```

## zsvirt vswitch attach-cluster

```text
attach-cluster a native vSwitch and read it back

Usage:
  zsvirt vswitch attach-cluster <name-or-uuid> [flags]

Flags:
      --cluster string             Cluster name or UUID
      --dry-run                    Verify scope without writing
      --fields strings             Select vSwitch, cluster or operation columns in table output
  -h, --help                       help for attach-cluster
      --l2-provider-type string    L2 provider type (defaults to the server choice)
      --request-timeout duration   Deadline for queries, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the vSwitch operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt vswitch detach-cluster

```text
detach-cluster a native vSwitch and read it back

Usage:
  zsvirt vswitch detach-cluster <name-or-uuid> [flags]

Flags:
      --cluster string             Cluster name or UUID
      --dry-run                    Verify scope without writing
      --fields strings             Select vSwitch, cluster or operation columns in table output
  -h, --help                       help for detach-cluster
      --request-timeout duration   Deadline for queries, task and readback (default 2m0s)
      --uuid-only                  Require UUIDs for resource selectors
  -y, --yes                        Confirm the vSwitch operation

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt wait

```text
Wait for a resource state

Usage:
  zsvirt wait [command]

Available Commands:
  image       Wait for a image state
  instance    Wait for a VM state
  long-job    Wait for a background job state
  volume      Wait for a volume state

Flags:
  -h, --help   help for wait

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version

Use "zsvirt wait [command] --help" for more information about a command.
```

## zsvirt wait image

```text
Wait for a image state

Usage:
  zsvirt wait image <name-or-uuid> [flags]

Flags:
      --for string          Required state or status
  -h, --help                help for image
      --interval duration   Polling interval (default 5s)
      --progress            Print state changes to stderr
      --timeout duration    Maximum time for lookup and polling (default 10m0s)
      --uuid-only           Require an exact UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt wait instance

```text
Wait for a VM state

Usage:
  zsvirt wait instance <name-or-uuid> [flags]

Flags:
      --for string          Required state
  -h, --help                help for instance
      --interval duration   Polling interval (default 5s)
      --progress            Print state changes to stderr
      --timeout duration    Maximum time for lookup and polling (default 10m0s)
      --uuid-only           Require an exact UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt wait long-job

```text
Wait for a background job state

Usage:
  zsvirt wait long-job <name-or-uuid> [flags]

Aliases:
  long-job, job, longjob

Flags:
      --for string          Required state (default "Succeeded")
  -h, --help                help for long-job
      --interval duration   Polling interval (default 5s)
      --progress            Print state changes to stderr
      --timeout duration    Maximum time for lookup and polling (default 10m0s)
      --uuid-only           Require an exact UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt wait volume

```text
Wait for a volume state

Usage:
  zsvirt wait volume <name-or-uuid> [flags]

Flags:
      --for string          Required state or status
  -h, --help                help for volume
      --interval duration   Polling interval (default 5s)
      --progress            Print state changes to stderr
      --timeout duration    Maximum time for lookup and polling (default 10m0s)
      --uuid-only           Require an exact UUID

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
  -o, --output string         Output format (table|json|yaml|text) (default "table")
      --version               Show zsvirt version
```

## zsvirt zql

```text
Run read-only ZQL and print the JSON result sets

Usage:
  zsvirt zql <statement> [flags]

Flags:
  -h, --help                       help for zql
  -o, --output string              Output format (json) (default "json")
      --request-timeout duration   Deadline for the ZQL request (default 2m0s)

Global Flags:
      --context string        Use a saved context for this command
      --error-format string   Error diagnostics on stderr (text|json) (default "text")
      --version               Show zsvirt version
```
