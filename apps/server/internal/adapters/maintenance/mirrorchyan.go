package maintenance

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/infra/config"
	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

func (p *Port) prepareMirrorChyan(ctx context.Context, sourceConfig map[string]any, stagingParent string, progress usecase.MaintenanceProgressFunc) (string, string, string, error) {
	if err := ctx.Err(); err != nil {
		return "", "", "", errors.New("资源同步已取消")
	}
	mirror, _ := sourceConfig["mirrorchyan"].(map[string]any)
	cdk, err := resolveMirrorChyanCDK(ctx, mirror["cdk"])
	if err != nil {
		return "", "", "", err
	}
	versionName, downloadURL, err := p.mirrorChyanLatest(ctx, cdk, "")
	if err != nil {
		return "", "", "", err
	}
	if err := os.MkdirAll(stagingParent, 0o755); err != nil {
		return "", "", "", errors.New("创建资源临时目录失败")
	}
	workDir, err := os.MkdirTemp(stagingParent, ".mirror-download-*")
	if err != nil {
		return "", "", "", errors.New("创建资源临时目录失败")
	}
	defer func() { _ = os.RemoveAll(workDir) }()
	archivePath := filepath.Join(workDir, "resource.zip")
	sha, err := p.downloadToFile(ctx, downloadURL, archivePath, progress)
	if err != nil {
		return "", "", "", errors.New("MirrorChyan 资源下载失败")
	}
	reportProgress(progress, 0)
	stagedDir, err := createResourceStaging(stagingParent)
	if err != nil {
		return "", "", "", err
	}
	if err := extractResourceZip(ctx, archivePath, stagedDir); err != nil {
		_ = os.RemoveAll(stagedDir)
		return "", "", "", err
	}
	if err := validateResourceRoot(ctx, stagedDir); err != nil {
		_ = os.RemoveAll(stagedDir)
		return "", "", "", err
	}
	actualVersion, err := readResourceVersion(stagedDir)
	if err != nil {
		_ = os.RemoveAll(stagedDir)
		return "", "", "", err
	}
	if strings.TrimSpace(versionName) != actualVersion {
		_ = os.RemoveAll(stagedDir)
		return "", "", "", errors.New("MirrorChyan 资源版本不一致")
	}
	return stagedDir, actualVersion, sha, nil
}

func resolveMirrorChyanCDK(ctx context.Context, value any) (string, error) {
	switch typed := value.(type) {
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return "", errors.New("MirrorChyan CDK 未配置")
		}
		return trimmed, nil
	case map[string]any:
		if envName, ok := typed["env"].(string); ok && strings.TrimSpace(envName) != "" {
			if resolved, found := config.LookupEnv(strings.TrimSpace(envName)); found && strings.TrimSpace(resolved) != "" {
				return strings.TrimSpace(resolved), nil
			}
			return "", errors.New("MirrorChyan CDK 环境变量未解析")
		}
		if rawCommand, exists := typed["cmd"]; exists {
			parts := []string{}
			switch list := rawCommand.(type) {
			case []any:
				for _, item := range list {
					text, ok := item.(string)
					if !ok {
						return "", errors.New("MirrorChyan CDK 命令格式无效")
					}
					parts = append(parts, text)
				}
			case []string:
				parts = append(parts, list...)
			}
			if len(parts) == 0 {
				return "", errors.New("MirrorChyan CDK 命令格式无效")
			}
			command := exec.CommandContext(ctx, parts[0], parts[1:]...)
			output, err := command.Output()
			if err != nil {
				return "", errors.New("MirrorChyan CDK 命令执行失败")
			}
			resolved := strings.TrimSpace(string(output))
			if resolved == "" {
				return "", errors.New("MirrorChyan CDK 命令无输出")
			}
			return resolved, nil
		}
	}
	return "", errors.New("MirrorChyan CDK 未配置")
}

func mirrorChyanSameVersion(left, right string) bool {
	normalize := func(value string) string {
		value = strings.TrimSpace(value)
		return strings.TrimPrefix(strings.TrimPrefix(value, "v"), "V")
	}
	return normalize(left) != "" && strings.EqualFold(normalize(left), normalize(right))
}

