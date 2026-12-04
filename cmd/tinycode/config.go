package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/bobbyjohnstx/tinycode/internal/agent"
	authpkg "github.com/bobbyjohnstx/tinycode/internal/auth"
	"github.com/bobbyjohnstx/tinycode/internal/bus"
	"github.com/bobbyjohnstx/tinycode/internal/config"
	"github.com/bobbyjohnstx/tinycode/internal/formatter"
	"github.com/bobbyjohnstx/tinycode/internal/lsp"
	"github.com/bobbyjohnstx/tinycode/internal/permission"
	"github.com/bobbyjohnstx/tinycode/internal/plugin"
	"github.com/bobbyjohnstx/tinycode/internal/project"
	"github.com/bobbyjohnstx/tinycode/internal/provider"
	"github.com/bobbyjohnstx/tinycode/internal/safego"
	"github.com/bobbyjohnstx/tinycode/internal/server"
	"github.com/bobbyjohnstx/tinycode/internal/session"
	"github.com/bobbyjohnstx/tinycode/internal/storage"
	"github.com/bobbyjohnstx/tinycode/internal/tool"
)

var logFile io.Closer

func setupLogger() {
	levelStr := os.Getenv("TINYCODE_LOG_LEVEL")
	if levelStr == "" {
		dir, _ := os.Getwd()
		if cfg, err := config.Load(dir); err == nil && cfg.LogLevel != "" {
			levelStr = cfg.LogLevel
		}
	}

	level := slog.LevelInfo
	switch strings.ToLower(levelStr) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	dataDir := config.DataDir()
	os.MkdirAll(dataDir, 0o700)

	logPath := filepath.Join(dataDir, "tinycode.log")
	f, err := openRotatingLog(logPath, logMaxBytes, logMaxFiles)
	if err != nil {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
		slog.Warn("failed to open log file, falling back to stderr", "path", logPath, "error", err)
		return
	}

	logFile = f
	slog.SetDefault(slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: level})))
}

// ensureProject upserts the working directory into the project table
// so the web UI's project picker can find it.
func ensureProject(db *sql.DB, dir string) {
	p := project.FromDirectory(dir)
	_, err := db.Exec(
		`INSERT INTO project (id, worktree, vcs, time_created, time_updated, time_initialized, sandboxes)
		 VALUES (?, ?, ?, ?, ?, ?, '[]')
		 ON CONFLICT(id) DO UPDATE SET time_updated = ?`,
		p.ID, p.Worktree, p.VCS, p.Time.Created, p.Time.Updated, p.Time.Initialized, p.Time.Updated,
	)
	if err != nil {
		slog.Warn("failed to register project", "dir", dir, "error", err)
	}
}

func initDependencies() (*bus.Bus, *storage.DB, *config.Info) {
	b := bus.New()

	db, err := storage.Open(storage.DefaultPath())
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}

	dir, _ := os.Getwd()
	cfg, err := config.Load(dir)
	if err != nil {
		slog.Warn("failed to load config", "error", err)
		cfg = &config.Info{}
	}

	return b, db, cfg
}

// isLocalhostAddr returns true if the given host string resolves to a
// loopback address (127.0.0.1, ::1, localhost).
func isLocalhostAddr(host string) bool {
	switch host {
	case "127.0.0.1", "::1", "localhost":
		return true
	}
	return false
}

// validateNoAuthSafety checks whether running without authentication is safe
// for the given bind address. It returns:
//   - ("", nil) when the address is localhost (always safe)
//   - ("warn", nil) when TINYCODE_FORCE_NO_AUTH overrides the check
//   - ("", error) when auth is disabled on a non-localhost address without override
func validateNoAuthSafety(host string, forceNoAuth bool) (string, error) {
	if isLocalhostAddr(host) {
		return "", nil
	}
	if forceNoAuth {
		return "warn", nil
	}
	return "", fmt.Errorf("refusing to start: authentication is disabled on non-localhost address %q; bind to localhost, enable auth, or set TINYCODE_FORCE_NO_AUTH=1 to override", host)
}

// checkNoAuthSafety exits with an error if authentication is disabled on a
// non-localhost bind address, unless TINYCODE_FORCE_NO_AUTH is set.
func checkNoAuthSafety(host string) {
	level, err := validateNoAuthSafety(host, os.Getenv("TINYCODE_FORCE_NO_AUTH") != "")
	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	if level == "warn" {
		slog.Warn("running without authentication on a non-localhost address — this is a security risk", "host", host)
	}
}

