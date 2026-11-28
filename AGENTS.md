# AGENTS.md

## Build and test

Use the Go toolchain on `PATH` (on the current macOS workstation it is `/opt/homebrew/bin/go`).

```bash
go test ./...
go test -race ./...
go vet ./...
go build ./...
```

Run the same four checks in `things-cloud-sdk/` after SDK changes. The server defaults to port `8080`.

Environment variables:

- `PORT`: HTTP port.
- `HOST`: address to listen on; every address by default, `127.0.0.1` in single-user mode.
- `THINGS_EMAIL`, `THINGS_PASSWORD`: one Things Cloud account for single-user mode (`single_user.go`), where every request acts as it without an `Authorization` header and OAuth is off. Set both or neither.
- `DATA_DIR`: SQLite and credential-key directory (default `data/`).
- `JWT_SECRET`: base64 JWT signing key; generated when absent.
- `CREDENTIALS_SECRET`: durable high-entropy secret used to derive the AES key for Things passwords at rest. When absent, the server creates `DATA_DIR/credentials.key` with mode `0600`.
- `ALLOWED_EMAILS`: comma-separated Things Cloud accounts that may sign in; any other is refused before its credentials reach Things Cloud.
- `READ_ONLY`: `true` registers only the read tools and refuses every write.
- `WRITE_TOOLS`: comma-separated write tools to register alongside the read tools, such as `things_create_task,things_edit_item`; unset registers them all. A name that isn't a write tool, or setting it with `READ_ONLY`, stops the server at startup.
- `TZ`: IANA time zone whose calendar day is "today" for schedules and Today lists (for example `America/New_York`); UTC when unset. The binary embeds the zone database.
- `THINGS_DEBUG`: SDK debug logging, which still logs the bodies of a history's calls (to-dos and their notes).

## Architecture and safety invariants

The single-package Go MCP server is in `main.go`, `oauth.go`, and `landing.go`. Requests authenticate with Basic credentials or OAuth bearer tokens, or in single-user mode act as the configured account. `UserManager` creates a per-account `ThingsMCP`; the cache binds an account to a digest of the authenticated credentials, never just an email address.

Key SDK types from `github.com/arthursoares/things-cloud-sdk`:

- `Task.CreationDate` is `time.Time`; `ScheduledDate`, `DeadlineDate`, and `CompletionDate` are pointers.
- `TaskType`: `0` task, `1` project, `2` heading. `TaskStatus`: `0` pending, `2` canceled, `3` completed.
- `TaskSchedule`: `0` inbox, `1` anytime, `2` someday. `Task.StartBucket`: `0` default, `1` tonight (wire field `sb`).

Every operation for one account holds that account's `opMu` for the complete sync, validation, handler, and write lifecycle. Do not narrow this lock: history cursors and the in-memory task graph must advance atomically.

Synchronization is fail-closed:

- Resolve and use the history key returned by `Verify`; never select the numerically largest history.
- Initial load builds a candidate history and state, then swaps both only after every page and event validates.
- Incremental sync uses a cloned cursor and applies a fully validated delta atomically.
- Never automatically fall back to a full rebuild after an incremental error.
- Reject unknown schema versions, business-entity kinds, actions, malformed payloads, cursor regression, and no-progress pagination. Versioned `Settings<digits>` records are the explicit exception: they are account metadata and must be ignored so settings-only version bumps cannot block the task graph.

Writes continue to use the unofficial Things Cloud endpoint so the server remains remote and multi-user. Preserve these safeguards:

- Validate all item envelopes, UUIDs, relationships, dates, and destructive confirmations before POST.
- Active task lists inherit container state: a pending child of a completed, canceled, or trashed heading/project is not active and must not appear in default, Today, Upcoming, overview, or diagnostic active counts. Direct show/project-detail tools may still expose the child's raw status for inspection.
- Creating or moving a task/heading requires every destination heading/project in its container chain to be pending and outside Trash; reject inactive destinations before POST.
- A transport failure or malformed response after POST is an uncertain commit. Reconcile by reading the authoritative history; never retry that POST automatically.
- After a confirmed commit, apply the exact validated events and server head locally so a successful write cannot be reported as a false failure.
- Leave setting up, stopping and scheduling repeats to the Things apps. Refuse a `recurrence` argument on create and edit, and any edit of a template or of a task with a non-null `rp`. A status change to an instance writes only the instance when its template repeats on a schedule (`rr.tp` 0). When the template repeats after completion (`rr.tp` 1), completing or canceling an open instance also writes the template's `acrd` (today in `TZ`) and `tir` (the next start date, from `nextAfterCompletion`) in the same commit, and reopening a done one writes both as null, as the apps do (`repeatUpdate`). Refuse the rest: a template that can't be read, is trashed or isn't pending; a rule with a count (`rc`) or an end (`ed`) before the next date; trashing or restoring such an instance; a repeating project.
- `things_edit_item`'s `repeat` changes an instance's rule to every N units after completion and writes only the template, as the apps do (`ruleChange`): its `md` and whole `rr`, with `tp` 1 and the new `fa` and `fu` (and `of` `[]` when the unit changes) and the rest kept. A to-do still open needs nothing more, but a rule that was on a schedule also gets `tir` null; with none open, `tir` is `acrd` under the new rule. Refuse a change to a schedule, a repeat together with a status change, a schedule with none open, a rule with a count or an end, a start before the deadline at least as long as the new interval, and a repeat it can't read.
- Permanent area, tag, and checklist deletion requires `confirm=true`.

