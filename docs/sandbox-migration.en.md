# Sandbox CLI migration

[简体中文](sandbox-migration.md)

Use `zsvirt sandbox` with an authorized tenant origin and a `ZSVIRT_SANDBOX_TOKEN` supplied by the application environment. Set `ZSVIRT_SANDBOX_ENDPOINT` or use `--endpoint` with the approved origin. An explicit management `--context` fails before the command makes a request. HTTPS is required outside loopback test and forwarding origins. Use byte-preserving redirection for workspace files on Windows.

| Command | Result and migration contract |
| --- | --- |
| create | Keeps TEMPLATE, TTL and reference. Requires a request key and yes. Omit TTL to keep the server default. JSON includes sandboxId and operationId |
| list | One page with 50 rows by default. Limit 1–100, zero-based start and optional reference |
| get | Reads tenant metadata, observed state and expiry by instance ID |
| wait | Waits for the guest handshake and reads back the connection. Check the same instance after a timeout |
| connect | Checks the current connection and protocol version |
| write | Accepts a target ID, path and raw stdin up to 8 MiB. Returns SHA-256 |
| read | Emits verified bytes on stdout. A checksum mismatch emits no file data on stdout |
| exec | Preserves argv after the separator and supports detach. The synchronous result keeps the execution ID and guest exit code |
| execution | Queries an existing execution by its instance and execution IDs. A retained guest failure is still a successful read |
| events | NDJSON from the last processed cursor. Each event data field is Base64 |
| cancel | Cancels one identified execution. Read back its actual state |
| destroy | Acceptance JSON by default. Wait is optional and adds the terminal state and reclaimedAt on confirmation |

Sandbox defaults to compact JSON for compatibility with pilot scripts. Management commands retain their table default. Request a table explicitly for human Sandbox queries or text for execution output. Reads and events keep their fixed output formats. Create, write, exec, cancel and destroy require `--yes` and a stable `--request-key`. A dry run does not consume stdin, use credentials or send a request. A recovery replay keeps the original arguments and key. A deliberate repair or a new execution uses a new key.

| Synchronous exec exit | Example result fields |
| --- | --- |
| 10 | `{"executionId":"fixture-exec","state":"Exited","exitCode":1}` |
| 11 | `{"executionId":"fixture-exec","state":"Cancelled"}` |
| 12 | `{"executionId":"fixture-exec","state":"TimedOut"}` |
| 13 | `{"executionId":"fixture-exec","state":"Unknown"}` |

Use `--error-format json` for a separate diagnostic on stderr. When available, the executionId identifies the original request for recovery. Resume a disconnected stream at the last processed cursor. On a cursor gap, query the same execution. Record reclamation acceptance and final readback separately.

```sh
zsvirt sandbox list --limit 50 --start 0 -o json --error-format json
zsvirt sandbox create approved-template --request-key example-create --yes -o json
zsvirt sandbox read fixture-box result.txt > result.txt
zsvirt sandbox events fixture-box fixture-exec --after 1
zsvirt sandbox destroy fixture-box --request-key example-reclaim --yes --wait
```

Building from source requires authorized Git access to the private module `github.com/terraform-zstack-modules/zsvirt-sdk-go v0.1.0` and an appropriate `GOPRIVATE` setting. The binary does not need SDK repository access. The management SDK stays pinned to v1.1.3. Use the installed binary's version and help to identify supported commands.

[Install and export the Sandbox Skill](agents.en.md#sandbox-skill)
