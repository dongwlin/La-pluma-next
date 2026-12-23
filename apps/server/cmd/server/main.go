package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/dongwlin/La-pluma-next/apps/server/internal/app"
)

var build = "dev"

func main() {
	if len(os.Args) > 2 && os.Args[1] == "core" && os.Args[2] == "verify" {
		runCoreVerify(os.Args[3:])
		return
	}
	recoverMode := flag.Bool("recover", false, "仅绑定回环地址并显示恢复页")
	allowLocalAdmin := flag.Bool("allow-local-admin", false, "允许同机反向代理在无 token 时获得本地管理员身份")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.Run(ctx, app.Options{Recover: *recoverMode, AllowLocalAdmin: *allowLocalAdmin, Build: build}); err != nil {
		if errors.Is(err, app.ErrRestartRequired) {
			os.Exit(75)
		}
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}

func runCoreVerify(args []string) {
	flags := flag.NewFlagSet("core verify", flag.ContinueOnError)
	directory := flags.String("dir", "", "Core 安装目录")
	resource := flags.String("resource", "", "资源根目录")
	if err := flags.Parse(args); err != nil {
		os.Exit(2)
	}
	version, err := app.VerifyCore(*directory, *resource)
	if err != nil {
		fmt.Fprintln(os.Stderr, "core verify:", err)
		os.Exit(1)
	}
	fmt.Println(version)
}
