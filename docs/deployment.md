# Debian deployment

The supplied files are templates, not an installed deployment:

- `.githooks/pre-commit` — checks the exact staged index.
- `.githooks/commit-msg` — local-only conventional-commit validation through commitlint (ADR 0010); not installed on the server.
- `deploy/post-receive` — serialized server-side push-to-`main` build and deployment.
- `deploy/monobot.service` — hardened systemd service.

Review and adapt paths, users, permissions, Go/linter versions, and branch names for the actual VPS. Do not install them or modify system configuration without explicit user approval.

## Target layout

```text
/srv/monobot/repo.git           bare deployment repository
/srv/monobot/sources/           temporary clean per-commit source trees
/srv/monobot/releases/<sha>/    successfully built binaries
/srv/monobot/current            atomic symlink to active binary
/srv/monobot/deploy.lock        whole-deployment lock
/etc/monobot/monobot.env        production secrets, not in Git
/var/lib/monobot/monobot.db     live SQLite state
/var/backups/monobot/           protected SQLite backups
```

The default template assumes the **same `monobot` user** runs the server hook and the systemd service. This gives deployment controlled access to the database without making financial data group/world-readable. SSH push access can use a restricted `git-shell` login and authorized key. Grant that identity only narrowly scoped sudo permission to stop/start/check `monobot.service`.

If a separate Git deployment user is required, explicitly design group/ACL permissions for the database, WAL/SHM, backups, environment file, and releases; do not simply loosen file modes. Update the template and this document together.

Recommended ownership/modes:

- `/etc/monobot/monobot.env`: root-controlled, readable only by root and `monobot` (for example `root:monobot`, `0640`).
- `/var/lib/monobot` and `/var/backups/monobot`: `monobot:monobot`, `0700`.
- Bare repository, sources, releases, lock, and current symlink: writable only by the deployment identity.

The service uses `UMask=0077` and `StateDirectoryMode=0700`; the hook uses `umask 077` before creating locks, source directories, releases, or backups.

## Development pre-commit hook

The hook exports `git checkout-index` into a private temporary directory and performs all checks against that staged content:

1. `gofmt` check over staged Go files.
2. `golangci-lint run ./...`.
3. `go build ./...`.

Thus an unstaged fix cannot make a broken staged commit pass, and unrelated unstaged files do not affect verification. Enable the hook path only after explicit approval:

```sh
git config core.hooksPath .githooks
```

A missing Go module or linter fails loudly. Do not weaken the hook by silently skipping checks.

Separately, `.githooks/commit-msg` validates commit messages with commitlint's conventional-commits config. It requires `npm ci` in the development checkout and fails loudly when commitlint is missing. Enabling `core.hooksPath` activates both hooks.

## Server deployment flow

For an update to `refs/heads/main`, `deploy/post-receive` is designed to:

1. Ignore other refs and refuse to **deploy** a branch deletion. A post-receive hook runs after the ref update and cannot reject/undo the deletion itself; use a separate pre-receive policy if deletion must be prohibited.
2. Acquire an exclusive `flock` for the entire deployment so concurrent pushes cannot mix source trees or activate releases out of order.
3. Create a fresh temporary source directory and populate it with `git archive` of the exact pushed commit. No persistent worktree or stale untracked files participate in builds.
4. Build from that source as the unprivileged deployment user.
5. Load the trusted production environment without printing it and require an explicit absolute `DATABASE_PATH`; no production fallback is allowed.
6. Skip a release already superseded by a newer `main` before affecting the service.
7. Back up an existing live SQLite database with SQLite's online `.backup` operation while the old service is still running.
8. Stop the service, ending the sole application writer before schema migration.
9. Run the new binary with `-migrate-only`.
10. Atomically point `current` at the new release binary, start the service, and check `is-active`.

A build, configuration, or backup failure occurs before service shutdown and leaves the running release untouched. A migration failure occurs **after shutdown**: the old release remains selected and the service deliberately remains stopped so an old binary cannot write against a potentially changed schema. Inspect migration state and restore a compatible backup before manually starting again. An activation/start failure also requires the documented recovery procedure.

## Installation checklist

After reviewing the templates and with explicit approval:

- Create the unprivileged `monobot` identity and required directories with the ownership model above.
- Install the recorded Go toolchain, `git`, `tar`, `flock` (util-linux), CGO build prerequisites if used, and SQLite CLI.
- Create `/etc/monobot/monobot.env` from `.env.example` with production values and restrictive permissions.
- Set `DATABASE_PATH=/var/lib/monobot/monobot.db` explicitly. The hook rejects an unset or relative production path.
- Initialize/populate the bare repository through user-approved Git commands.
- Install `deploy/post-receive` as the bare repository's executable `hooks/post-receive` after reviewing path variables.
- Install the systemd unit and configure only the specific stop/start/status sudo permissions required.
- Enable the service only after configuration and filesystem ownership are verified.

Do not paste the production token into shell history or a chat session.

## systemd operation

The service:

- starts after network-online;
- reads the protected environment file;
- executes `/srv/monobot/current` with `/var/lib/monobot` as working directory;
- creates state with mode `0700` and runs with `UMask=0077`;
- restarts on failure, not for a clean intentional stop;
- has no public listener.

Operational commands for the VPS administrator after installation:

```sh
systemctl status monobot
systemctl is-active monobot
journalctl -u monobot --since "1 hour ago"
```

Logs may contain financial metadata if code regresses; protect and review log access accordingly.

## Backup and restore

Backups must use SQLite-aware online backup (for example `sqlite3 ... .backup`) or the application's equivalent `VACUUM INTO` support. A plain `cp` of a live WAL-enabled database is not sufficient. Backup files and directories are private from creation through the hook's `umask 077`, not merely chmodded after data is written.

Before the first real deployment:

1. Create and verify a backup.
2. Confirm backup ownership and permissions.
3. Practice restoring to a separate path.
4. Run migration/read-only verification against the restored copy where practical.
5. Document retention and deletion of old financial backups.

## Migration failure and rollback

Before stopping the service, build/backup failures are non-disruptive. Once the service has been stopped for migration:

1. Do not blindly restart the old binary after a failed migration.
2. Inspect which `AutoMigrate` schema changes committed and whether the old schema remains compatible.
3. Restore the pre-deployment backup if required, with the service still stopped.
4. Select a compatible release through `current`.
5. Start the service and verify status and logs.
6. Let a later corrected deployment migrate again only after the database is consistent.

Release directories permit binary rollback, but database compatibility determines whether an old binary is safe. Never assume binary rollback alone reverses a schema migration.

## Deployment verification

Before relying on the hook, test in a non-production environment:

- non-`main` push does nothing;
- branch deletion is not deployed (and actual deletion prevention, if required, uses pre-receive);
- two concurrent pushes are serialized and each binary contains its labeled commit;
- stale untracked source files cannot affect a build;
- a superseded release does not stop or replace a newer deployment;
- build failure leaves the current release running;
- missing/unset/relative `DATABASE_PATH` fails without printing secrets;
- backup failure prevents shutdown/migration;
- backup files/directories are private from creation;
- migration failure leaves the old release selected and service safely stopped;
- symlink activation is atomic and start/status failure is visible;
- repeated deployment of the same commit is safe;
- service starts with no inbound network access.