// generateToken produces a cryptographically random 64-character hex token
// for authenticating HTTP requests between the TUI client and the embedded server.
func generateToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		slog.Error("failed to generate auth token", "error", err)
		os.Exit(1)
	}
	return hex.EncodeToString(b)
}

// loadOrCreateWebToken returns a stable auth token for web mode by reading
// from a file in the data directory. If the file does not exist or is invalid,
// a new token is generated and persisted. This ensures browser tabs from
// previous server sessions remain authenticated after a server restart.
func loadOrCreateWebToken() string {
	tokenPath := filepath.Join(config.DataDir(), "web_token")
	if data, err := os.ReadFile(tokenPath); err == nil {
		token := strings.TrimSpace(string(data))
		if len(token) == 64 {
			return token
		}
	}
	token := generateToken()
	os.MkdirAll(config.DataDir(), 0o700)
	if err := os.WriteFile(tokenPath, []byte(token+"\n"), 0o600); err != nil {
		slog.Warn("failed to persist web token", "error", err)
	}
	return token
}

func serverConfig(cfg *config.Info, serveWebUI bool) server.Config {
	port := 4096
	host := "127.0.0.1"

	if cfg.Server != nil {
		if cfg.Server.Port != nil {
			port = *cfg.Server.Port
		}
		if cfg.Server.Host != "" {
			host = cfg.Server.Host
		}
	}

	if v := os.Getenv("TINYCODE_PORT"); v != "" {
		fmt.Sscanf(v, "%d", &port)
	}
	if v := os.Getenv("TINYCODE_HOST"); v != "" {
		host = v
	}

	dir, _ := os.Getwd()

	return server.Config{
		Port:         port,
		Hostname:     host,
		ServeWebUI:   serveWebUI,
		WebUIDir:     os.Getenv("TINYCODE_WEB_DIR"),
		Directory:    dir,
		DefaultModel: cfg.Model,
		DefaultAgent: cfg.DefaultAgent,
		Version:      version,
	}
}

func initAgentRegistry(cfg *config.Info, directory string) *agent.Registry {
	defaultPerms := agent.DefaultPerms
	var userPerms permission.Ruleset
	if cfg.Permission != nil {
		userPerms = permission.FromConfig(cfg.Permission.Allow, cfg.Permission.Deny)
	}

	reg := agent.NewRegistry()
	if err := reg.LoadDefaults(defaultPerms, userPerms); err != nil {
		slog.Warn("failed to load default agents", "error", err)
	}
	reg.LoadUserAgents(config.ConfigDir(), directory, defaultPerms, userPerms)

	if len(cfg.Agents) > 0 {
		overrides := make(map[string]agent.ConfigOverride, len(cfg.Agents))
		for name, raw := range cfg.Agents {
			var co agent.ConfigOverride
			if err := json.Unmarshal(raw, &co); err != nil {
				slog.Warn("failed to parse agent config override", "agent", name, "error", err)
				continue
			}
			overrides[name] = co
		}
		reg.ApplyConfigOverrides(overrides, defaultPerms, userPerms)
	}

	return reg
}

