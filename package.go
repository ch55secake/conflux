package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/backend"
	"github.com/ch55secake/conflux/internal/observe"
	"os"
	"os/exec"
)

func packageCommand(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("select a packaging backend")
	}
	fs := flag.NewFlagSet("package", flag.ContinueOnError)
	path := fs.String("config", "conflux.toml", "configuration")
	dest := fs.String("dest", "dist", "empty output path")
	var g backend.Go
	target := fs.String("target", "", "native OS/architecture")
	source := fs.String("source", "", "OCI source digest reference")
	apply := fs.Bool("apply", false, "copy the image")
	fs.StringVar(&g.Binary, "binary", "", "binary name")
	fs.StringVar(&g.Main, "main", ".", "main package")
	fs.StringVar(&g.Prepare, "prepare", "", "make target")
	if e := fs.Parse(args[1:]); e != nil {
		return e
	}
	if args[0] == "oci" {
		return backend.Copy(ctx, *source, *dest, *apply)
	}
	f, e := os.Open(*path)
	if e != nil {
		return e
	}
	c, e := observe.Load(f)
	_ = f.Close()
	if e != nil {
		return e
	}
	run := func(ctx context.Context, args ...string) error {
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		if args[0] != "codesign" && args[0] != "xcrun" {
			cmd.Stdout = os.Stderr
			cmd.Stderr = os.Stderr
		}
		return cmd.Run()
	}
	tag := os.Getenv("RELEASE_TAG")
	switch args[0] {
	case "rust":
		return backend.Rust(ctx, c, tag, *dest, g.Binary, *target, run)
	case "aggregate":
		return backend.Aggregate(c, tag, *dest)
	case "swift":
		return (backend.Signing{Identity: os.Getenv("CONFLUX_SIGN_IDENTITY"), Profile: os.Getenv("CONFLUX_NOTARY_PROFILE")}).Swift(ctx, g.Binary, tag, *dest, run)
	case "go":
		return g.Package(ctx, c, tag, *dest, run)
	default:
		return fmt.Errorf("unsupported packaging backend")
	}
}
