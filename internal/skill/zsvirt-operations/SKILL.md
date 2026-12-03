---
name: zsvirt-operations
description: Operate a ZSVirt manager with zsvirt or its PowerShell module. Use for inventory, resource relationships, capacity, task state and authorized resource changes. CLI development and tenant Sandbox use different workflows.
metadata:
  version: "1.0.0"
---

# ZSVirt operations

Check `zsvirt version -o json`, the installed command's `--help`, and the saved contexts with `zsvirt config contexts -o json`. Select the endpoint and context the user authorized. Use `zsvirt --context <context> doctor -o json --error-format json` for a connection or permissions check. Use the user-approved CA and stdin credential options for login. Keep configuration, raw manager responses and secrets out of shared logs and Git.

## Inventory and identity

- Use `get <resources>` with `--all-pages` and explicit `--fields` when the whole result set matters. Follow supported filters from command help. Preserve numeric capacity in bytes, the original unit and the sample time.
- Use `describe instance`, `describe volume` and `describe long-job` for exact details. An ambiguous name requires an exact UUID. An empty result, a missing field and an access error have different meanings.
- Use `get vswitches`, `get port-groups` and `describe nic` to distinguish the vSwitch, native port group, backing L2 network, NIC and VM. For network mutations, verify the parent and resource identities in the same context. Configuration readback and data-plane health require separate observations.

## Changes and recovery

Use `-o json --error-format json` in scripts. Parse stdout, stderr and the exit status independently. Preview with `--dry-run` and use `--uuid-only` when offered. After confirming the proposed target and action with the user, pass `--yes` for the single authorized write.

Check the returned task and read the resource at the exact UUID. Use `wait instance`, `wait volume`, `wait image` or `wait long-job` where appropriate. Task completion, resource state and guest readiness are separate conditions. On a timeout or an unknown outcome, read the same resource, relationships and any task before deciding if another write is needed.

## PowerShell

Use native `ZSVirt` cmdlets with an explicit connection object. Use pipeline objects from the same connection. Preview changes with `-WhatIf` and follow `ShouldProcess` confirmation. Import the compatibility module explicitly when the user requests PowerCLI-style commands. Use `Get-Help` to verify parameters, and read the underlying resource again after a change.
