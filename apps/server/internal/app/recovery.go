package app

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"time"
)

type recoveryInfo struct {
	ErrorCode  string
	FailedStep string
	BackupPath string
	ReportPath string
	DataDir    string
	Detail     string
}

const recoveryTemplate = `<!doctype html>
<html lang="zh-CN">
<head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>La Pluma Next 恢复模式</title>
<style>
body{font-family:system-ui,sans-serif;margin:2rem auto;max-width:52rem;padding:0 1rem;line-height:1.5;color:#1f2933;background:#f7f8fa}
code{background:#e9edf2;padding:.15rem .4rem;border-radius:4px;word-break:break-all}
section{border:1px solid #d6dde5;border-radius:8px;padding:1rem 1.25rem;background:#fff;margin:1rem 0}
h1{font-size:1.4rem}
</style></head>
<body>
<h1>恢复模式</h1>
<p>服务启动或迁移未完成，业务 API 与设备操作均已停用。以下信息用于定位与手工恢复。</p>
<section><h2>错误</h2><p>错误码：<code>{{.ErrorCode}}</code></p>{{if .FailedStep}}<p>失败步骤：<code>{{.FailedStep}}</code></p>{{end}}{{if .Detail}}<p>{{.Detail}}</p>{{end}}</section>
<section><h2>备份与报告</h2>{{if .BackupPath}}<p>备份目录：<code>{{.BackupPath}}</code></p>{{else}}<p>未生成本次备份目录。</p>{{end}}{{if .ReportPath}}<p>迁移报告：<code>{{.ReportPath}}</code></p>{{else}}<p>未生成迁移报告。</p>{{end}}<p>数据目录：<code>{{.DataDir}}</code></p></section>
<section><h2>恢复步骤</h2><ol><li>停止新服务，确认没有活动 Run 或设备占用。</li><li>按备份目录恢复 <code>state.db</code> 与旧 JSON 数据，或修复失败的输入文件。</li><li>若因连续启动失败进入本模式，先修复错误，再删除数据目录下的 <code>startup-state.json</code>。</li><li>启动旧镜像或修复后重新启动新服务。</li><li>若需要再次查看诊断，使用 <code>--recover</code> 仅绑定回环地址启动。</li></ol></section>
</body></html>`

func serveRecoveryPage(ctx context.Context, addr string, info recoveryInfo, logger *slog.Logger) error {
	tmpl, err := template.New("recovery").Parse(recoveryTemplate)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_ = tmpl.Execute(w, info)
	})
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen recovery %s: %w", addr, err)
	}
	if logger != nil {
		logger.Warn("recovery mode listening on loopback", "address", listener.Addr().String())
	}
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) && logger != nil {
			logger.Error("recovery server stopped with error", "error", err.Error())
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}