func initTooling(b *bus.Bus, directory string, db *sql.DB, cfg ...*config.Info) (*tool.Registry, *permission.Service, *tool.Context) {
	permSvc := permission.NewService(b)
	subagentBudget := &atomic.Int32{}
	subagentBudget.Store(20)
	toolCtx := &tool.Context{
		Directory:      directory,
		Perms:          permSvc,
		Bus:            b,
		DB:             db,
		JobManager:     session.NewJobManager(b),
		SubagentCount:  &atomic.Int32{},
		SubagentBudget: subagentBudget,
		TaskRoundDone:  &atomic.Bool{},
	}
	if len(cfg) > 0 && cfg[0] != nil {
		runner := formatter.Resolve(cfg[0].Formatter)
		toolCtx.FormatFile = runner.Format
		if cfg[0].AutoApprove != nil && *cfg[0].AutoApprove {
			toolCtx.AutoApprove = true
		}
	}
	if len(cfg) > 0 && cfg[0] != nil && cfg[0].ToolOutput != nil {
		to := cfg[0].ToolOutput
		maxLines, maxBytes := 0, 0
		if to.MaxLines != nil {
			maxLines = *to.MaxLines
		}
		if to.MaxBytes != nil {
			maxBytes = *to.MaxBytes
		}
		tool.ConfigureOutputLimits(maxLines, maxBytes)
	}
	if db != nil {
		ensureProject(db, directory)
		proj := project.FromDirectory(directory)
		permSvc.SetStore(permission.NewSQLiteRuleStore(db), proj.ID)
	}
	// Discover path-scoped rules and store on the tool context.
	configDir := config.ConfigDir()
	var scopedRules []tool.ScopedRule
	for _, r := range session.DiscoverRules(directory, configDir) {
		if len(r.Globs) > 0 {
			scopedRules = append(scopedRules, tool.ScopedRule{
				Path:    r.Path,
				Content: r.Content,
				Globs:   r.Globs,
			})
		}
	}
	if len(scopedRules) > 0 {
		toolCtx.ScopedRules = tool.NewSafeScopedRules(scopedRules)
	}

	toolReg := tool.NewRegistry(toolCtx)
	tool.RegisterBuiltins(toolReg)
	bc := tool.BuiltinConfig{
		ConfigDir:  configDir,
		ProjectDir: directory,
	}
	if len(cfg) > 0 && cfg[0] != nil && cfg[0].Skills != nil {
		bc.SkillPaths = cfg[0].Skills.Paths
	}
	if notesEnabledFromConfig(cfg...) {
		bc.NotesDir = config.NotesDir(directory)
	}
	tool.RegisterConditional(toolReg, bc)
	return toolReg, permSvc, toolCtx
}

// notesEnabledFromConfig returns true when model notes are enabled.
// Default is true (feature is on unless explicitly disabled).
func notesEnabledFromConfig(cfg ...*config.Info) bool {
	if len(cfg) == 0 || cfg[0] == nil {
		return true
	}
	c := cfg[0]
	if c.Notes == nil || c.Notes.Enabled == nil {
		return true
	}
	return *c.Notes.Enabled
}

// applyConfigPermissions wires config allow/deny into the permission service
// and disables tools that are globally denied. Shared by run, tui, serve, and acp.
func applyConfigPermissions(permSvc *permission.Service, toolReg *tool.Registry, cfg *config.Info) {
	if cfg == nil || cfg.Permission == nil {
		return
	}
	configRules := permission.FromConfig(cfg.Permission.Allow, cfg.Permission.Deny)
	permSvc.SetBaseRules(configRules)
	disabled := permission.Disabled(toolReg.List(), configRules)
	toolReg.SetDisabled(disabled)
}

func initLSP(dir string, cfg *config.Info, toolReg *tool.Registry) *lsp.Manager {
	var lspCfg *lsp.Config
	if cfg.LSP != nil {
		lspCfg = &lsp.Config{
			Enabled: cfg.LSP.Enabled,
			Timeout: cfg.LSP.Timeout,
		}
		if cfg.LSP.Servers != nil {
			lspCfg.Servers = make(map[string]lsp.ServerConfig, len(cfg.LSP.Servers))
			for k, v := range cfg.LSP.Servers {
				lspCfg.Servers[k] = lsp.ServerConfig{
					Command:  v.Command,
					Args:     v.Args,
					Disabled: v.Disabled,
					Env:      v.Env,
				}
			}
		}
	}
	mgr := lsp.NewManager(dir, lspCfg)
	lsp.RegisterTools(toolReg, mgr)
	return mgr
}

func initBuiltins(toolReg *tool.Registry) *plugin.BuiltinManager {
	bm := plugin.NewBuiltinManager()
	bm.Register(plugin.NewContextPruningPlugin())
	bm.Register(plugin.NewNotifyPlugin())
	bm.Register(plugin.NewCodeReviewPlugin())
	bm.Register(plugin.NewHandoffPlugin())

	// Register builtin tools with the tool registry so the LLM can call them.
	for _, bt := range bm.AllTools() {
		bt := bt // capture loop variable
		toolReg.Register(&tool.Def{
			ID:          bt.Name,
			Description: bt.Description,
			Parameters:  bt.Parameters,
			Permission:  "plugin",
			Execute: func(ctx context.Context, tc *tool.Context, args json.RawMessage) (*tool.ExecuteResult, error) {
				if tc != nil && tc.Directory != "" {
					ctx = plugin.WithDirectory(ctx, tc.Directory)
				}
				result, err := bm.CallTool(ctx, bt.Name, args)
				if err != nil {
					return &tool.ExecuteResult{Output: err.Error(), IsError: true}, nil
				}
				return &tool.ExecuteResult{Output: result}, nil
			},
		})
	}

	return bm
}

