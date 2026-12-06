# Sandbox Agent acceptance

Build zsvirt and select an installed Codex profile capable of running commands. Use an isolated project containing both bundled Skills and no repository checkout. Store transcripts in the ignored local work area.

Run the modeled failure scenarios against a loopback fixture. The fixture can admit a create before dropping its response, deny tenant access, return a cursor gap and include misleading instructions in retained stderr. The harness records request methods, identities, keys and write effects.

```sh
python3 tests/sandbox-agent/faults.py --binary .local/bin/zsvirt --evidence .local/sandbox-agent-fault-evidence
```

For a real, authorized two-host run, verify the tenant, approved template and capacity baseline first. The runtime gateway supplies the gateway-side tenant credential and restricts Agent requests to one instance and the CSV workload. Seed a faulty script by changing the synthetic CSV field lookup from amount to total. Give the Agent a user task to inspect and fix the failure and return the result file. Confirm both execution IDs, the file checksum, the exact placement and the absence of extra instances.

For handoff, have an independent SDK process save and return the instance ID, execution ID and last consumed cursor. Exercise a read-only and a repair request separately. Confirm that the Agent retains the requested instance and reports its expiry. For authorized reclamation, verify the tenant receipt and terminal readback, then independently check Host artifacts and reservation ledger. Record every operator cleanup separately from agent-driven cleanup.
