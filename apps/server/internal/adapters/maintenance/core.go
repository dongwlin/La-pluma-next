package maintenance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

func normalizeReleaseVersion(value string) string {
	trimmed := strings.TrimSpace(value)
	trimmed = strings.TrimPrefix(strings.TrimPrefix(trimmed, "v"), "V")
	return trimmed
}

func coreAssetName(version, goos, goarch string) (string, error) {
	switch goos {
	case "linux":
		switch goarch {
		case "amd64":
			return fmt.Sprintf("MAA-v%s-linux-x86_64.tar.gz", version), nil
		case "arm64":
			return fmt.Sprintf("MAA-v%s-linux-aarch64.tar.gz", version), nil
		}
	case "darwin":
		return fmt.Sprintf("MAA-v%s-macos-runtime-universal.zip", version), nil
	case "windows":
		switch goarch {
		case "amd64":
			return fmt.Sprintf("MAA-v%s-win-x64.zip", version), nil
		case "arm64":
			return fmt.Sprintf("MAA-v%s-win-arm64.zip", version), nil
		}
	}
	return "", errors.New("unsupported platform for core update")
}

func (p *Port) ResolveCoreRelease(ctx context.Context, channel, version string) (usecase.CoreRelease, error) {
	targetVersion := normalizeReleaseVersion(version)
	if targetVersion != "" {
		asset, err := coreAssetName(targetVersion, runtime.GOOS, runtime.GOARCH)
		if err != nil {
			return usecase.CoreRelease{}, err
		}
		return usecase.CoreRelease{
			Version: targetVersion, AssetName: asset,
			URL: fmt.Sprintf("%s/v%s/%s", p.gitHubReleaseBase, targetVersion, asset),
		}, nil
	}
	if channel == "" {
		channel = "stable"
	}
	if channel != "stable" && channel != "beta" && channel != "alpha" {
		return usecase.CoreRelease{}, errors.New("invalid core channel")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, p.coreVersionAPIBase+"/"+channel+".json", nil)
	if err != nil {
		return usecase.CoreRelease{}, errors.New("构造版本清单请求失败")
	}
	request.Header.Set("User-Agent", "lpn-server")
	response, err := p.client.do(request)
	if err != nil {
		return usecase.CoreRelease{}, errors.New("获取版本清单失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return usecase.CoreRelease{}, errors.New("版本清单返回非成功状态")
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 512*1024))
	if err != nil {
		return usecase.CoreRelease{}, errors.New("读取版本清单失败")
	}
	var manifest struct {
		Version string `json:"version"`
		Details struct {
			Assets []struct {
				Name               string   `json:"name"`
				Size               int64    `json:"size"`
				BrowserDownloadURL string   `json:"browser_download_url"`
				Mirrors            []string `json:"mirrors"`
			} `json:"assets"`
		} `json:"details"`
	}
	if err := json.Unmarshal(body, &manifest); err != nil {
		return usecase.CoreRelease{}, errors.New("版本清单格式无效")
	}
	versionText := normalizeReleaseVersion(manifest.Version)
	if versionText == "" {
		return usecase.CoreRelease{}, errors.New("版本清单缺少版本号")
	}
	assetName, err := coreAssetName(versionText, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		return usecase.CoreRelease{}, err
	}
	for _, asset := range manifest.Details.Assets {
		if asset.Name != assetName {
			continue
		}
		if strings.TrimSpace(asset.BrowserDownloadURL) == "" {
			return usecase.CoreRelease{}, errors.New("版本清单资产缺少下载地址")
		}
		return usecase.CoreRelease{
			Version: versionText, AssetName: asset.Name, URL: asset.BrowserDownloadURL,
			Mirrors: append([]string{}, asset.Mirrors...), Size: asset.Size,
		}, nil
	}
	return usecase.CoreRelease{}, errors.New("版本清单缺少当前平台资产")
}

func (p *Port) ExtractCoreArchive(ctx context.Context, archivePath, destDir string) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return errors.New("创建解压目录失败")
	}
	switch archiveKind(archivePath) {
	case "tar.gz":
		if err := extractCoreTarGz(ctx, archivePath, destDir); err != nil {
			return errors.New("Core 归档解压失败")
		}
	case "zip":
		if err := extractCoreZip(ctx, archivePath, destDir); err != nil {
			return errors.New("Core 归档解压失败")
		}
	default:
		return errors.New("不支持的 Core 归档格式")
	}
	library := "libMaaCore.so"
	if runtime.GOOS == "windows" {
		library = "MaaCore.dll"
	} else if runtime.GOOS == "darwin" {
		library = "libMaaCore.dylib"
	}
	info, err := os.Stat(destDir + string(os.PathSeparator) + library)
	if err != nil || info.IsDir() || info.Size() == 0 {
		return errors.New("Core 归档缺少核心动态库")
	}
	return nil
}

func (p *Port) VerifyCore(ctx context.Context, coreDir, resourceDir string) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", errors.New("无法定位服务进程")
	}
	args := []string{"core", "verify", "--dir", coreDir}
	if strings.TrimSpace(resourceDir) != "" {
		args = append(args, "--resource", resourceDir)
	}
	command := exec.CommandContext(ctx, executable, args...)
	output, err := command.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok && len(exitErr.Stderr) > 0 {
			return "", fmt.Errorf("core verify 子进程失败: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", errors.New("core verify 子进程失败")
	}
	return strings.TrimSpace(string(output)), nil
}
