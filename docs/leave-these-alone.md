# Leave these alone

These contracts look like cleanup. They are load-bearing. A change that "simplifies" one of them breaks the product with no compile error, or it reopens a product decision the code already closed.

Related bugs have their own issues. Fix the bug named in the "Related work" line. Leave the contract in place.

## `defaultAutoContinueMax` stays 0

`internal/session/processor_validation.go` sets `defaultAutoContinueMax = 0`, and `autoContinueLimit` reads that constant. A primary turn does not inject "Continue with your next step" unless something else raises `ProcessorConfig.AutoContinueMax`.

Raising the constant turns every agent into an unsupervised loop. That burns tokens and runs tools after the user has stopped talking.

Agent frontmatter `steps` is the subagent iteration cap (`internal/server/session_subagent.go`). It is not a second auto-continue default. Copying `steps` into `AutoContinueMax` is a bug. The constant is not the bug.

## Share stays disabled, and the in-browser terminal stays off

`config.Load` forces `share` to `"disabled"` and warns when a file asks for anything else (`internal/config/config.go`). `packages/app` sets `SHARE_SUPPORTED` and `PTY_SUPPORTED` to false. The router has `POST /session/{id}/summarize`. It has no `/session/{id}/share` and no `/pty`.

Removing the clamp, or flipping either constant to true, shows controls the server cannot honor. Generated SDK methods that still call those routes are drift. Delete or stop generating the methods. Do not add the routes to make the SDK true.

## Plugin tool calls use `args`

`pkg/plugin/protocol.go` tags `ToolCallParams.Args` with `json:"args"`. The host and `pkg/plugin` share that struct. A payload that sends `arguments` unmarshals into an empty `Args`, and the tool runs with no parameters. `internal/plugin/init_scaffold_test.go` fails a scaffold that emits `json:"arguments"`.

## `earlyinit` stays ahead of TUI color init

`cmd/tinycode/main.go` blank-imports `github.com/bobbyjohnstx/tinycode/internal/earlyinit` before any TUI package import. `internal/earlyinit` calls `lipgloss.SetHasDarkBackground(true)` during package init. Dropping the import, or importing a TUI package from a `main` file that sorts earlier and initializes lipgloss first, paints the TUI with the wrong background and returns no error.

`cmd/tinycode/attach.go` imports `internal/tui` and sorts before `main.go`. The color flag is read when a style is used, so this has not been shown to pick a light palette. Do not delete the blank import while checking that.

## LSP config accepts `true` and an object

`LSPConfig.UnmarshalJSON` accepts `"lsp": true` and `"lsp": { "enabled": true, ... }`. Formatters use the same shape. `internal/config/merge_test.go` locks it. A decoder that requires an object rejects existing user configs.

## Default permissions are empty, and the last match wins

`internal/agent/agent.go` leaves `DefaultPerms` empty. A catch-all allow merged ahead of an agent's rules would approve `.env` reads, webfetch, external directories, and destructive shell for every agent. `permission.Evaluate` uses the last matching rule.

`buildPerms` is allowed to allow ordinary tools and then ask for `.env`, webfetch, `external_directory`, `destructive-shell`, and `secret-shell`. That order is the product. Do not "simplify" it by giving `DefaultPerms` a wildcard allow.

## File writes check roots before permission

`Registry.Execute` calls `checkWritableRoots` for `write`, `edit`, and `apply_patch` before `permission.Ask` (`internal/tool/tool.go`). `AutoApprove` cannot bypass that deny. The comment on the check states the order.

Shell commands are a separate hole: `buildPerms` allows `shell` / `*`, and `IsDestructive` is a regex. Closing that hole means containing or asking for shell mutations. It does not mean deleting the file-tool check or trusting a longer regex as the write boundary.

## SQLite is pure Go, with one connection

`internal/storage/db.go` opens `modernc.org/sqlite` and calls `SetMaxOpenConns(1)`. `go.mod` requires that module. Switching to `mattn/go-sqlite3`, or setting `CGO_ENABLED=1` to make a C driver build, breaks cross-compilation. Raising the pool fights the single-writer assumption the storage code was written for.

`bbolt` in the etcd-diag plugin is not a second database for sessions.

## Production goroutines go through `safego.Go`

`internal/safego` recovers panics and logs them. A bare `go func()` in production crashes the process with no log. The parallel tool worker in `internal/session/processor_tools.go` also recovers inside the worker. `safego.Go` alone would swallow the panic and leave the result collector waiting. Keep that inner recover.

Tests may start goroutines directly. Production paths may not.

## Plugin and shutdown deadlines move together

`internal/plugin/manager.go`:

- hook timeout: 5s
- tool-call timeout: 30s
- kill timeout after dispose: 3s
- three consecutive tool timeouts kill the child

`internal/server/server.go` shuts the HTTP server down in 25s.

A plugin tool that needs longer than 30s should grow a per-tool deadline on its manifest, still bounded so `Shutdown` returns. Changing only the 30s constant, or only the 25s shutdown, leaves a call in flight while the process is trying to exit. Change the set together, with a test that shutdown still returns.

## The global config file keeps three names

`config.GlobalConfigFile` (`internal/config/paths.go`) picks the first file that exists: `tinycode.jsonc`, then `tinycode.json`, then `config.json`, under `TINYCODE_CONFIG_DIR`, `XDG_CONFIG_HOME/tinycode`, or `~/.config/tinycode`.

The project walk is narrower. `projectConfigPaths` loads `tinycode.jsonc` and `tinycode.json` at the directory and under `.tinycode/`, walking parents, outermost first so the closer file wins. It does not load `config.json`. Docs that say every directory tries three names are wrong. The fix is to make the docs match `projectConfigPaths`, or to teach the walk a third name in the same change as the docs and a test. Deleting the global three-name fallback is not the fix.

Unknown JSON keys are dropped on purpose. Say so next to the file rules so a typo is not mistaken for a file the loader skipped.

Data lives under `TINYCODE_DATA_DIR`, `XDG_DATA_HOME/tinycode`, or `~/.local/share/tinycode` on every OS, including macOS. The binary does not read `~/Library/Application Support/tinycode/`.

## `SetWorking` must return its command

`StatusBar.SetWorking()` returns a `tea.Cmd` that keeps the spinner ticking. Dropping that command freezes the spinner. The UI looks hung. Bubble Tea `Update` methods use value receivers. Methods that mutate the bar use pointer receivers.

## What a cleanup pass is allowed to touch

- The assignment that copies agent `steps` into `AutoContinueMax`.
- SDK share and PTY methods that call routes the server does not implement.
- Docs that name `config.json` on the project walk, or `~/Library/Application Support/tinycode/` as the config directory.
- A per-tool plugin timeout field, as long as the default 30s / 5s / 3s / 25s set still shuts down.
- Shell containment for commands that skip `checkWritableRoots`. That is new behavior. It is not a license to weaken the file-tool check.