func (p *Port) mirrorChyanLatest(ctx context.Context, cdk, currentVersion string) (string, string, error) {
	current := strings.TrimSpace(currentVersion)
	versionName, downloadURL, code, err := p.mirrorChyanLatestOnce(ctx, cdk, current)
	if err != nil && current != "" && current != "0" && code != 0 {
		fallbackVersion, fallbackURL, _, fallbackErr := p.mirrorChyanLatestOnce(ctx, cdk, "")
		if fallbackErr == nil {
			return fallbackVersion, fallbackURL, nil
		}
	}
	if err != nil {
		return "", "", err
	}
	return versionName, downloadURL, nil
}

func (p *Port) mirrorChyanLatestOnce(ctx context.Context, cdk, currentVersion string) (string, string, int64, error) {
	endpoint, err := url.Parse(p.mirrorChyanAPIBase)
	if err != nil {
		return "", "", 0, errors.New("MirrorChyan 接口配置无效")
	}
	query := endpoint.Query()
	currentVersion = strings.TrimSpace(currentVersion)
	if currentVersion == "" {
		currentVersion = "0"
	}
	query.Set("current_version", currentVersion)
	query.Set("cdk", cdk)
	query.Set("user_agent", "lpn-server")
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return "", "", 0, errors.New("构造 MirrorChyan 请求失败")
	}
	request.Header.Set("User-Agent", "lpn-server")
	response, err := p.apiClient.do(request)
	if err != nil {
		return "", "", 0, errors.New("MirrorChyan 请求失败")
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return "", "", 0, errors.New("MirrorChyan 接口不允许重定向")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 64*1024))
	if err != nil {
		return "", "", 0, errors.New("读取 MirrorChyan 响应失败")
	}
	var reply struct {
		Code int64 `json:"code"`
		Data *struct {
			VersionName string `json:"version_name"`
			URL         string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &reply); err != nil {
		return "", "", 0, errors.New("MirrorChyan 响应格式无效")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", "", reply.Code, errors.New("MirrorChyan 接口返回失败")
	}
	if reply.Code != 0 {
		return "", "", reply.Code, errors.New("MirrorChyan 返回错误码")
	}
	if reply.Data == nil {
		return "", "", 0, errors.New("MirrorChyan 响应缺少数据")
	}
	versionName := strings.TrimSpace(reply.Data.VersionName)
	downloadURL := strings.TrimSpace(reply.Data.URL)
	if versionName == "" {
		return "", "", 0, errors.New("MirrorChyan 缺少资源版本")
	}
	if downloadURL == "" && !(currentVersion != "0" && mirrorChyanSameVersion(versionName, currentVersion)) {
		return "", "", 0, errors.New("MirrorChyan 未返回下载地址")
	}
	return versionName, downloadURL, 0, nil
}

func extractResourceZip(ctx context.Context, archivePath, stagedDir string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return errors.New("资源归档不是有效 zip")
	}
	defer reader.Close()
	var total int64
	extracted := 0
	for _, entry := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if strings.Contains(entry.Name, "\\") {
			return errors.New("资源归档包含不安全路径")
		}
		clean, ok := cleanArchiveName(entry.Name)
		if !ok {
			return errors.New("资源归档包含不安全路径")
		}
		if pathBase(clean) == "changes.json" {
			return errors.New("资源归档包含增量补丁，需要完整快照")
		}
		if entry.Mode()&os.ModeSymlink != 0 {
			return errors.New("资源归档包含符号链接")
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		if !strings.HasPrefix(clean, "resource/") {
			return errors.New("资源归档缺少 resource 目录结构")
		}
		total += int64(entry.UncompressedSize64)
		if total > maxArchiveTotalBytes || int64(entry.UncompressedSize64) > maxArchiveEntryBytes {
			return errors.New("资源归档过大")
		}
		file, err := entry.Open()
		if err != nil {
			return errors.New("读取资源归档失败")
		}
		writeErr := safeWriteFile(ctx, stagedDir, clean, contextReader{ctx: ctx, reader: file}, entry.Mode())
		_ = file.Close()
		if writeErr != nil {
			return errors.New("解压资源归档失败")
		}
		extracted++
	}
	if extracted == 0 {
		return errors.New("资源归档为空")
	}
	return nil
}

func pathBase(name string) string {
	index := strings.LastIndex(name, "/")
	if index < 0 {
		return name
	}
	return name[index+1:]
}

func sha256File(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}