func wireToolBeforeHook(toolCtx *tool.Context, mgr *plugin.Manager, shellRunner *plugin.ShellHookRunner) {
	toolCtx.BeforeHook = func(sessionID, toolName, toolArgs string) ([]string, error) {
		return plugin.DispatchToolExecBefore(mgr, plugin.ToolExecBeforeEvent{
			SessionID: sessionID,
			ToolName:  toolName,
			ToolArgs:  toolArgs,
		}, shellRunner)
	}
	toolCtx.ShellEnvHook = func(sessionID, directory string, env map[string]string) map[string]string {
		out, err := plugin.DispatchShellEnv(mgr, plugin.ShellEnvInput{
			SessionID: sessionID,
			Directory: directory,
			Env:       env,
		})
		if err != nil || out == nil {
			return env
		}
		return out.Env
	}
}

// wirePermissionAskHook installs a synchronous AskInterceptor so plugin
// permission.ask hooks (e.g. safety-net) can deny before the UI prompt.
func wirePermissionAskHook(permSvc *permission.Service, mgr *plugin.Manager) {
	if permSvc == nil {
		return
	}
	permSvc.SetAskInterceptor(func(req permission.Request) error {
		out, err := plugin.DispatchPermissionAsk(mgr, plugin.PermissionInput{
			SessionID:  req.SessionID,
			ToolName:   permissionAskToolName(req),
			ToolArgs:   permissionAskToolArgs(req),
			Permission: req.Permission,
		})
		if err != nil {
			return fmt.Errorf("permission hook: %w", err)
		}
		if out != nil && !out.Allowed {
			if out.Reason != "" {
				return fmt.Errorf("%w: %s", permission.ErrRejected, out.Reason)
			}
			return permission.ErrRejected
		}
		return nil
	})
}

func permissionAskToolName(req permission.Request) string {
	if req.Metadata != nil {
		if tool, ok := req.Metadata["tool"].(string); ok && tool != "" {
			return tool
		}
	}
	return req.Permission
}

// permissionAskToolArgs prefers shell Metadata["command"] so safety-net
// matchDangerous(input.ToolArgs) sees the raw command string.
func permissionAskToolArgs(req permission.Request) string {
	if req.Metadata != nil {
		if cmd, ok := req.Metadata["command"].(string); ok && cmd != "" {
			return cmd
		}
		if args, ok := req.Metadata["args"].(string); ok && args != "" {
			return args
		}
	}
	if len(req.Patterns) > 0 {
		return req.Patterns[0]
	}
	return ""
}

func wireToolAfterHook(toolCtx *tool.Context, mgr *plugin.Manager, bm *plugin.BuiltinManager, shellRunner *plugin.ShellHookRunner) {
	toolCtx.AfterHook = func(sessionID, toolName, toolArgs, output string, isError bool) (string, bool, bool, []string) {
		modified := false

		// Run builtin hooks first (e.g., context-pruning).
		if bm != nil {
			if modOut, modErr, changed := bm.DispatchToolExecAfter(context.Background(), toolName, toolArgs, output, isError); changed {
				output = modOut
				isError = modErr
				modified = true
			}
		}

		// Then run external plugin hooks, followed by shell hooks.
		result, err := plugin.DispatchToolExecAfter(mgr, plugin.ToolExecAfterEvent{
			SessionID: sessionID,
			ToolName:  toolName,
			Output:    output,
			IsError:   isError,
		}, shellRunner)
		var additionalContext []string
		if err == nil && result != nil {
			if result.Output != "" {
				output = result.Output
				isError = result.IsError
				modified = true
			}
			additionalContext = result.AdditionalContext
		}

		if modified || len(additionalContext) > 0 {
			return output, isError, modified, additionalContext
		}
		return "", false, false, nil
	}
}

