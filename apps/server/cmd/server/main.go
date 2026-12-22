package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/app"
)

var build = "dev"

func main() {
	recoverMode := flag.Bool("recover", false, "仅绑定回环地址并显示恢复页")
	allowLocalAdmin := flag.Bool("allow-local-admin", false, "允许同机反向代理在无 token 时获得本地管理员身份")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, app.Options{Recover: *recoverMode, AllowLocalAdmin: *allowLocalAdmin, Build: build}); err != nil {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}
