//go:build devtools

package main

import (
	"context"
	"flag"

	"regia/internal/devtools/demo"
	"regia/internal/platform/config"
)

func cmdDevDemo(ctx context.Context, args []string) error {
	args = append(args, "--dev")
	cfg, err := config.Load(flag.NewFlagSet("dev demo", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if err := demo.Install(ctx, cfg, "/opt/demo.tar", newLogger(cfg)); err != nil {
		return err
	}
	return cmdServe(ctx, args)
}
