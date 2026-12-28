package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	maintenanceadapter "github.com/dongwlin/La-pluma-next/apps/server/internal/adapters/maintenance"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

func RunCoreCommand(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: lpn-server core <verify|install> [flags]")
	}
	switch args[0] {
	case "verify":
		return runCoreVerifyCommand(args[1:])
	case "install":
		return runCoreInstallCommand(ctx, args[1:])
	default:
		return fmt.Errorf("unknown core command %q", args[0])
	}
}

func RunResourceCommand(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: lpn-server resource install [flags]")
	}
	if args[0] != "install" {
		return fmt.Errorf("unknown resource command %q", args[0])
	}
	return runResourceInstallCommand(ctx, args[1:])
}

func runCoreVerifyCommand(args []string) error {
	flags := flag.NewFlagSet("core verify", flag.ContinueOnError)
	directory := flags.String("dir", "", "Core 安装目录")
	resource := flags.String("resource", "", "资源根目录")
	if err := flags.Parse(args); err != nil {
		return err
	}
	version, err := VerifyCore(*directory, *resource)
	if err != nil {
		return err
	}
	fmt.Println(version)
	return nil
}

func runCoreInstallCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("core install", flag.ContinueOnError)
	version := flags.String("version", "", "Core 版本（省略时按渠道解析）")
	channel := flags.String("channel", "stable", "Core 渠道：stable、beta 或 alpha")
	sha := flags.String("sha256", "", "Core 归档 SHA-256（可选）")
	dir := flags.String("dir", "", "Core 安装目录")
	if err := flags.Parse(args); err != nil {
		return err
	}
	target := strings.TrimSpace(*dir)
	if target == "" {
		return errors.New("core install: --dir is required")
	}
	target, err := filepath.Abs(target)
	if err != nil {
		return errors.New("core install: invalid dir")
	}
	if err := ensureInstallTarget(target); err != nil {
		return err
	}
	port := maintenanceadapter.New(maintenanceadapter.Options{})
	release, err := port.ResolveCoreRelease(ctx, strings.TrimSpace(*channel), strings.TrimSpace(*version))
	if err != nil {
		return fmt.Errorf("core install: resolve release: %w", err)
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return errors.New("core install: create parent directory failed")
	}
	archiveFile, err := os.CreateTemp(parent, ".lpn-core-*.archive")
	if err != nil {
		return errors.New("core install: create temporary archive failed")
	}
	archivePath := archiveFile.Name()
	_ = archiveFile.Close()
	defer func() { _ = os.Remove(archivePath) }()
	actualSHA, err := port.DownloadCoreArchive(ctx, release, archivePath, strings.TrimSpace(*sha), nil)
	if err != nil {
		return fmt.Errorf("core install: %w", err)
	}
	staging, err := os.MkdirTemp(parent, ".lpn-core-install-*")
	if err != nil {
		return errors.New("core install: create staging directory failed")
	}
	defer func() { _ = os.RemoveAll(staging) }()
	if err := port.ExtractCoreArchive(ctx, archivePath, staging); err != nil {
		return fmt.Errorf("core install: %w", err)
	}
	if err := installStagedDirectory(target, staging); err != nil {
		return err
	}
	runtimeVersion, verifyErr := port.VerifyCore(ctx, target, target)
	if verifyErr != nil {
		_ = os.RemoveAll(target)
		return fmt.Errorf("core install: installed core failed verification: %w", verifyErr)
	}
	fmt.Printf("core installed version=%s runtime=%s sha256=%s dir=%s\n", release.Version, runtimeVersion, actualSHA, target)
	return nil
}

