package maintenance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/usecase"
)

const maxMaintenanceDownloadBytes int64 = 1 << 30

type httpClient struct {
	inner *http.Client
}

func (c *httpClient) do(request *http.Request) (*http.Response, error) {
	return c.inner.Do(request)
}

func New(opts Options) *Port {
	timeout := opts.HTTPTimeout
	if timeout <= 0 {
		timeout = 20 * time.Minute
	}
	coreBase := strings.TrimRight(strings.TrimSpace(opts.CoreVersionAPIBase), "/")
	if coreBase == "" {
		coreBase = defaultCoreVersionAPIBase
	}
	mirrorBase := strings.TrimSpace(opts.MirrorChyanAPIBase)
	if mirrorBase == "" {
		mirrorBase = defaultMirrorChyanAPIBase
	}
	githubBase := strings.TrimRight(strings.TrimSpace(opts.GitHubReleaseBase), "/")
	if githubBase == "" {
		githubBase = defaultGitHubReleaseBase
	}
	return &Port{
		coreVersionAPIBase: coreBase, mirrorChyanAPIBase: mirrorBase, gitHubReleaseBase: githubBase,
		client:    &httpClient{inner: &http.Client{Timeout: timeout}},
		apiClient: &httpClient{inner: &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}},
	}
}

func reportProgress(progress usecase.MaintenanceProgressFunc, percent int) {
	if progress != nil {
		progress(percent)
	}
}

type downloadProgressWriter struct {
	writer   io.Writer
	total    int64
	written  int64
	last     int
	progress usecase.MaintenanceProgressFunc
}

func (w *downloadProgressWriter) Write(data []byte) (int, error) {
	n, err := w.writer.Write(data)
	w.written += int64(n)
	if w.progress != nil && w.total > 0 {
		percent := int(w.written * 100 / w.total)
		if percent > 100 {
			percent = 100
		}
		if percent != w.last {
			w.last = percent
			w.progress(percent)
		}
	}
	return n, err
}

func (p *Port) DownloadCoreArchive(ctx context.Context, release usecase.CoreRelease, destFile, expectedSHA256 string, progress usecase.MaintenanceProgressFunc) (string, error) {
	urls := make([]string, 0, len(release.Mirrors)+1)
	if release.URL != "" {
		urls = append(urls, release.URL)
	}
	for _, mirror := range release.Mirrors {
		mirror = strings.TrimSpace(mirror)
		if mirror != "" {
			urls = append(urls, mirror)
		}
	}
	if len(urls) == 0 {
		return "", errors.New("core release has no download URL")
	}
	var lastErr error
	for _, candidate := range urls {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		sha, err := p.downloadToFile(ctx, candidate, destFile, progress)
		if err != nil {
			lastErr = err
			if ctx.Err() != nil {
				return "", err
			}
			continue
		}
		if expectedSHA256 != "" && !strings.EqualFold(expectedSHA256, sha) {
			_ = os.Remove(destFile)
			return "", errors.New("core archive sha256 mismatch")
		}
		return sha, nil
	}
	if lastErr == nil {
		lastErr = errors.New("core download failed")
	}
	return "", errors.New("Core 安装包下载失败")
}

func (p *Port) downloadToFile(ctx context.Context, url, destFile string, progress usecase.MaintenanceProgressFunc) (string, error) {
	reportProgress(progress, 0)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", errors.New("构造下载请求失败")
	}
	request.Header.Set("User-Agent", "lpn-server")
	response, err := p.client.do(request)
	if err != nil {
		return "", errors.New("下载请求失败")
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", errors.New("下载返回非成功状态")
	}
	if response.ContentLength > maxMaintenanceDownloadBytes {
		return "", errors.New("下载文件过大")
	}
	tempFile, err := os.CreateTemp(strings.TrimSpace(destDirOf(destFile)), ".download-*")
	if err != nil {
		return "", errors.New("创建下载文件失败")
	}
	tempPath := tempFile.Name()
	defer func() { _ = os.Remove(tempPath) }()
	hasher := sha256.New()
	limited := io.LimitReader(contextReader{ctx: ctx, reader: response.Body}, maxMaintenanceDownloadBytes+1)
	writer := &downloadProgressWriter{
		writer: io.MultiWriter(tempFile, hasher), total: response.ContentLength, progress: progress,
	}
	written, err := io.Copy(writer, limited)
	if err != nil {
		_ = tempFile.Close()
		return "", errors.New("下载文件写入失败")
	}
	if written > maxMaintenanceDownloadBytes {
		_ = tempFile.Close()
		return "", errors.New("下载文件过大")
	}
	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return "", errors.New("下载文件写入失败")
	}
	if err := tempFile.Close(); err != nil {
		return "", errors.New("下载文件关闭失败")
	}
	if err := os.Rename(tempPath, destFile); err != nil {
		return "", errors.New("下载文件保存失败")
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func destDirOf(path string) string {
	index := strings.LastIndexAny(path, "/\\")
	if index < 0 {
		return "."
	}
	if index == 0 {
		return path[:1]
	}
	return path[:index]
}