OAuth persistence encrypts Things passwords with AES-GCM and stores refresh-token hashes only. Startup migrates legacy plaintext rows. Never log credentials, response bodies that may contain credentials, encryption keys, or bearer tokens. A Things Cloud history key is a bearer token: Things Cloud serves a history's items and takes commits to it with the key alone, no password. Name a history by `thingscloud.HistoryFingerprint(key)` in logs, errors and diagnoses (diagnoses are kept and shared by URL); the SDK redacts keys from its errors and retry log, and `THINGS_DEBUG` dumps leave out the Authorization header and every body outside a history. If encrypted rows exist but the key is missing, startup must fail rather than generate an unrecoverable replacement.

## MCP tools

There are 23 tools. All tool definitions are registered in `main.go`. Every tool must declare `RawOutputSchema`, return schema-conforming `structuredContent` in the `{ "data": ... }` envelope, and keep a JSON text fallback for older clients. Keep tool descriptions, parameters, destructive/read-only annotations, `landing.go`, and this file synchronized.

Before modifying tool definitions, review the current MCP builder guidance for naming, parameter descriptions, enums, output structure, and behavioral annotations. Handlers follow `func (t *ThingsMCP) handle<Name>(ctx, req) (*mcp.CallToolResult, error)` and are registered through `wrap()`. `things_diagnose` is the exception because it creates a fresh read-only diagnostic client from the request credentials.

Use `errResult(msg)` for tool errors and `jsonResult(v)` for successful structured results. Validate referenced UUIDs and options before constructing a write. Diagnostic metadata lives in `diagStepDefs`; `addSkippedSteps` records later steps after a failure, and diagnostic JSON uses camelCase keys.

## Wire format

Writes use abbreviated fields such as `tt`, `nt`, `st`, `dd`, and `sb`. Notes require CRC32 metadata. Date-only schedule and deadline fields are timezone-agnostic. Recurrence uses template-plus-instance entities: templates hold `rr` and `icsd`; visible instances hold `rt` referencing the template. A reminder is `ato`, seconds after midnight of the scheduled day `sr`; Things has no reminder date (`rmd` is a repeat rule's migration date, so never write it), so a reminder needs a scheduled day and goes when the task loses its day. Recurrence templates must remain hidden from normal read-tool results. A rule's `tp` is 0 for a repeat on a schedule and 1 for one after completion. The apps make each occurrence's to-do on its day, moving the template's next date (`tir`, `icsd`) and count (`icc`), and completing an occurrence before its to-do exists does the same. Completing, canceling, reopening, trashing or moving an existing to-do writes only that to-do, unless it repeats after completion: then a status change also writes the template's `acrd` (the local date it was done) and `tir` (the next start date: `acrd` plus `fa` units of `fu`, a month or year ending at its last day when shorter, plus `ts`, zero or negative days before the deadline when the template has deadlines). A rule switched to after completion keeps its schedule's `of`, which the apps ignore. A rule change in the apps writes the template's `md` and every key of `rr` (`ed` only with no count `rc`), keeping `ia` and `sr` for a change to after completion; with a to-do open that is all, except that a rule leaving a schedule also writes `tir` null, and with none open it writes `tir` from `acrd` under the new rule. A change between schedules recomputes `ia`, `sr`, `icsd` and `tir`, and makes the to-do of a due occurrence in the same commit. The apps write `rp` as null; a task with a non-null `rp` holds a rule this server does not read and is left alone (`Task.ModernRepeater`).

`parseDate()` accepts RFC3339 first and then `YYYY-MM-DD`. Date filters are exclusive. Output dates use ISO 8601 and omit zero-value years.

## Live validation and deployment

Do not use a deployed MCP tool to test uncommitted local code. Prefer the fake Things Cloud integration server in the test suite. Production checks must be read-only unless the user explicitly authorizes a write to a disposable account.

Before any deployment that migrates OAuth data:

1. Back up `oauth.db` together with its WAL/SHM files while the service is stopped, or use SQLite's online backup mechanism.
2. Confirm the credential key is durable and has mode `0600`.
3. Cross-compile, copy the binary, restart the user service, and verify health plus a read-only MCP call.
4. Retain the database backup and matching credential key for rollback.

Use `THINGS_BASIC_AUTH` for local curl examples; never place an email/password or encoded credential in source files, shell history, or logs.

The production service runs as the `wenbo` user service `things-mcp` on `wenbo@e.wenbo.io`, with its binary and working directory under `/home/wenbo/things-cloud-mcp` and MCP port `28063`. Cross-compile with `GOOS=linux GOARCH=amd64`, copy a staged binary, preserve a consistent OAuth database plus the matching credential key, and restart with `systemctl --user restart things-mcp`. Never replace the production binary before the rollback artifacts are verified.

OAuth 2.1 uses PKCE. Persistent state is in `DATA_DIR/oauth.db`; endpoints include `/authorize`, `/token`, `/register`, and `/.well-known/oauth-*`.

Feature worktrees belong under `.Codex/worktrees/`.