func runResourceInstallCommand(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("resource install", flag.ContinueOnError)
	dir := flags.String("dir", "", "资源安装目录（安装为 <dir>/resource）")
	source := flags.String("source", "git", "资源源：git、local 或 mirrorchyan")
	url := flags.String("url", "", "Git 资源源地址")
	branch := flags.String("branch", "", "Git 分支")
	localPathFlag := flags.String("path", "", "本地资源源目录")
	cdk := flags.String("cdk", "", "MirrorChyan CDK")
	cdkEnv := flags.String("cdk-env", "", "从环境变量读取 MirrorChyan CDK 的变量名")
	sha := flags.String("sha256", "", "资源树 SHA-256（可选）")
	force := flags.Bool("force", false, "覆盖已有的 resource 目录")
	if err := flags.Parse(args); err != nil {
		return err
	}
	target := strings.TrimSpace(*dir)
	if target == "" {
		return errors.New("resource install: --dir is required")
	}
	target, err := filepath.Abs(target)
	if err != nil {
		return errors.New("resource install: invalid dir")
	}
	resourceTarget := filepath.Join(target, "resource")
	if err := ensureResourceInstallTarget(resourceTarget, *force); err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return errors.New("resource install: create directory failed")
	}
	localPath := strings.TrimSpace(*localPathFlag)
	if localPath != "" {
		if absolute, absErr := filepath.Abs(localPath); absErr == nil {
			localPath = absolute
		}
	}
	sourceConfig := resourceSourceConfig(strings.TrimSpace(*source), strings.TrimSpace(*url), strings.TrimSpace(*branch), localPath, strings.TrimSpace(*cdk), strings.TrimSpace(*cdkEnv))
	port := maintenanceadapter.New(maintenanceadapter.Options{})
	prepared, err := port.PrepareResource(ctx, sourceConfig, filepath.Dir(target), strings.TrimSpace(*sha), nil)
	if err != nil {
		return fmt.Errorf("resource install: %w", err)
	}
	defer func() { _ = os.RemoveAll(prepared.StagedDir) }()
	stagedResource := filepath.Join(prepared.StagedDir, "resource")
	if info, statErr := os.Stat(stagedResource); statErr != nil || !info.IsDir() {
		return errors.New("resource install: staged resource missing")
	}
	requireBase := false
	if info, statErr := os.Stat(resourceTarget); statErr == nil && info.IsDir() {
		requireBase = true
	}
	if mergeErr := usecase.MergeResourceBase(ctx, prepared.StagedDir, requireBase, false, target); mergeErr != nil {
		return fmt.Errorf("resource install: %w", mergeErr)
	}
	if _, verifyErr := VerifyCore(target, prepared.StagedDir); verifyErr != nil {
		return fmt.Errorf("resource install: %w", verifyErr)
	}
	backup := ""
	if info, statErr := os.Stat(resourceTarget); statErr == nil && info.IsDir() {
		backup = resourceTarget + ".previous"
		_ = os.RemoveAll(backup)
		if renameErr := os.Rename(resourceTarget, backup); renameErr != nil {
			return errors.New("resource install: move existing resource aside failed")
		}
	}
	if renameErr := os.Rename(stagedResource, resourceTarget); renameErr != nil {
		if backup != "" {
			_ = os.Rename(backup, resourceTarget)
		}
		return errors.New("resource install: move resource into place failed")
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	fmt.Printf("resource installed version=%s sha256=%s dir=%s\n", prepared.Version, prepared.SHA256, resourceTarget)
	return nil
}

func resourceSourceConfig(source, url, branch, localPath, cdk, cdkEnv string) map[string]any {
	defaults := usecase.DefaultMaintenanceDocument()
	resourceSource, _ := defaults["resourceSource"].(map[string]any)
	config := map[string]any{}
	for key, value := range resourceSource {
		config[key] = value
	}
	if source == "" {
		source = "git"
	}
	config["source"] = source
	switch source {
	case "local":
		config["local"] = map[string]any{"path": localPath}
	case "mirrorchyan":
		secret := any(false)
		if cdk != "" {
			secret = cdk
		} else if cdkEnv != "" {
			secret = map[string]any{"env": cdkEnv}
		}
		config["mirrorchyan"] = map[string]any{"cdk": secret, "checkInterval": 600}
	default:
		gitConfig := map[string]any{}
		if existing, ok := config["git"].(map[string]any); ok {
			for key, value := range existing {
				gitConfig[key] = value
			}
		}
		if url != "" {
			gitConfig["url"] = url
		}
		if branch != "" {
			gitConfig["branch"] = branch
		}
		config["git"] = gitConfig
	}
	return config
}

func ensureInstallTarget(target string) error {
	info, err := os.Stat(target)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return errors.New("core install: inspect target failed")
	}
	if !info.IsDir() {
		return errors.New("core install: --dir must be a directory")
	}
	entries, readErr := os.ReadDir(target)
	if readErr != nil {
		return errors.New("core install: inspect target failed")
	}
	if len(entries) > 0 {
		return errors.New("core install: --dir must be empty or nonexistent")
	}
	return nil
}

func ensureResourceInstallTarget(resourceTarget string, force bool) error {
	info, err := os.Stat(resourceTarget)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return errors.New("resource install: inspect target failed")
	}
	if !info.IsDir() {
		return errors.New("resource install: <dir>/resource must be a directory")
	}
	if force {
		return nil
	}
	entries, readErr := os.ReadDir(resourceTarget)
	if readErr != nil {
		return errors.New("resource install: inspect target failed")
	}
	if len(entries) > 0 {
		return errors.New("resource install: <dir>/resource already exists; pass --force to replace it")
	}
	return nil
}

func installStagedDirectory(target, staging string) error {
	if _, err := os.Stat(target); err == nil {
		if err := os.Remove(target); err != nil {
			return errors.New("core install: replace empty target failed")
		}
	}
	if err := os.Rename(staging, target); err != nil {
		return errors.New("core install: move installed files failed")
	}
	return nil
}