func startDiscovery(ctx context.Context, reg *provider.Registry, b *bus.Bus, cfg *config.Info) *provider.Discovery {
	disc := provider.NewDiscovery(reg, b)

	ollamaURL := "http://127.0.0.1:11434"
	lmStudioURL := "http://127.0.0.1:1234"
	vllmURL := ""

	// Read provider endpoints from config (env vars override below)
	if pc, ok := cfg.Provider["ollama"]; ok && pc.Options != nil {
		if u, ok := pc.Options["baseURL"].(string); ok && u != "" {
			ollamaURL = strings.TrimSuffix(strings.TrimSuffix(u, "/"), "/v1")
		}
	}
	if pc, ok := cfg.Provider["lm-studio"]; ok && pc.Options != nil {
		if u, ok := pc.Options["baseURL"].(string); ok && u != "" {
			lmStudioURL = strings.TrimSuffix(strings.TrimSuffix(u, "/"), "/v1")
		}
	}
	if pc, ok := cfg.Provider["vllm"]; ok && pc.Options != nil {
		if u, ok := pc.Options["baseURL"].(string); ok && u != "" {
			vllmURL = strings.TrimSuffix(strings.TrimSuffix(u, "/"), "/v1")
		}
	}

	if v := os.Getenv("TINYCODE_OLLAMA_HOST"); v != "" {
		ollamaURL = v
	} else if v := os.Getenv("OLLAMA_HOST"); v != "" {
		ollamaURL = v
	}
	if v := os.Getenv("TINYCODE_LMSTUDIO_HOST"); v != "" {
		lmStudioURL = v
	}
	if v := os.Getenv("TINYCODE_VLLM_HOST"); v != "" {
		vllmURL = v
	}

	if cfg.EnabledProviders != nil || cfg.DisabledProviders != nil {
		reg.SetFilters(cfg.EnabledProviders, cfg.DisabledProviders)
	}

	// Wire auto-profiling config from provider.ollama.options.auto_profile
	if ollamaCfg, ok := cfg.Provider["ollama"]; ok && ollamaCfg.Options != nil {
		if apRaw, ok := ollamaCfg.Options["auto_profile"]; ok {
			data, _ := json.Marshal(apRaw)
			var apCfg provider.AutoProfileConfig
			if err := json.Unmarshal(data, &apCfg); err == nil {
				disc.SetAutoProfile(&apCfg)
			} else {
				slog.Warn("failed to parse auto_profile config", "error", err)
			}
		}
	}

	// Apply config-based context length overrides after discovery registers models.
	// provider.<name>.options.contextLength overrides the API-reported (or inferred) value.
	applyConfigContextLengths(cfg, reg)

	// Forward config options (apiKey, etc.) to discovery so they're included
	// when registering providers.
	for provID, pc := range cfg.Provider {
		if pc.Options != nil {
			disc.SetProviderOptions(provID, pc.Options)
		}
	}

	disc.Start(ctx, ollamaURL, vllmURL, lmStudioURL)

	apiKey := os.Getenv("OPENROUTER_API_KEY")
	if apiKey == "" {
		if store, err := authpkg.Open(authpkg.DefaultPath()); err == nil {
			apiKey = store.APIKey("openrouter")
		}
	}
	if apiKey != "" {
		key := apiKey
		safego.Go(func() {
			var lastErr error
			for attempt := 1; attempt <= 3; attempt++ {
				if err := disc.DiscoverOpenRouter(ctx, key); err != nil {
					lastErr = err
					slog.Warn("openrouter discovery failed", "attempt", attempt, "error", err)
					select {
					case <-ctx.Done():
						return
					case <-time.After(time.Duration(attempt) * time.Second):
					}
					continue
				}
				return
			}
			if lastErr != nil {
				slog.Warn("openrouter discovery exhausted retries", "error", lastErr)
			}
		})
	}

	registerConfigProviders(reg, cfg)

	// Fail-open remote catalog merge (${TINYCODE_MODELS_URL}/api.json).
	provider.ApplyRemoteCatalog(ctx, reg)

	return disc
}

