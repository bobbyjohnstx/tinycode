# Changelog

## [Unreleased]

## [2.10.2] - 2026-12-07

### Security
- Shell mutations checked against writable roots — commands that write outside allowed directories now trigger permission prompts (#989)
- Shell commands truncated to 200 chars in log output to prevent secret leakage (#1003)

### Features
- Per-tool plugin timeout via ToolManifest.Timeout field, capped at 120s (#996)
- Durable bus events (session.error, session.status, subagent.completed) survive buffer pressure (#995)
- CI job detects stale embedded web app assets (#1002)

### Fixes
- Agent steps no longer drives auto-continue — reverted to match design contract; use experimental.auto_continue config for opt-in (#991)
- Session-scoped tool context (Notepad, ReadFiles, Findings, WritableRoots) isolated per session in serve mode (#990)
- Config parse failures are fatal at startup instead of silently using empty config (#993)
- compaction.auto false now honored — proactive compaction skipped when disabled (#997)
- serve and web modes honor --safe-mode, skipping MCP, plugins, and user agents (#994)
- goalActive rejected with HTTP 400 from API handlers — goal mode is TUI-only (#1001)
- Globs containing ** rejected at rule load time with warning (#1007)
- vLLM thinking_token_budget retry on empty 200 response — rescues Granite 8B models on MAAS (#thinking-budget)
- vLLM provider carries config apiKey and checks MAAS_API_KEY env var (#apikey)
- SDK Pty and Share types removed from openapi.json — routes were never implemented (#998)
- Rewind warning now includes write/edit/apply_patch paths alongside shell mutations (#1008)
- skills.urls config emits warning when set but not implemented (#1006)
- Unused ProcessorConfig.MaxSubagents field removed (#1004)
- Web e2e token lookup checks XDG data dir first

### Docs
- Config paths documented accurately: global 3-name fallback vs project 2-name (#992)
- Benchmark guide points to script/benchmark-models.sh (#999)
- F2/Shift+F2 marked as planned/not implemented in spec (#1000)
- Privacy section updated — localhost probing documented (#1005)
- MCP auth documented as Bearer token + {env:VAR} only (#1009)
- Platform limits (Windows WSL2, container requirements) noted in install docs (#1010)

## [2.10.1] - 2026-11-30

### Features
- File prefetch in headless mode — `tinycode run` now injects prefetched files into the system prompt, matching the TUI path (#981)
- Agent `steps` drives auto-continue — agents like code-reviewer (steps: 7) automatically get nudged to continue when they stop mid-review
- Gemma-4 thinking tag detection — `<|channel>thought...<channel|>` routed to reasoning instead of consuming output budget
- Release pipeline — `make release VERSION=vX.Y.Z` handles build, tag, publish, and Homebrew tap update in one atomic run
- Doctor checks for missing external_directory permission rules (#964)

### Fixes
- Headless mode now applies agent Temperature, TopP, and MaxOutputTokens (were silently ignored)
- LM Studio output limit changed from hardcoded 4096 to min(contextLen/2, 16384) — prevents report truncation (#983)
- Compaction summary uses RoleAssistant to prevent consecutive user messages that break strict Jinja templates (#984)
- Consecutive same-role messages merged in buildRequest for defensive role-alternation enforcement
- Empty LLM responses (0 tokens, 0 tool calls) detected and surfaced as errors instead of silent "processor done" (#985)
- Auto-continue skips nudge when model already produced a full report (>500 chars), preventing repeated output
- Subagent max iterations raised from 5 to 25
- vLLM 500 status code handled for thinking_token_budget errors
- Swarm context clone wires SubagentRunner on the cloned registry

### Benchmark
- Benchmark script supports `--provider` flag for non-MAAS providers (LM Studio, Ollama)
- Model names with slashes sanitized for file paths
- Stale tinycode processes killed between model runs to prevent LM Studio model-swap contamination
- Grep scoring patterns tuned for broader bug-finding phrasing (hard-coded, format verbs, form actions)

## [2.10.0] - 2026-11-17

### Features (Wave 1 — quick wins)
- Build agent prompt: prefer file tools over bash; don't delete/overwrite unread files (#954)
- Compaction template: omit standing instructions (AGENTS.md, CLAUDE.md, agent prompt, environment) since they're rebuilt next turn (#955)
- External-directory "always" approval covers parent directory, not exact file path (#956)
- Unattended permission ask returns immediate denial in headless mode (#964)
- User note (200 char) on allow/deny included in tool result (#965)

### Features (Wave 2 — high-value)
- Spill oversized tool output to retained file with preview + path hint; 7-day TTL + 100-file cap (#957)
- Plan-mode reminder in system prompt survives compaction (#958)
- Hooks support `args` list (direct exec, no shell) and `continue: true` for advisory before-hooks (#966)
- `@path` imports in instruction files (depth 4, cycle detection, fence-aware) and AGENTS.local.md / CLAUDE.local.md discovery (#967)
- TUI session list paginates beyond 50 with scroll-to-load (#902)

### Features (Wave 3 — medium)
- Model-written notes (MEMORY.md) persisted per git repo root; notes tool for read/write/list; disabled for subagents (#968)
- Bash `background: true` and timeout-to-background promotion via MonitorManager.Adopt (#959)
- Instruction files discovered on `read` — walks from file dir to session root, attaches AGENTS.md once per session (#960)
- Extra writable roots with `/roots add`; write/edit/apply_patch denied outside all roots even with auto-approve (#969)

### Features (Wave 4 — hardened tooling)
- Shell write classification: best-effort mutation heuristic for `>`, `>>`, `tee`, `find -delete`, `sed -i`, `sort -o` (#970)
- Rewind shows unrestored shell-written paths with "may be incomplete" warning (#971)
- Incremental chat rendering: caches per-message renders, O(1) re-render during streaming (#903)
- ACP mode supports image content parts and `@file` references in prompts (#900)

### Features (Wave 5 — advanced)
- `/goal` without verification command: LLM-as-judge evaluates transcript evidence (#961)
- Background task completion wakes parent session; queued if busy or aborted (#962)
- Path-scoped rules in `.tinycode/rules/` with frontmatter `paths` globs (#972)
- Agent-scoped hooks and skill preloading in child subagent prompts (#974)

### Fixes
- `--dangerously-skip-permissions` works with unattended denial (auto-approve loop is a responder)
- Shell mutation no longer double-asks permission
- ACP `@file` restricted to session directory (prevents path traversal)
- Rewind paths sorted for deterministic output
- Goal judge evaluates last iteration; extracts JSON from response preamble
- Abort flag checked in background-task drain (no auto-resume after abort)
- Agent hook runner always created (works without config hooks)
- Scoped rule marks cleared on compaction
- Writable roots symlink-resolved; `/chdir` and `/worktree` add new dir as root
- Instruction discovery uses separator suffix (no `/tmp/proj` matching `/tmp/proj-other`)
- Instruction discovery and image dedup cleared on compaction

### Known Limitations (documented in spec 8.10)
- Shell mutation heuristic does not detect `cp`, `mv`, `rsync`, etc.
- Path-scoped rules: `filepath.Match` does not support `**`; grep matches directory, not files
- Goal LLM-judge uses session model; evidence truncated at 2000 chars; TUI-only loop
- Agent hook runner is process-wide; background children don't install agent hooks

## [2.9.1] - 2026-11-17

### Fixes
- Hook trust store constructed and attached in all entry points — shell hook trust checks now actually run (#975)
- Structured questions: `parseAskedQuestion` returns all questions with headers, options, and descriptions — not just the first (#976)
- Warning list populated from error toasts — `/warnings` no longer always empty (#977)
- Image dedup cache cleared on compaction — images can be re-attached after compaction drops them (#978)
- `/worktree` runs async, checks dirty tree, creates child session and switches to it (#979)
- Monitor stdin preserves pre-write accumulated output instead of discarding it (#980)

### Test
- Fixed 3 pre-existing test failures: doom threshold for read-only tools, MaxTokens defaults to DefaultStreamTokens
- Zero known test failures across the Go test suite

## [2.9.0] - 2026-11-17

### Features
- **Persistent shell** (#944): `monitor` tool `stdin` action writes to a running process's stdin pipe; 1 MiB output cap with truncation tracking
- **Scoped instruction blocks** (#951): instruction files rendered as labeled `[path]` blocks, combined text capped at 32 KiB (outermost dropped first), `AGENTS.override.md` replaces `AGENTS.md` per-directory, `/instructions` command shows block listing
- **Scratch threads** (#952): `/scratch [prompt]` opens a throwaway side conversation; `/scratch close` discards, `/scratch keep` saves; `Shift+S` toggles; status bar shows "SCRATCH" indicator
- **Change directory** (#953): `/chdir <path>` changes working directory mid-session — updates status bar, sidebar, prompt completer, and server-side session record
- **MCP resources** (#950): `mcp_resource` tool with `list`, `templates`, and `read` actions across all three transports (stdio, SSE, streamable HTTP)
- **Deferred tool schemas** (#940): when MCP/plugin tools exceed 20 or 30 KB, schemas are omitted; `tool_search` builtin discovers them on demand
- **Command-prefix permissions** (#941): `command-prefix` rule kind matches shell commands by prefix (`git push` without matching `gitk`)
- **Hook trust** (#942): SHA-256 hash-based approval for shell hooks — ask once per command/event/path, then auto-approved
- **Session worktree** (#943): `/worktree` creates a git worktree and starts a child session in it
- **Shell escalation** (#945): `permission` and `justification` fields on bash tool — surfaces the model's reason for requesting elevated access
- **Prompt presets** (#946): `/preset <name>` runs saved prompt templates from `presets.json`
- **Warning list** (#947): `/warnings` shows session-scoped warnings; `/warnings clear` resets
- **Structured questions** (#948): multi-question support in the `question` tool (1–3 questions with id/header/options)
- **Image duplicate check** (#949): `read` tool returns "Image already attached" on re-read of the same image (symlink-aware)

### Agent
- Build agent prompt: dirty worktree awareness, no re-read instruction, TODO machine guard, answer length bands, review findings-first, verification policy (#939)

### Session
- `MaxTokens` defaults to `DefaultStreamTokens` before clamp — prevents HTTP 400 on small-context models
- Doom loop threshold doubled for read-only tools — models that re-read files aren't killed prematurely

### Fixes
- Static handler resolves SPA deep-link asset 404s — relative sprite/SVG imports under session slug URLs now retry under `/assets/`
- Benchmark script: `git add` injected config so code-reviewer doesn't focus on config diff

### Test
- 6 new e2e tests: `/warnings`, `/instructions`, `/chdir` via API; scratch session lifecycle via fork/delete API
- Command palette e2e checks web palette entries (session navigation), not TUI slash commands
- Hello roundtrip handles SPA error boundary gracefully
- Playwright: home-session-list tolerates redesigned flat layout; model-picker scoped to dialog; context-resize allows frame-1 overlap
- Coverage gaps filled: secret-shell escalation metadata, image duplicate edge cases (symlink, different extensions, nil tracker), server PATCH directory handler

### Docs
- Updated cheatsheet, user guide, quickstart, TUI help text, 5 spec files, and README for all new features

## [2.8.1] - 2026-11-13

### Security
- General agent wildcard auto-approved destructive commands, secret reads, and .env access — added 5 ask rules matching build agent (#935)

### LLM
- Anthropic thinking budget capped by model output limit — `/thinking max` no longer sends max_tokens past the model's cap (#936)
- vLLM thinking budget clamped after max_tokens model-limit clamp — budget stays strictly under the final max_tokens (#937)
- vLLM 400 handler split: only permanently disables thinking when server says parameter is unsupported, not for value errors (#937)
- `ErrReasoningLoop` preserved through `consumeStream` — callers can distinguish loop stops from budget stops (#938)

## [2.8.0] - 2026-11-12

### LLM
- `/thinking` works on all providers: vLLM (thinking_token_budget), LM Studio (reasoning_effort), OpenRouter (reasoning_effort), Ollama (think), Anthropic (native)
- `/thinking off` actually disables reasoning — sends `enable_thinking: false` (vLLM), `reasoning_effort: "none"` (LM Studio/OpenRouter), `think: false` (Ollama)
- `DefaultStreamTokens` raised from 8192 to 16384; Anthropic client unified to use same default (was separate 4096)
- `max_tokens` clamped to model output/context limit — prevents HTTP 400 on small-context models (#931)
- Gemini 3.x `thought_signature` echoed through the pipeline — Gemini 3.x models now work (was HTTP 400) (#932)
- Models that exhaust output budget on reasoning get reasoning surfaced as "[From model reasoning]" text instead of session dying (#933)
- Per-agent `max_output_tokens` in frontmatter — code-reviewer gets 32768 (#934)
- Reasoning-loop detector threshold raised from 4 to 10 "but wait" occurrences (PR #62)
- `ErrReasoningLoop` replaces misleading `stream budget exceeded` for loop stops (PR #62)
- vLLM thinking budget: resolution order active level -> provider config -> default 4096; 400-compat retry for servers without reasoning parser (PR #62)
- On vLLM, active thinking budget raises `max_tokens` to budget + 8192 headroom; model output limit wins when smaller (PR #62)

### Session
- Compaction summaries disable thinking on all providers (vLLM, LM Studio, OpenRouter, Ollama)
- Compaction summaries get a dedicated 32,768-token output cap for all providers
- Compaction keeps partial summary on stream budget exceeded (#929)
- Build agent gets wildcard permissions — MCP and plugin tools now visible (#930)

### Test
- Desktop notifications suppressed in tests via injectable runner + `testing.Testing()` safety net (PR #61, Jerome Fenal)
- E2e tests capture `max_tokens`, `thinking_token_budget`, `enable_thinking` on the wire

### Provider
- Inferred context windows updated from MAAS catalog (granite-3.1 128K->4K, qwen 32K->262K, gemini added at 1049K)
- vLLM model key normalization — dots/hyphens alternation no longer causes churn (#927)
- Discovery errors surfaced in model resolution — "provider not found" now includes the DNS/network error

### Docs
- MAAS quickstart cheatsheet (`docs/maas-quickstart.md`)
- Documentation audit: removed obsolete elision description, updated swarm types, V/T key caveat, help-commands entries

## [2.7.1] - 2026-11-04

### TUI
- Fix `/context` token categorization — type strings used underscores instead of hyphens, breaking all tool token counting (#920)
- Fix `/context` system token inflation — exclude output tokens from API total (#920)
- V and T keys only intercepted when prompt is empty — typing "The" or "Verify" no longer triggers toggles (#921)
- Message reload honors verbose mode — `Collapsed` synced with `toolsExpanded` (#922)
- Tool grouping restricted to read/glob/grep/list_files and excludes errored tools (#923)
- Theme colors propagate to H1–H6 headings (clear blue background) and LinkText (#924)
- Mouse click offset accounts for sidebar width (#925)
- `/markdown-style auto` resets to theme default; hint includes "colorful" (#926)

### Session
- Goal state cleared on session switch, rewind, and stale generation (#915, #916, #919)
- Goal evaluation requires working→idle transition (wasWorking guard) (#917)
- Rewind blocked while model is working — prevents silent session corruption (#918)
- Compaction preserves tool_use when tool_result is kept (case 2) (#909)
- Concurrent tool cap raised from 8 to 16
- Task/subagent tools exempt from 60s body timeout (#914)

### Swarm
- `/swarm` prompt lists specialist subagent types: code-reviewer, security-reviewer, test-engineer, architect, debugger (not just executor/explore)

## [2.7.0] - 2026-11-03

### TUI
- Collapsed tool blocks by default — press `V` to expand all, click to expand individual, `/verbose` to toggle (#905)
- Group 4+ consecutive reads into single summary line: `▸ read 6 files (14.4KB)` (#911)
- Thoughts collapsed by default (click or `T` to expand) (#911)
- Collapsed tool results fully suppressed — no more bare `(N lines)` noise
- `/markdown-style` command: dark, light, muted, colorful, notty — independent from theme (#912)
- Strip `cd /path &&` prefix from bash tool display
- Wire `styleCopyAffordance` and glamour markdown rendering to theme system (#906)

### Session
- Tool-intent detection: retry with hint when model describes actions instead of calling tools (#904)
- Compaction: prevent orphaning tool_result from tool_use pairs (#909)
- Compaction: back off instead of stopping when no progress (#909)
- Disable elision — masking old tool results caused re-reads, wasting iterations

### Providers
- Raise vLLM default context from 8192: infer from model family (granite→128K, claude→200K, qwen→32K, etc.) (#910)
- Config override: `provider.vllm.options.contextLength` in tinycode.jsonc (#910)
- Read provider endpoints from config (`provider.<name>.options.baseURL`) with env-var-wins precedence (#907)
- Provider discoverability: cheatsheet table, /help entry, doctor tips, /connect footer (#908)

### Docs
- Harness Engineering alignment report (arXiv:2609.00006) with corrected scorecard
- Fixed phantom keybindings, ramalama section, F2 model cycling from docs (UX review)
- Comprehensive compaction tests (13 new tests for tool pairs and backoff)

## [2.6.1] - 2026-10-22

### TUI
- Dismiss permission overlay when ask cancels on abort (#861)
- Empty-model provider state in `/connect` (#865)
- Session errors surfaced in chat transcript (#867)
- Honest first-run connect Esc copy + doctor hint (#868)
- Permission "Allow always" scope accurately described in UI and NDJSON (#869)
- Keys help synced with actual KeyMap (#874)
- Provider discovery errors toasted (#876)

### Doctor / first-run
- Usable models counted as provider health (#864)
- Actionable LLM errors for refused/wrong endpoint (#866)
- Count `auth.json` OpenRouter as cloud path (#870)

### Permissions / question
- Resolve-or-reject on timeout, TTL, and ACP nil (#862)
- 404 unknown permission/question reply IDs (#863)
- Question fail-closed when Bus is nil (#875)

### Plugins
- `tinycode plugin enable <name>` and `install --enable` flag (#878)
- Doctor tips when plugins installed but not in config (#879)
- Actionable guidance when version can't resolve release tag (#881)
- Docs: Homebrew/binary are CLI-only; plugins via release install (#880)

### MCP
- Reconnect detached from HTTP request context (#882)
- Go MCP statuses (error/reconnecting) correctly mapped in web UI (#883)
- Dialog shows reconnect only — no connect/disconnect/auth 404s (#871, #884)
- OpenAPI MCP routes and MCPStatus honesty pass (#885)
- Stop false-green MCP header during reconnect (#893)

### Session
- Hard-timeout abort drain when tools ignore cancel (#886)
- Doom-loop args canonicalized; GoalDoomThreshold wired (#887)
- Compaction failure budget durable across prompts (#888)
- Flush incomplete tool calls on stream end/budget (#889)

### ACP (IDE Integration)
- Pass `toolCallId` on `session/request_permission` (#894)
- Cancel in-flight permission RPCs on `session/cancel` (#895)
- Reject malformed `question.asked` without hanging on AskTimeout (#897)
- Docs: `resumeSession` does not replay history (#898)
- Dogfood matrix notes for editors (#896)

### Web UI
- Embed rebuilt after MCP and permission honesty fixes (#891, #892)
- Permission dock "Allow always" scope honest (#892)

### Docs
- Esc interrupt vs prompt queue steering documented (#873)
- Serve-only SSE client contract + CORS Last-Event-ID (#872)
- Engagement docs follow-up: Allow-always scope, plugin enable/orphan tips, abort version accuracy, overview MCP/LSP/brew honesty (#861–#899)

## [2.6.0] - 2026-10-21

### Run Mode (headless)
- Fail-closed question tool — auto-rejects in non-interactive mode instead of hanging (#852)
- JSON permission hardening — reject empty/unknown replies, force-reject on retry exhaustion (#854)
- SIGINT during multi-turn stdin wait exits 130 promptly (#855)
- `--fail-on-tool-error` (default on) — exit 1 with `done.ok:false` on any tool error; opt out with `--no-fail-on-tool-error` (#856)
- Forbid conflicting stdin flag combos (`-i` + multi-turn, `--permissions json` without `--format json`) (#857)
- SubagentRunner wired for headless task tool (#858)
- NDJSON polish: serialized stdout, reasoning deltas, truncated tool_end flag, JSON errors (#859)
- Permission docs corrected for build agent's default allow (#853)

### Testing
- TUI E2E: T60-T78 (19 new tests) — autocomplete, hints, first-run connect, cwd, Ctrl+K/F, F2 cycle, /help, stash, history, diagnostics, leader keys, queue toast, escape abort
- Web E2E: WEB-E02-E10 (9 new tests) — Connect CTA, help filter, settings tabs, command palette, home page, connect dialog
- Fresh-env: TC8 wiki plugin round-trip
- Mock LLM: `chunk_delay_ms` for slow-streaming SSE (T77/T78 queue and abort tests)
- Stale TUI tests updated for sidebar removal and status bar changes

## [2.5.1] - 2026-10-20

### CLI
- `tinycode attach <url>` — remote TUI client for headless `tinycode serve` instances (#830)
- `tinycode import` — import session from JSON export (#833)
- `tinycode export --sanitize` — redact paths, secrets, tool args from exports (#833)
- `tinycode plugin search` — fuzzy search across plugin registry (#835)
- `tinycode plugin init` — scaffold a new plugin binary (#835)

### Providers
- Persistent credentials in `DataDir()/auth.json` (mode 0600) (#832A)
- Remote model catalog from `TINYCODE_MODELS_URL` with local cache (#834)

### ACP (IDE Integration)
- P0: question relay via elicitation, error surfacing, tool status, streaming deltas (#840-#845)
- P1: session modes/config, model gate with discovery wait, edit tool diffs (#848-#851)
- Docs honesty for elicitation and question relay (#847)

### Web UI
- Honesty pass: hide PTY/terminal, MCP mutate, share, worktree features not in Go (#818-#828, #831)
- SSE connection banner (connected/reconnecting/offline) (#818)
- Permission dock shows tool name (#823); auto-respond failures toast (#824)
- Empty session Connect CTA (#821); Cache-Control no-cache on index.html (#819)
- Help endpoint filters TUI-only content for `?client=web` (#826)
- CI embed-webapp drift guard (#828)

### TUI
- Busy bar always shows "thinking" + interrupt hint
- First-run connect: "Select a model to start" with deferred open after welcome tips
- Cwd shown in idle status bar
- Auto-approve, overlay Esc ordering, per-session queues, PgUp/PgDn scroll
- `/clear-queue` in palette + autocomplete; SSE chrome (connected/reconnecting/offline)
- Honest sidebar (sessions tree removed), honest auto-approve copy

### Plugins
- Wiki plugin (`cmd/plugin-wiki`) — persistent AI-writable knowledge pages (#815)

## [2.5.0] - 2026-10-19

### LSP
- `lsp_code_actions` tool — list-only, read permission, shows available fixes (#794)
- `lsp_rename` tool — return-only, computes WorkspaceEdit without writing files (#798)
- WorkspaceEdit types; `workspace/applyEdit` always refused (no disk writes from LSP path)
- `diagWaiters` cleared on late diagnostics to prevent stale waiter consumption

### Plugins
- Opt-in Semgrep Java security plugin (`cmd/plugin-semgrep`) (#803)
- Per-plugin release assets with prefer→404→bundle fallback install (#814)

### Doctor
- New-user helpers: plugin tips when none configured, GOPATH/bin PATH detection, LSP marker summary with next-steps
- Ctrl+D quits cleanly over the connect dialog

### Testing
- Fresh-env container smoke harness: 7 checks (doctor, plugin install, gopls, lsp_diagnostics, TUI, release-asset install)
- Mock LLM (`script/mock-llm`) speaks SSE, built binary with port sweep, proper cleanup
- CI wiring: `.github/workflows/fresh-env.yml` (PR/push + weekly cron), Gitea `fresh-env` job
- TUI harness hardened: direct tmux exec, ready/dismiss polling, stale assert updates
- Podman-host runner support; skip Darwin `--network host`

### Docs
- Testing methodology documented: Tier 4 fresh-env, updated coverage targets, mock LLM, fake LSP server, CI pipeline summary
- Gitea local runner setup guide (`docs/dev/gitea-local-runner.md`)

## [2.4.1] - 2026-10-18

### Plugin Management (epic #806)
- Download and verify plugin release bundles with SHA-256 checksums (#808)
- `tinycode init` installs configured plugins before writing config (#809)
- Doctor warns on unresolved configured plugins (never fails) (#810)
- Plugin stderr appended to `DataDir()/plugin-<name>.log` instead of discarded (#812)
- Release workflow builds `tinycode-plugins` platform bundles (#807)
- Registry entries populated with Repo install hints (#813)
- Plugin catalog and install docs updated for honesty (#813)
- PermissionAsk docs and permission category contract (#811)

### Test Coverage
- `internal/tui` coverage 78.2% → 80.5% (~1,500 new test lines, ~100 tests)
- Lint fixes: unused param, tagged switch, range-over-int, unused write

## [2.4.0] - 2026-10-17

### Fixes
- Persist /connect model selection as config.model default (#767)
- Model auto-resolve prefers larger models; stop ascending-sizeB surprise (#769)
- isCodingModelName: remove false-positive "instruct" and bare "code" matches
- Honesty cue "(no text — expand Thought)" only shown when Thought is collapsed (#779)
- extractModifiedFiles handles apply_patch paths via patch-body parsing (#780)

### UX Polish
- LM Studio mentioned in empty-provider guidance (#771)
- vLLM added to empty-provider dialog with TINYCODE_VLLM_HOST hint (#782)
- Tab agent toast confirms agent switch (#775)
- /undo hint toast on first AI file edit, includes /diff (#777, #785)
- "Model saved as default" toast replaces ambiguous "Saved as default" (#784)

### LSP
- Reconnect after language server crash; LRU `didClose` caps open docs at 64 (#787, #788)
- Cached diagnostics returned immediately for unchanged files (#795)
- Dropped `didSave` capability advertisement (#797)
- Bounded stderr capture replaces `io.Discard` (#790)
- C/C++ support via clangd with `compile_commands.json` / `.clangd` markers (#789)
- Marker file detection walks up to 8 parent directories (#791)
- `.mts`/`.cts`/`.mjs`/`.cjs` extensions added for TypeScript detection (#792)
- `lsp_document_symbols` tool for per-file symbol outline (#793)
- `ConnectTimeout` on `ServerSpec` — initialize-only, never on `CommandContext` (#799)
- JDT-LS support for Java with 120s connect timeout; `jdtls` command, marker-gated (#799)
- Doctor warns (never fails) when jdtls missing or Java < 21 (#799)

### Java Security (epic #800)
- Security-reviewer: Java OWASP patterns (deserialization, JNDI, XXE, SQL/JPA, SpEL, etc.) (#801)
- Security-reviewer: Phase 2.5 post-report LSP/bash confirmation protocol (#801)
- `.java` diagnostics via checkstyle (preferred) or javac fallback; never Maven/Gradle (#802)

### Docs
- Quickstart first-five-minutes rewrite (#773)
- Permission prompt explanation in quickstart §3 (#781)
- Web UI line caveats PTY/share limits (#783)
- Maven/Gradle dep-audit CLI recipes and Semgrep scan docs (#803, #804)

## [2.3.4] - 2026-10-17

### Fixes
- Stop glamour AutoStyle OSC/CPR queries that stalled the TUI on resize (#762, GitHub #42)
- Tool body timeout starts after permission Ask/hooks, not before — questions and long bash no longer cancelled at 60s (#763, GitHub #43)
- Queue and serialize parallel question prompts in model order — all answers reach the model (#764, GitHub #44)
- Surface clipboard copy failures via toast with platform-aware install guidance (#765, GitHub #45)
- Background task uses WithoutCancel so jobs outlive the tool body deadline
- Question reject endpoint and SSE event for cancel/dismiss flow
- Prefer wl-copy on Wayland; doctor warns when clipboard helper is missing

### CI
- Print checksums in release workflow for homebrew formula updates

## [2.3.3] - 2026-10-13

### Fixes
- Processor loop hardening: per-iteration tokens for compaction check, assistant message preserved on compaction error, circuit breaker hard stop with proper counter, recoverStreamBudget nil guards, abort drains tool workers instead of leaking goroutines (#745-750)
- Compaction uses force=true on overflow, proactive, and message-count paths; manual `/compact` stays soft
- TUI DropQueued scoped: shell "always" drops only shell asks, not the whole queue

### Agent Efficiency
- Compact variant threshold raised from 8B to 14B — 9B models get simpler prompts (#751)
- Code-reviewer: removed Phase 3 verification loop, added empty-diff discriminator, steps tuned to 7 (#752-755)
- Security-reviewer: same Phase 3 removal, discriminator, git limit (#757)
- Architect: Phase 3 removed, git commands limited to explicit requests (#758)
- Read-only agents tightened: critic/tracer 7 steps, analyst/explore/verifier/document-specialist 6 steps (#759)
- Files-already-read hint injected after compaction to prevent re-read spirals (#755)
- Tested: code-reviewer on tinycode-demo reduced from 100-649k to 23k tokens with complete 12-bug report

### Ops Persona
- Fallback to curl when `oc login` fails (broken OAuth scenario) (#760)
- Forbid sudo in ops and host skill — prevents hang on password prompt (#761)
- Host skill: added memory/swap, uptime, container status, macOS command guidance
- Host skill: scoped world-writable check, added health summary and inaccessible checks to output

## [2.3.2] - 2026-10-12

### Fixes
- Split `<think>...</think>` tags in OpenAI text streams into reasoning parts (#741)
- Blank compaction summary returns an error and leaves original messages in place (#742)
- Subagent with no assistant text returns a diagnostic instead of empty string (#743)
- Question tool overlay: `question.asked` opens an answer dialog and posts `/question/{id}/reply` (#740)
- Split OSC rgb color tails filtered from prompt input (#744)

## [2.3.1] - 2026-10-12

### Fixes
- Compaction summary uses user role instead of system role, fixing HTTP 500 with providers that require user-role first messages (#728)
- Capture Ollama's `"reasoning"` field alongside `"reasoning_content"` for qwen3 thinking tokens (#729)
- Model selection syncs to the server so sub-agents inherit the correct model (#730)
- `shouldPoll` checks `isFiltered` before probing disabled providers (#731)
- `keep_alive: "30m"` sent with Ollama requests to prevent premature model unloading (#727)
- Context pruning deduplicates on request (tool name + args), not response; a different command that prints nothing is no longer treated as a repeat (#713)
- `safego.Go` wraps tool workers; `safego.LogPanic` captures stack traces (#713, #715)
- Healthy providers probed every 15 minutes instead of 30 seconds; one failure returns to fast polling; `/connect` forces a rescan
- `AppendBatch` wraps multi-message persistence in a transaction for atomicity (#724)
- Hard-fail on message `List` and `ReplaceAll`/`Append` errors; soft-fail on `AddUsage` (#719, #720)
- HTTP 401/403 error prefixes preserved in auth errors (#721)
- Config `share` clamped to `"disabled"` on load (#722)
- Doctor probes prefer `TINYCODE_OLLAMA_HOST` (#718)
- Pilot unmarshal errors returned; mlflow `runId` typed (#723)
- `waitUntil` test helper returns bool instead of calling `t.Fatal` from goroutine (#725)

### Refactoring
- Split 8 large files under 800-line limit: insights tools, rhoai-serving, rhoai-mlflow, provider discovery (#732-#735), plus TUI splits from v2.3.0
- Removed `packages/plugin` (unused TypeScript plugin SDK) (#739)

### Documentation
- Package guides for `internal/session` and `internal/server` (AGENTS.md) documenting the Processor/SessionManager boundary (#736)
- TUI screen ownership map (#737)
- Plugin SDK boundary: external plugins use only `pkg/plugin` (#738)
- Fedora 44 Go version caveat (ships 1.26.7, need 1.27.1+)
- Updated docs sync: skills, agents, keys, queue, config help (#717)

## [2.3.0] - 2026-10-10

### Features
- **ops** agent for cluster and host administration. Default Tab cycle is `build`, `general`, `ops`, `plan`, `architect`, `code-reviewer`
- Skills `/incident`, `/change`, and `/host`. `/debug`, `/trace`, `/plan`, `/verify`, `/test`, and `/review` delegate to the matching agent
- Bundled agents now include analyst, designer, document-specialist, and tracer, each with a compact prompt for models at 8B and under
- Formatter after `write`, `edit`, and `apply_patch`. `"formatter": true` runs built-in `gofmt` for `.go` files
- Authoring guide for agents and skills: `docs/authoring.md`

### Fixes
- `experimental.doom_loop_threshold` stops the processor after that many identical tool calls. Unset still stops after 3
- An OpenAI-compatible completion stops after 8,192 tokens or 8 minutes. Reasoning counts. A trace that keeps saying "but wait", or repeats the same sentence, stops too. If that cut leaves no answer and tool results are already in the session, tinycode asks once for the report
- A repeated tool call returns the earlier result. A different command that happens to print nothing is not treated as that repeat

### Security
- Child processes drop credential environment variables. The interactive `/shell` session still receives the full environment
- A shell command that names a secret file asks (`secret-shell`). Escape rejects a permission prompt
- Cluster mutations (`oc`/`kubectl` apply, delete, scale, and the other changing verbs; `helm upgrade`) and host mutations (`systemctl restart`, firewall edits, account changes, route changes, including over `ssh`) ask before they run

### Removed
- Unused TypeScript CLI, server, session, and PTY code. The web UI remains under `packages/`

## [2.2.0] - 2026-10-08

### Features
- `/init` generates root `AGENTS.md` from repo signals (Go, Node, Rust, Python, Ruby, Java ecosystem detection), then prompts LLM for refinement (#644)
- MCP CLI: `tinycode mcp list|add|auth|logout|debug` subcommands for managing MCP servers from the command line (#645)
- Plan/planner merge: `planner` agent removed; `plan` agent now carries the planner's rich prompt with read-only permissions (edits restricted to `plans/*`, `drafts/*`); `plan_enter`/`plan_exit` tools let the LLM self-switch between build and plan modes; agent count is now 14 (#651)
- Prompt stash/history: `Ctrl+S` stashes the current draft, `Ctrl+R` opens a scrollable history browser (#652)
- LSP sidebar: sidebar shows LSP diagnostics count (errors/warnings/clean/disabled) (#654)
- Fork from rewind: `f` key in rewind dialog creates a forked session at the selected turn (#655)
- CI integration docs: `docs/ci-integration.md` with GitHub Actions examples for `tinycode run` (#656)
- Doctor IDE hints: `tinycode doctor` detects VS Code, Cursor, Neovim, and JetBrains and prints ACP setup hints (#657)

### Security
- CORS restricted to server's own origin (no more cross-port CSRF) (#620)
- HTTP shell endpoint gated through `CheckSecretAccess` (#621)
- Bearer token truncated in logs (#625)
- `GET /config` redacts MCP secrets and API keys (#626)
- SQLite DB file `chmod 0600`, data dir `0700` (#630)
- `webfetch` scheme check (http/https only) + redirect scheme validation (#633)
- `Permission.Ask` on shell endpoint (shell + destructive-shell) (#635)
- `golang.org/x/text` bumped for CVE (#643)

### Bug Fixes
- Tab persona sync: Tab now updates the actual agent used; cycle limited to primary agents (`build`, `plan`, `architect`, `code-reviewer`); configurable via `cycle_agents` in config (#658)
- LSP status singular/plural grammar ("1 error", not "1 errors") (#659)
- Compaction reserve for local models (8K context windows work correctly) (#445)
- LM Studio context length read from API (not hardcoded 131K) (#450)
- Ollama deferred warmup (probe on first use, not all models at startup) (#455)

### Infrastructure
- Plugin system fully wired: external tools, permission hooks, `shell.env` integration (#460–#477)
- ACP full stack for IDE integration (#478–#485)
- CLI run mode polish (#486–#497)
- Server hardening (#498–#507)
- Ops console for `tinycode serve` (#510)
- Session diff numstat, leaner system prompt, duplicate tool pruning (#515–#520)
- First-run UX: `/connect` flow, doctor hints (#525–#530)

### Documentation
- Honesty-pass alignment with module reviews (#498–#614) and docs/behavior updates (#615–#618): first-run is `tinycode doctor` + `/connect` (no `setup`); manual summarize/compact documented as working; web share default `disabled` / PTY unsupported; skills paths plural; obsolete `/tc-doctor` and `plugin-search` references removed from user-facing docs.

## [2.1.2] - 2026-10-05

Security, stability, and correctness fixes from two rounds of code review (61 issues resolved).

### Security
- Path traversal hardening in file read/write tools with configurable size limits
- Shell injection prevention via argument validation and safe command construction
- Cookie secure/httponly flags enforced on all auth tokens
- Secret access restricted to explicit opt-in with environment variable scoping
- Health endpoint authentication bypass for monitoring probes
- Wildcard regex cache bounded to prevent memory exhaustion

### Concurrency
- Panic recovery on all unprotected goroutines via `safego.Go()` wrapper
- Concurrent map access guards on session extra parts, permission LRU, and frecency store
- SSE goroutine leak prevention with proper context cancellation
- SSE reconnect loop bounded to prevent infinite retry storms
- Database connection leak fix in storage layer

### Data Integrity
- Context pruning bounded to prevent unbounded memory growth
- Migration operations wrapped in transactions for atomicity
- TodoWrite file operations wrapped in transactions
- Token counting accuracy improvements for context window management
- Rune-aware string truncation replacing byte-level cuts
- Normalize escape sequences in terminal output

### UX
- Swapped model display names corrected (provider/model inversion)
- Permission auto-resolve for previously approved tool patterns
- Config merge for `effort` field across global and project configs
- Goal patterns expanded to multi-ecosystem support (Go, Python, Node, Rust, Java)
- Readline preview for command history
- Overflow false-positive detection in context window warnings
- First-run `/connect` flow: empty-state Ollama/OpenRouter guidance, prompt short-circuit, and OpenRouter API key entry in the TUI

### Architecture
- `Context.clone()` replaces manual copy sites in tool execution
- `commands.go` as single canonical command list (prevents palette/autocomplete drift)
- `model_resolve.go` extracted for provider model resolution logic
- Plugin tool timeout set to 30s, hook timeout to 5s with graceful shutdown
- MCP transport error handling for stdio and SSE modes

## [2.0.0] - Unreleased

Complete rewrite from TypeScript to Go. tinycode is now a standalone Go binary -- no TypeScript runtime, no separate server process.

### Added
- Standalone Go binary embedding HTTP server, TUI, session management, LLM client, and tool execution
- Embedded HTTP server (standard library `net/http`) with REST and SSE endpoints on an ephemeral port
- Bubbletea TUI with Elm architecture (immutable state, tea.Cmd for async, tea.Msg for events)
- 30 plugin binaries, plus 4 in-process builtins (notify, code-review, handoff, context-pruning). The binary list is `internal/plugin/registry.go`
- Go plugin SDK (`pkg/plugin/`) with JSON-RPC protocol, lifecycle hooks, and tool definitions
- Plugin wire protocol alignment between server-side manager and SDK
- SQLite storage via modernc.org/sqlite (pure Go, no CGO)
- Provider discovery for Ollama, OpenAI-compatible, and OpenRouter
- ACP mode for IDE integration (stdio transport)
- Headless API server mode (`tinycode serve`)
- Leader-key navigation (vim-style key sequences)
- Command palette, session tree sidebar, toast overlay system
- Slash command discovery merging built-in commands, agents, skills, and project skills
- Sortable ID generation with typed prefixes
- YAML frontmatter parser for agent and skill definitions
- Project metadata with VCS detection and worktree paths
- Red Hat and OpenShift plugins in `cmd/plugin-*`, sharing `internal/redhat/`
- `internal/redhat/` shared library: OcClient, APIClient, ConsoleAuthClient, PromQLClient, ContainerfileParser, MLflow client, HTML stripping (21 tests)
- `script/test-plugins-container.sh` -- disposable podman container for clean-room plugin testing
- Plugin registry lists the 30 binaries in `internal/plugin/registry.go`

### Changed
- Architecture: single process replaces client-server split (no port 4096)
- TUI: bubbletea replaces blessed/ink
- Storage: modernc.org/sqlite replaces better-sqlite3
- HTTP: standard library `net/http` replaces Effect HTTP
- LLM client: native Go OpenAI-compatible client replaces AI SDK

### Fixed
- Plugin wire protocol mismatch (different JSON-RPC method names, mismatched initialize fields)
- Path traversal in file handlers (raw path params validated against working directory)
- Data races in session manager abort, capability warmup, and MCP configure
- SSE route/handler name inversion
- 25+ additional bug fixes across all subsystems

---

## Legacy TypeScript Releases

The entries below document the original TypeScript implementation (v0.1.0 through v1.20.0). These releases used a Node.js/Bun runtime with a separate HTTP server process.

## [1.20.0] — 2026-08-31

### Added
- Ollama auto-profiling: GPU-aware `num_ctx` baked into derived Modelfile profiles (`qwen3.5:9b-tc32k`), fixing context window truncation on `/v1/chat/completions` endpoint
- GPU memory detection for macOS (unified), NVIDIA (nvidia-smi), and AMD (sysfs) with 50% budget capped at 32 GB
- `auto_profile` config for Ollama providers: `max_num_ctx` cap, `default_num_ctx` override, per-model `skip`/`num_ctx` overrides, `cleanup_on_exit`
- Auto-continue loop and tiered tool injection for small local models
- Wiki skill for guided knowledge persistence with query-on-start injection
- Remember skill extended to route codebase findings to wiki
- NVIDIA OpenShell integration guide

### Changed
- Executor, test-engineer, writer, and designer agents now have `write` permission (can create new files, not just edit existing ones)
- Consolidated to main branch, removed dev branch references
- Workspace catalog versions aligned with root dependencies

### Fixed
- Benchmark runner cwd resolution: child process spawn used 4 parent traversals instead of 3, causing all runs to exit immediately with no tool calls
- Local discovery race condition in provider state readers
- Snapshot git commands now use worktree root instead of subdirectory
- Auto-continue only nudges when model gave no text response
- `modelSizeB` regex for MLX quantized model names
- Plugin typecheck and xterm test failures in CI
- Help snapshot updated for plugin-init command
- Gitleaks allowlist for test token false positives

## [1.19.0] — 2026-08-24

### Added
- Plugin SDK V2 hooks: `tool.execute.before`, `tool.execute.after`, `tool.definition`, `chat.params`, `chat.headers`, `command.execute.before`, `experimental.compaction.autocontinue` surfaced to external plugins
- Plugin SDK `ToolContext` gains `progress()`, `messages()`, and `sessionInfo()` methods
- Plugin SDK config schema validation and API versioning (`engines.tinycode-plugin`)
- Plugin test utilities exported from `tinycode-plugin/test` (`createTestHarness`, `createMockToolContext`, `createMockPluginInput`)
- Plugin SDK published to npm as `tinycode-plugin` and `tinycode-sdk` (unscoped packages)
- `tinycode plugin-init` CLI command for scaffolding new plugins
- Plugin template repository (`bobbyjohnstx/tinycode-plugin-template`)
- Reference plugin example (`examples/tinycode-plugin-hello`)
- LM Studio auto-discovery as a local provider
- CI expanded to typecheck all packages and test 5 additional packages (app, ui, llm, effect-drizzle-sqlite, http-recorder)
- docs/adding-a-tool.md — guide for plugin and core tool development
- docs/deployment.md — extracted from README for focused deployment guidance
- patches/README.md — rationale for all 7 active dependency patches
- "Where to Start" contributor on-ramp in CONTRIBUTING.md

### Changed
- omt tools converted from `plainTool()` to `tool()` with zod schemas
- Plugin hook triggers wrapped with error boundaries to prevent single-plugin failures from crashing sessions
- README restructured: npm/homebrew primary install, curl deprecated, Documentation section added, deployment content extracted, hardware expectations added
- Roadmap version scheme updated from v0.x to v1.x to match actual releases
- Internal agent-generated docs moved to docs/internal/

### Fixed
- Branch contradiction: CONTRIBUTING.md aligned to `dev` branch (was incorrectly referencing `main`)
- Contradictory install instructions resolved between README and getting-started.md
- "No telemetry" claim qualified to "no telemetry by default" with Sentry disclosure for desktop app
- Plugin development docs updated: all imports use npm name `tinycode-plugin`, ToolContext documented with all methods
- CI double-v in registry commit tags
- Dead workspace API code removed from plugin system

## [1.18.0] — 2026-08-10

### Added
- Subagent depth limit (`subagent_depth` config, default: 1) — prevents infinite recursion by limiting how deep subagents can spawn further subagents

### Changed
- Expanded retry error patterns — `retryable()` now uses regex-based matching for ~30 scenarios including network failures, timeouts, provider overloads, rate limits, and server errors
- OpenAI header timeout increased from 10s to 300s (5 minutes) to support reasoning models (o1, o3) that can take minutes to produce the first SSE event
- Config parsing now silently ignores unknown fields for forward compatibility and shared configs
- Session message ordering uses `time.created` timestamps instead of ID-based comparison for chronological correctness

### Fixed
- Stream error preservation in `@ai-sdk/openai-compatible` — patched to preserve full error objects during streaming (not just `.message`)
- MCP SSE reconnect loop — patched `@modelcontextprotocol/sdk` to recognize JSON-RPC error responses, preventing infinite reconnection loops
- Message boundary detection for imported sessions where IDs may not be monotonically increasing
- Truncation cleanup uses filesystem mtime instead of ID-embedded timestamps — fixes incorrect retention calculations
- Grep results preserve user-provided symlink paths instead of resolving them to physical paths
- ACP mode drains SSE events before returning end-of-turn — prevents clients from missing final tool results
- CI: configure git identity for AUR and Homebrew tap commits in publish script

## [1.17.1] — 2026-08-10

### Added
- OpenRouter as full-fledged provider with auto-discovery — set `OPENROUTER_API_KEY` to discover 300+ models with capability detection, pricing, and cost tracking
- OpenRouter in `/connect` TUI dialog for API key entry
- Tool-call failure tracking with warning toast after 3+ consecutive failures (#69)
- Auto-compact on model switch to smaller context window (#74)
- Model size field in config for custom/finetuned models (#75)
- Context warning for models with <8K context window (#77)

### Changed
- omt tools and system prompt injection moved from plugin to native registration
- Skip tool injection for models with `capabilities.toolcall=false` to save context tokens (#69)
- Sanitize markdown fences and trailing commas from malformed tool-call JSON (#69)

### Fixed
- oh-my-tiny tool schemas: nested `enum` arrays broke OpenAI strict JSON Schema validation
- Surface friendly error on ECONNREFUSED instead of stack trace (#76)

## [1.17.0] — 2026-08-07

### Added
- Unified command palette (`Ctrl+P`) searches across commands, agents, sessions, and skills with frecency ranking (#59)
- Subagent output rendered inline in parent session as collapsible preview (#87)
- Leader-key session navigation using vim-style hjkl (`<leader>h/j/k/l`) — replaces bare arrow keys (#88)
- OpenAPI spec and Scalar docs UI served at `/api/docs`
- First 5 Minutes quick-start section in user guide
- Comprehensive user manual and deployment verification guide

### Changed
- Session list moved from `<leader>l` to `<leader>o` (freed for sibling navigation)
- Code block concealment moved from `<leader>h` to `<leader>;` (freed for sibling navigation)
- System prompts: agent prompts compose with base instead of replacing
- System prompts: tool infrastructure separated from personality

### Fixed
- Command palette crash causing unrecoverable stuck/dimmed TUI state (#86)
- Non-interactive run mode (`bun dev run`) — SSE events now fully delivered before exit (#84)
- Docker multi-platform build — `TARGETARCH` moved to global scope in Dockerfile (#83)
- `modelSizeB` regex handles decimal model sizes like "3.5b" (#80)
- ErrorComponent double-fault from invalid `new URL("")` constructor
- Dialog-scoped ErrorBoundary for graceful dialog error recovery
- Release workflow: added buildx setup for multi-platform Docker builds
- File path whitespace trimming in read/edit/write tools

## [0.2.1] — 2026-07-06

### Added
- Agent Client Protocol (ACP) support for IDE integration (`tinycode acp` command, stdio transport)
- Reference VS Code extension with editor context injection and agent command routing
- ACP integration developer guide (`docs/acp-integration.md`)
- Session export to self-contained HTML files (`tinycode export --format html <session-id>`)
- Session tree sidebar toggleable in TUI with ASCII visualization (`<leader>b`)
- Plugin lifecycle hooks: `session.start`, `session.end`, `session.switch`, `session.model.change`
- Mock LLM provider for deterministic testing of session logic
- Compaction: deterministic file-operation tracking with XML blocks carried across chains
- Compaction: observation masking replaces old tool outputs with placeholders before summarization
- Compaction: conversation serialized to text format for summarization (prevents model continuation)
- Compaction: circuit breaker warns after 3+ compactions, suggesting new session approach
- Compaction: structured telemetry logging (pre/post token counts, model, timing, compaction number)
- Compaction: summary size capped at min(4096, 10% of usable context)
- Compaction: increased preserve_recent_tokens defaults (MIN 4K, MAX 20K tokens)
- Desktop app (Electron) with system tray integration, global hotkey (Cmd/Ctrl+Shift+T), auto-updates
- Desktop app features: persistent zoom level, window state, macOS dock badge, theme sync, platform-specific menus
- Desktop security: Content Security Policy headers, navigation origin validation, URL scheme validation
- Skill: `tc-doctor` for diagnosing tinycode configuration and environment issues
- Skill: `ai-slop-cleaner` for regression-safe code cleanup with deletion-first workflow
- Skill: comprehensive verification workflow with evidence ladder (`/verify`)
- Agent: `cluster-admin` persona for Kubernetes/OpenShift operations with `oc` CLI cheatsheet
- Documentation: comprehensive build guide for tinycode, container, and operator
- Documentation: positioning document (`why-tinycode`) covering sovereign AI and small-model design
- Documentation: troubleshooting, getting-started, cheatsheet, and SUPPORT files
- Documentation: OC CLI cheatsheet for cluster-admin agent users
- CI: Daily dependency audit workflow
- CI: Lint, typecheck, and test workflows with Playwright E2E tests
- AI SDK v7 migration with improved provider handling and streaming support
- Electron 42 upgrade (Chromium 148) with supply chain hardening

### Changed
- Compact prompt cutoff lowered from ≤9B to ≤8B parameters for more efficient small-model instructions
- Agent `personas` clarified: read-only intent vs hard permission enforcement (plan mode enforces)
- Provider filtering (`enabled_providers`, `disabled_providers`) now applies to locally-discovered providers

### Security
- Config API secret redaction (redact API keys, passwords in `/global/config` response)
- Enforce authentication on non-loopback network bind (prevent unsecured remote access)
- LLM retry cap (20 attempts) to prevent infinite retries
- Agent step limit (200 default) to prevent runaway loops
- RPC timeout (30 seconds) for LLM calls
- Ripgrep result limit (200 results) to prevent denial of service
- Timing-safe password comparison for auth tokens
- Command injection prevention via `execFileSync` (no shell interpretation)
- Security headers middleware for HTTP responses
- Remove .npmrc from git tracking, add to .gitignore for credential safety
- Electron: `setWindowOpenHandler` prevents uncontrolled new windows
- Electron: `shell.openExternal` URL scheme validation (http/https/mailto only)

### Fixed
- Provider filter applies to locally-discovered providers (Ollama, vLLM)
- Compaction: toMessage() replaced with session.findMessage() for robust message lookup
- Compaction: file part serialization in tracking, masking, and serialization logic (3 instances)
- Removed dead omt LSP stub tools
- vLLM provider health check for `tc-doctor` skill
- Qwen3 thinking mode disabled on vLLM to prevent output budget loops
- Test assertion updates and slow test (>30s) management
- WebSocket listener shutdown race condition (close before stop)
- TypeScript migration: resolved 292+ type errors, re-enabled CI typecheck
- AI SDK adapter buffer and instruction rules in mock provider
- Snapshot updates for help output and agent defaults
- SDK import paths and TUI/CLI type errors
- Plugin default exports and test skips for pre-existing failures

### Deprecated
- `@` reference syntax (still works for files) — use `/ask <agent>` for agent invocation

## [0.1.0] — 2026-06-26

Initial public release.

### Added
- Terminal UI (TUI) with session tree sidebar, conversation history, and model switching
- Web UI (SolidJS + TailwindCSS) for browser-based access
- Desktop app (Electron) for macOS, Windows, and Linux
- 24 built-in agents with compact variants for models ≤9B parameters
- 9 built-in skills (debug, trace, verify, deepinit, mcp-setup, tc-doctor, remember, claude-api, run)
- 5 bundled rules (coding-style, testing, security, git-workflow, performance)
- Local LLM support — native Ollama and vLLM auto-discovery with Kubernetes integration
- Cloud provider support — Anthropic, OpenAI, Google, OpenRouter
- MCP client integration for external tool servers
- Plugin system (@tinycode/plugin) with lifecycle hooks
- oh-my-tiny built-in plugin (notepad, wiki, state management, AST grep)
- Mock LLM provider for deterministic testing
- Session export to JSON and self-contained HTML
- Effect-based HTTP API server with SSE/WebSocket streaming
- `/ask <agent>` command for agent invocation
- Swarm tool for multi-agent orchestration
- Setup wizard with onboarding flow
- Model capability auto-detection from Ollama and vLLM metadata
- Reasoning model support (parse `<think>` blocks from vLLM)
- Daily dependency audit CI workflow
- Lint, typecheck, and test CI workflow
- Playwright E2E tests

### Security
- Timing-safe password comparison
- Command injection prevention (execFileSync)
- Security headers middleware
- Auth token deprecation warning for query parameter usage
- Config permission hardening (0600)
