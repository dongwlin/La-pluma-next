package maintenance

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

func (p *Port) PrepareResource(ctx context.Context, sourceConfig map[string]any, stagingParent, expectedSHA256 string) (usecase.ResourcePrepared, error) {
	source, _ := sourceConfig["source"].(string)
	source = strings.TrimSpace(source)
	if source == "" {
		source = "git"
	}
	var stagedDir, version, sha string
	var err error
	switch source {
	case "mirrorchyan":
		stagedDir, version, sha, err = p.prepareMirrorChyan(ctx, sourceConfig, stagingParent)
	case "local":
		local, _ := sourceConfig["local"].(map[string]any)
		path, _ := local["path"].(string)
		stagedDir, version, sha, err = p.prepareLocalResource(ctx, strings.TrimSpace(path), stagingParent)
	case "git":
		gitConfig, _ := sourceConfig["git"].(map[string]any)
		url, _ := gitConfig["url"].(string)
		branch, _ := gitConfig["branch"].(string)
		stagedDir, version, sha, err = p.prepareGitResource(ctx, strings.TrimSpace(url), strings.TrimSpace(branch), stagingParent)
	default:
		err = errors.New("不支持的资源源类型")
	}
	if err != nil {
		return usecase.ResourcePrepared{}, err
	}
	if expectedSHA256 != "" && !strings.EqualFold(expectedSHA256, sha) {
		_ = os.RemoveAll(stagedDir)
		return usecase.ResourcePrepared{}, errors.New("资源 sha256 不匹配")
	}
	return usecase.ResourcePrepared{Version: version, SHA256: sha, StagedDir: stagedDir}, nil
}

func (p *Port) prepareLocalResource(ctx context.Context, sourcePath, stagingParent string) (string, string, string, error) {
	if sourcePath == "" {
		return "", "", "", errors.New("缺少本地资源目录")
	}
	info, err := os.Stat(sourcePath)
	if err != nil || !info.IsDir() {
		return "", "", "", errors.New("本地资源目录不存在")
	}
	stagedDir, sha, err := prepareFromDirectory(ctx, sourcePath, stagingParent)
	if err != nil {
		return "", "", "", err
	}
	version, versionErr := readResourceVersion(stagedDir)
	if versionErr != nil {
		_ = os.RemoveAll(stagedDir)
		return "", "", "", versionErr
	}
	return stagedDir, version, sha, nil
}

func (p *Port) prepareGitResource(ctx context.Context, url, branch, stagingParent string) (string, string, string, error) {
	if url == "" {
		return "", "", "", errors.New("缺少资源 Git 地址")
	}
	if strings.HasPrefix(url, "file://") {
		path := strings.TrimPrefix(url, "file://")
		return p.prepareLocalResource(ctx, path, stagingParent)
	}
	if info, err := os.Stat(url); err == nil && info.IsDir() {
		return p.prepareLocalResource(ctx, url, stagingParent)
	}
	if err := os.MkdirAll(stagingParent, 0o755); err != nil {
		return "", "", "", errors.New("创建资源临时目录失败")
	}
	workDir, err := os.MkdirTemp(stagingParent, ".resource-git-*")
	if err != nil {
		return "", "", "", errors.New("创建资源临时目录失败")
	}
	defer func() { _ = os.RemoveAll(workDir) }()
	args := []string{"clone", "--depth=1"}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, "--", url, workDir)
	command := exec.CommandContext(ctx, "git", args...)
	if output, cloneErr := command.CombinedOutput(); cloneErr != nil {
		_ = output
		return "", "", "", errors.New("资源 Git 同步失败")
	}
	stagedDir, sha, err := prepareFromDirectory(ctx, workDir, stagingParent)
	if err != nil {
		return "", "", "", err
	}
	version, versionErr := readResourceVersion(stagedDir)
	if versionErr != nil {
		_ = os.RemoveAll(stagedDir)
		return "", "", "", versionErr
	}
	return stagedDir, version, sha, nil
}
