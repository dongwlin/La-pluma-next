package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/maacore"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/sqlite"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/httpapi"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/lock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/paths"
	lpnruntime "github.com/dongwlin/La-pluma-next/apps/server/internal/runtime"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type Options struct {
	Recover         bool
	AllowLocalAdmin bool
	Build           string
}

type recoveryState struct {
	ErrorCode  string `json:"errorCode"`
	FailedStep string `json:"failedStep"`
	BackupPath string `json:"backupPath"`
	ReportPath string `json:"reportPath"`
	Detail     string `json:"detail"`
}

func Run(ctx context.Context, opts Options) error {
	cfg, err := config.Load(config.WithAllowLocalAdmin(opts.AllowLocalAdmin))
	if err != nil {
		return err
	}
	logger := logging.NewSlog(os.Stdout, slog.LevelInfo)
	if opts.Recover {
		return runRecovery(ctx, cfg, logger)
	}
	p := paths.New(cfg.DataDir)
	if err := p.EnsureDirs(); err != nil {
		return err
	}
	instanceLock, err := lock.Acquire(filepath.Join(cfg.DataDir, "server.lock"))
	if err != nil {
		return err
	}
	defer func() { _ = instanceLock.Release() }()
	c := clock.System{}
	store, err := sqlite.OpenAndMigrate(ctx, sqlite.MigrateOptions{Config: cfg, Paths: p, Clock: c, Logger: logger})
	if err != nil {
		var migrationErr *sqlite.MigrationError
		if errors.As(err, &migrationErr) {
			state := recoveryState{
				ErrorCode:  "migration.failed",
				FailedStep: stepLabel(migrationErr.FailedVersion),
				BackupPath: migrationErr.BackupPath,
				ReportPath: migrationErr.ReportPath,
				Detail:     migrationErr.Error(),
			}
			_ = writeRecoveryState(p.DataDir, state)
		}
		return err
	}
	defer func() { _ = store.Close() }()

	logsBuffer := logging.NewBuffer(5000)
	logsService := usecase.NewLogsService(logsBuffer)
	core := maacore.NewUnavailable()
	runService := usecase.NewRunService(store, store, store, core, c, logger, logsService)
	if _, recoverErr := runService.RecoverStartup(ctx); recoverErr != nil {
		return errors.New(recoverErr.Error())
	}
	defaults := profile.Connection{
		ADBPath: defaultADBPath(cfg), Address: defaultADBAddress(cfg),
		Config: defaultConfigName(), ClientType: cfg.ClientType,
	}
	profileService := usecase.NewProfileService(store, c, defaults, p.DataDir, cfg.MAAConfigDir)
	planService := usecase.NewPlanService(store, store, runService, store, store, c, logger, cfg.ClientType)
	configService := usecase.NewConfigService(store)
	taskCatalog := usecase.NewTaskCatalog()

	ready := &atomic.Bool{}
	api, err := httpapi.New(httpapi.Dependencies{
		Config: cfg, RunService: runService, ProfileService: profileService,
		PlanService: planService, ConfigService: configService, LogsService: logsService,
		TaskCatalog: taskCatalog, Logger: logger, Build: opts.Build,
		Readiness: func() bool { return ready.Load() },
	})
	if err != nil {
		return fmt.Errorf("build http api: %w", err)
	}
	server := lpnruntime.New(cfg, api.Handler(), logger, ready)
	runService.Start(ctx)
	if err := server.Start(); err != nil {
		runService.Close(context.Background())
		return err
	}
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownCtx)
	runCloseCtx, runCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer runCancel()
	runService.Close(runCloseCtx)
	coreCtx, coreCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer coreCancel()
	_ = core.Close(coreCtx)
	return nil
}

func runRecovery(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	info := lpnruntime.RecoveryInfo{
		ErrorCode: "manual_recovery", DataDir: cfg.DataDir,
		ReportPath: filepath.Join(cfg.DataDir, "migration-report.json"),
	}
	if data, err := os.ReadFile(filepath.Join(cfg.DataDir, "recovery-state.json")); err == nil {
		var state recoveryState
		if json.Unmarshal(data, &state) == nil {
			info.ErrorCode = state.ErrorCode
			info.FailedStep = state.FailedStep
			info.BackupPath = state.BackupPath
			info.ReportPath = state.ReportPath
			info.Detail = state.Detail
		}
	}
	addr := net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", cfg.Port))
	return lpnruntime.ServeRecovery(ctx, addr, info, logger)
}

func writeRecoveryState(dataDir string, state recoveryState) error {
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dataDir, "recovery-state.json"), append(data, '\n'), 0o600)
}

func stepLabel(version int64) string {
	if version <= 0 {
		return "preflight"
	}
	return fmt.Sprintf("v%d", version)
}

func defaultADBPath(cfg config.Config) string {
	if cfg.ADBPath != "" {
		return cfg.ADBPath
	}
	if runtime.GOOS == "darwin" {
		return "/opt/homebrew/bin/adb"
	}
	if runtime.GOOS == "windows" {
		return "adb.exe"
	}
	return "/usr/bin/adb"
}

func defaultADBAddress(cfg config.Config) string {
	if cfg.ADBAddress != "" {
		return cfg.ADBAddress
	}
	return "127.0.0.1:16384"
}

func defaultConfigName() string {
	if runtime.GOOS == "darwin" {
		return "CompatMac"
	}
	return "CompatPOSIXShell"
}
