# stepca-9p

A Go 9P file server that exposes command execution and the `step` CA CLI as files. A client mounts the server and writes commands to `/ctl`, then reads results from `/data` and `/status`.

## What it does

Each session gets three files:

- `ctl` (mode 0666) - writing a command triggers execution. Two commands are handled locally: `port` and `server_port` return the bound TCP port. Everything else is passed to the configured `CommandExecutor`.
- `data` (mode 0444) - command output, updated after each command. Read-only to clients.
- `status` (mode 0444) - `Ready`, `Running`, `OK!` or `Error: ...`. Read-only to clients.

The root namespace also contains a `sessions` directory used by `Namespace.CreateSession`, which creates a per-session namespace with its own `ctl`, `data` and `status` files.

Execution details:

- The default executor is `NewStepcaExecutor("/usr/local/bin/step-ca-hsm")` (set in `cmd/stepca9p/main.go`).
- `StepcaExecutor.Execute` runs the command with `/bin/sh -c`, a 60-second timeout, and `STEPPATH` set from `~/.step`.
- `expandPath` resolves a leading `~/` to `/home/scott` (hardcoded in `stepca9p/stepca_executor.go`).
- Optional 9front/dp9ik authentication is enabled with `With9FrontAuth(domain, user, password)` and the `github.com/kiljoy001/go-dp9ik/p9auth` package.

Source files:

- `cmd/stepca9p/main.go` - flags, namespace construction, listener, signal handling, startup banner with usage examples.
- `stepca9p/core.go` - `CommandExecutor` interface, session state, offset read/write helpers, namespace options.
- `stepca9p/p9_files.go` - `CommandFile`, `DataFile`, `StatusFile` implementations.
- `stepca9p/server.go` - go9p filesystem and TCP listener (`Listen`, `RunningServer`).
- `stepca9p/stepca_executor.go` - the shell-based executor.
- `stepca9p/stepca_executor_test.go` - unit tests for the executor.

## Layout

```
cmd/stepca9p/main.go              server binary entry point
stepca9p/core.go                  executor interface and session state
stepca9p/p9_files.go              ctl, data and status files
stepca9p/server.go                namespace and TCP listener
stepca9p/stepca_executor.go       step/sh command executor
stepca9p/stepca_executor_test.go  executor tests
stepca9p/stepca9p                committed Linux x86-64 build of the server
go.mod, go.sum                    module github.com/scott/stepca-9p
```

## Requirements

- Go 1.26.1 (the version declared in `go.mod`).
- `github.com/knusbaum/go9p v1.18.0` and `github.com/kiljoy001/go-dp9ik` as direct dependencies; `9fans.net/go`, `github.com/Plan9-Archive/libauth`, `github.com/emersion/go-sasl` and `github.com/fhs/mux9p` are indirect.
- A `step-ca` binary at the executor path (`/usr/local/bin/step-ca-hsm` by default) if commands are expected to run; any other command written to `ctl` is passed to `/bin/sh` as well.

## Build / Run

```
go build ./cmd/stepca9p
```

Run the server (default listen address `0.0.0.0:5641`):

```
./stepca9p -l 0.0.0.0:5641
```

Optional dp9ik authentication requires all three flags:

```
./stepca9p -auth-dom example.com -auth-user user -auth-pass secret
```

The startup banner documents the file interface:

```
echo 'port' > /ctl
echo '/usr/local/bin/step-ca-hsm --help' > /ctl
echo 'cat /etc/hostname' > /ctl
```

## Tests

```
go test ./...
```

The test file creates temporary fake `step` binaries and checks echoed output, empty-command rejection, failure handling, timeout behaviour, environment setup, the default executor path, and `expandPath`.

## Status / Notes

- A prebuilt Linux x86-64 binary, `stepca9p/stepca9p`, is committed to the repository alongside the source.
- `expandPath` hardcodes `/home/scott` instead of resolving the current user's home directory.
- No `README`, `LICENSE` or `COPYING` file is present in the repository.
