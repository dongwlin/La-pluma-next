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
	if len(os.Args) > 1 && (os.Args[1] == "core" || os.Args[1] == "resource") {
		runCLICommand(os.Args[1:])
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

func runCLICommand(args []string) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	if args[0] == "core" {
		err = app.RunCoreCommand(ctx, args[1:])
	} else {
		err = app.RunResourceCommand(ctx, args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