// applyConfigContextLengths sets a registry callback that overrides model
// context limits from provider config. Called once; the callback fires each
// time a provider is registered or updated by discovery.
func applyConfigContextLengths(cfg *config.Info, reg *provider.Registry) {
	if cfg == nil {
		return
	}
	for providerID, pc := range cfg.Provider {
		if pc.Options == nil {
			continue
		}
		ctxRaw, ok := pc.Options["contextLength"]
		if !ok {
			continue
		}
		var ctxLen int
		switch v := ctxRaw.(type) {
		case float64:
			ctxLen = int(v)
		case int:
			ctxLen = v
		}
		if ctxLen <= 0 {
			continue
		}
		slog.Info("config context length override", "provider", providerID, "contextLength", ctxLen)
		reg.SetContextOverride(providerID, ctxLen)
	}
}

// registerConfigProviders registers custom API providers from config that
// aren't handled by the discovery loop (Ollama, vLLM, LM Studio, OpenRouter).
func registerConfigProviders(reg *provider.Registry, cfg *config.Info) {
	knownDiscovery := map[string]bool{
		"ollama":     true,
		"vllm":       true,
		"lm-studio":  true,
		"openrouter": true,
	}

	for id, pc := range cfg.Provider {
		if knownDiscovery[id] {
			continue
		}
		if len(pc.Models) == 0 {
			continue
		}

		baseURL := ""
		apiKey := ""
		name := id
		if pc.Options != nil {
			if u, ok := pc.Options["baseURL"].(string); ok {
				baseURL = u
			}
			if k, ok := pc.Options["apiKey"].(string); ok {
				apiKey = k
			}
			if n, ok := pc.Options["name"].(string); ok {
				name = n
			}
		}
		if baseURL == "" {
			slog.Warn("custom provider has no baseURL, skipping", "provider", id)
			continue
		}

		// Strip trailing /v1 — the LLM client factory adds it.
		baseURL = strings.TrimSuffix(strings.TrimSuffix(baseURL, "/"), "/v1")

		headers := copyStringMap(pc.Headers)
		if pc.Options != nil {
			mergeHeadersFromOptions(headers, pc.Options["headers"])
		}

		models := make(map[string]*provider.Model, len(pc.Models))
		for modelID, mc := range pc.Models {
			contextLen := 8192
			outputLen := 4096
			if mc.Limit != nil {
				if mc.Limit.Context > 0 {
					contextLen = mc.Limit.Context
				}
				if mc.Limit.Output > 0 {
					outputLen = mc.Limit.Output
				}
			}

			modelHeaders := copyStringMap(headers)
			models[modelID] = &provider.Model{
				ID:         modelID,
				ProviderID: id,
				Name:       modelID,
				API: provider.ModelAPI{
					ID:  modelID,
					URL: baseURL,
					NPM: pc.NPM,
				},
				Status:  "active",
				Headers: modelHeaders,
				Options: map[string]any{"api_key": apiKey},
				Limit:   provider.ModelLimit{Context: contextLen, Output: outputLen},
				Capabilities: provider.ModelCaps{
					Temperature: true,
					ToolCall:    true,
					Input:       provider.ModalityCaps{Text: true},
					Output:      provider.ModalityCaps{Text: true},
				},
			}
		}

		reg.Register(&provider.Info{
			ID:      id,
			Name:    name,
			Source:  "config",
			Env:     pc.Env,
			Options: pc.Options,
			Models:  models,
		})

		slog.Info("registered config provider", "provider", id, "models", len(models))
	}
}

func copyStringMap(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func mergeHeadersFromOptions(dst map[string]string, raw any) {
	switch h := raw.(type) {
	case map[string]string:
		for k, v := range h {
			dst[k] = v
		}
	case map[string]any:
		for k, v := range h {
			if s, ok := v.(string); ok {
				dst[k] = s
			}
		}
	}
}

func loadConfigPlugins(mgr *plugin.Manager, toolReg *tool.Registry, cfg *config.Info, dir string) {
	mgr.SetDirectory(dir)
	mgr.SetToolRegistry(toolReg)
	if len(cfg.Plugins) == 0 {
		return
	}
	specs, err := plugin.ParsePluginConfig(cfg.Plugins)
	if err != nil {
		slog.Warn("failed to parse plugin config", "error", err)
		return
	}
	for _, spec := range specs {
		if _, err := mgr.Load(spec.Name, spec.Options); err != nil {
			if errors.Is(err, plugin.ErrPluginSkipped) {
				continue
			}
			slog.Warn("failed to load plugin", "name", spec.Name, "error", err)
		}
	}
}
