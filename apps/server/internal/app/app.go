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
	"strings"
	"sync/atomic"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/adb"
	emulatoradapter "github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/emulator"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/files"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/maacore"
	maintenanceadapter "github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/maintenance"
	notifyadapter "github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/notify"
	previewadapter "github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/preview"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/prts"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/sqlite"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/domain/profile"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/httpapi"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/clock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/lock"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/logging"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/paths"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

type Options struct {
	Recover bool
	Build   string
}

type recoveryState struct {
	ErrorCode  string `json:"errorCode"`
	FailedStep string `json:"failedStep"`
	BackupPath string `json:"backupPath"`
	ReportPath string `json:"reportPath"`
	Detail     string `json:"detail"`
}

func Run(ctx context.Context, opts Options) (runErr error) {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := logging.NewSlog(os.Stdout, slog.LevelInfo)
	if opts.Recover {
		return runRecovery(ctx, cfg, logger)
	}
	if len(cfg.LegacyWebRTCEnv) > 0 {
		logger.Warn("legacy WebRTC environment variables are ignored; live preview is now built into the server and no external ScrcpyOverWebRTC setup is required; see docs/guides/migration.md for cleanup",
			"variables", strings.Join(cfg.LegacyWebRTCEnv, ", "))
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
	attemptState, crashLoop, stateErr := recordStartupAttempt(cfg.DataDir, time.Now())
	if stateErr != nil {
		return stateErr
	}
	if crashLoop {
		state := recoveryState{
			ErrorCode:  "startup.crash_loop",
			FailedStep: fmt.Sprintf("startup attempt %d", attemptState.Attempts),
			Detail:     fmt.Sprintf("连续 %d 次启动未成功，已进入恢复模式以免容器重启循环；修复后删除 %s 再重启。", attemptState.Attempts, filepath.Join(cfg.DataDir, startupStateFile)),
		}
		if attemptState.LastError != "" {
			state.Detail += " 最近错误：" + attemptState.LastError
		}
		if existing, ok := readRecoveryState(cfg.DataDir); ok {
			if existing.BackupPath != "" {
				state.BackupPath = existing.BackupPath
			}
			if existing.ReportPath != "" {
				state.ReportPath = existing.ReportPath
			}
		}
		return runRecoveryInfo(ctx, cfg, logger, state)
	}
	defer func() {
		if runErr != nil {
			recordStartupFailure(cfg.DataDir, runErr)
		}
	}()
	configuredResourceRoot := resolveResourceRoot(cfg.ResourceDir, cfg.CoreDir)
	cfg.CoreDir, cfg.ResourceDir = usecase.ResolveActiveMaintenanceDirs(
		cfg.DataDir, cfg.CoreDir, cfg.ResourceDir, cfg.ResourceDirExplicit,
	)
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
	logStore, err := files.NewLogStore(p.LogsDir)
	if err != nil {
		return err
	}
	_, _, _ = logStore.Prune(c.Now().UnixMilli(), usecase.DefaultLogMaxAgeMs, usecase.DefaultLogMaxBytes)
	logsService := usecase.NewLogsService(logsBuffer, logStore)
	notificationService := usecase.NewNotificationService(store, c, logger)
	notifyadapter.RegisterChannels(notificationService)
	core := openCore(cfg, p.DataDir, logger)
	resourceRoot := resolveResourceRoot(cfg.ResourceDir, cfg.CoreDir)
	referenceStore := files.NewReferenceStore(
		cfg.DataDir, resourceRoot, cfg.ActivityURL, cfg.GameDataBaseURL, cfg.PenguinBaseURL,
	)
	dataService := usecase.NewDataService(store, store, store, referenceStore, c, cfg.ClientType)
	runService := usecase.NewRunService(store, store, store, core, c, logger, logsService)
	runService.SetDataDir(p.DataDir)
	runService.SetTaskParamResolver(files.NewTaskResolver(cfg.ResolvedMAAConfigDir()))
	runService.SetDataService(dataService)
	runService.SetCopilotProgress(store)
	runService.SetNotifier(notificationService)
	if _, recoverErr := runService.RecoverStartup(ctx); recoverErr != nil {
		return errors.New(recoverErr.Error())
	}
	defaults := profile.Connection{
		ADBPath: defaultADBPath(cfg), Address: defaultADBAddress(cfg),
		Config: defaultConfigName(), ClientType: cfg.ClientType,
	}
	adbAdapter := adb.New()
	if _, resolveErr := adbAdapter.ResolveADBPath(defaults.ADBPath); resolveErr != nil {
		logger.Warn("configured adb path is not resolvable; device operations will report a clear error until ADB_PATH or the profile adb path is fixed", "error", resolveErr.Error())
	}
	runtimeAdapter := emulatoradapter.New()
	runService.SetConnectionDefaults(defaults)
	runService.SetADBPathResolver(adbAdapter)
	runService.SetDeviceRuntime(runtimeAdapter)
	deviceService := usecase.NewDeviceService(core, adbAdapter, store, c, logger, defaults)
	deviceService.SetRuntime(runtimeAdapter)
	deviceService.SetInterrupter(runService)
	profileService := usecase.NewProfileService(store, c, defaults, p.DataDir, cfg.MAAConfigDir)
	profileService.SetSettings(store)
	profileService.SetLogger(logger)
	profileService.SetLegacyProfileSource(files.NewLegacyProfileSource(cfg.ResolvedMAAConfigDir()))
	if err := profileService.EnsureDefaultProfile(ctx); err != nil {
		return fmt.Errorf("ensure default execution profile: %w", err)
	}
	deviceService.Start(context.Background())
	previewGateway := previewadapter.New(previewadapter.Options{
		UDPPort:        cfg.PreviewUDPPort,
		AdvertisedHost: cfg.PreviewAdvertisedHost,
		Logger:         logger,
	})
	previewService := usecase.NewPreviewService(store, previewGateway, c, logger)
	previewService.SetDevicePort(deviceService)
	planService := usecase.NewPlanService(store, store, runService, store, store, c, logger, cfg.ClientType)
	configService := usecase.NewConfigService(store)
	assetStore := files.NewAssetStore(resourceRoot, cfg.GameAssetDir)
	assetService := usecase.NewAssetService(assetStore)
	configService.SetOperatorDirectory(assetService)
	trainingService := usecase.NewTrainingService(store, store, dataService, assetService, referenceStore, c, cfg.ClientType)
	trainingService.SetNotifier(notificationService)
	copilotService := usecase.NewCopilotService(prts.NewClient(cfg.PRTSBaseURL), referenceStore, store, store, files.NewCopilotFileStore(cfg.DataDir))
	copilotService.SetSnapshots(store)
	infrastService := usecase.NewInfrastService(files.NewInfrastFileStore(cfg.ResolvedMAAConfigDir()))
	maintenanceService := usecase.NewMaintenanceService(
		store, maintenanceadapter.New(maintenanceadapter.Options{}), c, logger,
		usecase.MaintenanceOptions{
			DataDir: p.DataDir, CoreDir: cfg.CoreDir, ResourceDir: resourceRoot,
			BaseResourceDir: configuredResourceRoot, ResourceExplicit: cfg.ResourceDirExplicit,
			CoreVersion: func() string { return core.State().Version },
		},
	)
	maintenanceService.SetRunRepository(store)
	maintenanceService.SetNotifier(notificationService)
	maintenanceService.SetReferenceData(referenceStore)
	reloader := &maintenanceReloader{
		core: core, runs: runService, device: deviceService,
		references: referenceStore, assets: assetStore, assetService: assetService,
		userDir: filepath.Join(p.DataDir, "maa"), logger: logger,
	}
	maintenanceService.SetReloader(reloader)
	if initErr := maintenanceService.Init(ctx); initErr != nil {
		return errors.New(initErr.Detail)
	}
	scheduler := usecase.NewScheduler(planService, store, store, c, logger, logsService, cfg.ClientType)
	planService.SetScheduler(scheduler)
	planService.SetDataService(dataService)
	profileService.SetScheduler(scheduler)
	trainingService.SetScheduler(scheduler)
	runService.SetCompletionHook(trainingService.HandleRunCompletion)
	scheduler.SetAdmissionGate(deviceService.Reconciled)
	deviceService.SetReadyHook(scheduler.StartClock)
	scheduler.SyncAll(ctx)
	deviceService.StartAutoReconcile(ctx)
	taskCatalog := usecase.NewTaskCatalog()

	ready := &atomic.Bool{}
	api, err := httpapi.New(httpapi.Dependencies{
		Config: cfg, RunService: runService, ProfileService: profileService,
		PlanService: planService, DeviceService: deviceService, ConfigService: configService,
		LogsService: logsService, AssetService: assetService, DataService: dataService,
		TrainingService: trainingService, CopilotService: copilotService,
		InfrastService: infrastService, NotificationService: notificationService,
		MaintenanceService: maintenanceService, PreviewService: previewService,
		TaskCatalog: taskCatalog,
		Logger:      logger, Build: opts.Build,
		Readiness: func() bool {
			return ready.Load() && core.Available() && deviceService.Reconciled()
		},
	})
	if err != nil {
		return fmt.Errorf("build http api: %w", err)
	}
	server := newHTTPServer(cfg, api.Handler(), logger, ready)
	runService.Start(context.Background())
	previewService.Start(ctx)
	if err := server.Start(); err != nil {
		previewService.Close()
		runService.Close(context.Background())
		return err
	}
	stopReset := scheduleStartupReset(cfg.DataDir)
	defer stopReset()
	<-ctx.Done()
	maintenanceCtx, maintenanceCancel := context.WithTimeout(context.Background(), 5*time.Second)
	maintenanceService.Shutdown(maintenanceCtx)
	maintenanceCancel()
	schedulerCtx, schedulerCancel := context.WithTimeout(context.Background(), 5*time.Second)
	scheduler.Close(schedulerCtx)
	schedulerCancel()
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
	runService.Shutdown(stopCtx)
	stopCancel()
	httpCtx, httpCancel := context.WithTimeout(context.Background(), 5*time.Second)
	_ = server.Shutdown(httpCtx)
	httpCancel()
	previewService.Close()
	runCloseCtx, runCancel := context.WithTimeout(context.Background(), 5*time.Second)
	runService.Close(runCloseCtx)
	runCancel()
	coreCtx, coreCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer coreCancel()
	if closeErr := core.Close(coreCtx); closeErr != nil {
		logger.Error("core close failed", "error", closeErr.Error())
		return closeErr
	}
	clearStartupState(cfg.DataDir)
	return nil
}

func openCore(cfg config.Config, dataDir string, logger *slog.Logger) *maacore.Core {
	userDir := filepath.Join(dataDir, "maa")
	if err := os.MkdirAll(userDir, 0o755); err != nil {
		logger.Warn("prepare maa user dir failed", "error", err.Error())
	}
	libraryPath := resolveCoreLibrary(cfg.CoreDir)
	resourceRoot := resolveResourceRoot(cfg.ResourceDir, cfg.CoreDir)
	core := maacore.NewManager(maacore.Options{
		LibraryPath: libraryPath, UserDir: userDir, ResourceRoot: resourceRoot,
	})
	if loadErr := core.LoadError(); loadErr != nil {
		logger.Warn("open maa core failed; core unavailable", "error", loadErr.Error(),
			"hint", "verify or reinstall Core/resources with lpn-server core install and resource install")
		return core
	}
	logger.Info("maa core loaded", "version", core.Version())
	return core
}

func resolveCoreLibrary(coreDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(coreDir, "MaaCore.dll")
	}
	name := "libMaaCore.so"
	if runtime.GOOS == "darwin" {
		name = "libMaaCore.dylib"
	}
	if strings.TrimSpace(coreDir) == "" {
		return ""
	}
	if info, err := os.Stat(coreDir); err == nil && !info.IsDir() {
		return coreDir
	}
	for _, candidate := range []string{filepath.Join(coreDir, name), filepath.Join(coreDir, "lib", name)} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return filepath.Join(coreDir, "lib", name)
}

func resolveResourceRoot(resourceDir, coreDir string) string {
	if strings.TrimSpace(resourceDir) == "" {
		resourceDir = coreDir
	}
	if strings.TrimSpace(resourceDir) == "" {
		return ""
	}
	if info, err := os.Stat(filepath.Join(resourceDir, "resource")); err == nil && info.IsDir() {
		return resourceDir
	}
	cleaned := filepath.Clean(resourceDir)
	if filepath.Base(cleaned) == "resource" {
		return filepath.Dir(cleaned)
	}
	return resourceDir
}

func readRecoveryState(dataDir string) (recoveryState, bool) {
	data, err := os.ReadFile(filepath.Join(dataDir, "recovery-state.json"))
	if err != nil {
		return recoveryState{}, false
	}
	var state recoveryState
	if json.Unmarshal(data, &state) != nil {
		return recoveryState{}, false
	}
	return state, true
}

func runRecovery(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	info := recoveryInfo{
		ErrorCode: "manual_recovery", DataDir: cfg.DataDir,
		ReportPath: filepath.Join(cfg.DataDir, "migration-report.json"),
	}
	if state, ok := readRecoveryState(cfg.DataDir); ok {
		info.ErrorCode = state.ErrorCode
		info.FailedStep = state.FailedStep
		info.BackupPath = state.BackupPath
		info.ReportPath = state.ReportPath
		info.Detail = state.Detail
	}
	return runRecoveryInfo(ctx, cfg, logger, recoveryState{
		ErrorCode: info.ErrorCode, FailedStep: info.FailedStep, BackupPath: info.BackupPath,
		ReportPath: info.ReportPath, Detail: info.Detail,
	})
}

func runRecoveryInfo(ctx context.Context, cfg config.Config, logger *slog.Logger, state recoveryState) error {
	info := recoveryInfo{
		ErrorCode: state.ErrorCode, FailedStep: state.FailedStep, BackupPath: state.BackupPath,
		ReportPath: state.ReportPath, Detail: state.Detail, DataDir: cfg.DataDir,
	}
	if info.ReportPath == "" {
		info.ReportPath = filepath.Join(cfg.DataDir, "migration-report.json")
	}
	addr := net.JoinHostPort("127.0.0.1", fmt.Sprintf("%d", cfg.Port))
	return serveRecoveryPage(ctx, addr, info, logger)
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
	value := strings.TrimSpace(cfg.ADBPath)
	if value == "" {
		switch runtime.GOOS {
		case "darwin":
			value = "/opt/homebrew/bin/adb"
		case "windows":
			value = "adb.exe"
		default:
			value = "/usr/bin/adb"
		}
	}
	if resolved, err := adb.ResolveADBPath(value); err == nil {
		return resolved
	}
	return value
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
