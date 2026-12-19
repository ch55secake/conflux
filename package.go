package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/backend"
	"github.com/ch55secake/conflux/internal/observe"
	"io"
	"os"
	"os/exec"
	"time"
)

func packageCommand(ctx context.Context, args []string, stderr io.Writer) error {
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
	log := output(stderr)
	start := time.Now()
	if args[0] == "oci" {
		log.row("•", "OCI", "Checking image digests")
		if err := backend.Copy(ctx, *source, *dest, *apply); err != nil {
			return err
		}
		message := "Image checked · preview only"
		if *apply {
			message = "Destination image verified"
		}
		log.result("✓", good, message, start)
		return nil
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
			cmd.Stdout = stderr
			cmd.Stderr = stderr
		}
		return cmd.Run()
	}
	tag := os.Getenv("RELEASE_TAG")
	log.item("backend", args[0]+" · "+c.Repository+" "+tag)
	switch args[0] {
	case "rust":
		e = backend.Rust(ctx, c, tag, *dest, g.Binary, *target, run)
	case "aggregate":
		e = backend.Aggregate(c, tag, *dest)
	case "swift":
		e = (backend.Signing{Identity: os.Getenv("CONFLUX_SIGN_IDENTITY"), Profile: os.Getenv("CONFLUX_NOTARY_PROFILE")}).Swift(ctx, g.Binary, tag, *dest, run)
	case "go":
		e = g.Package(ctx, c, tag, *dest, run)
	default:
		return fmt.Errorf("unsupported packaging backend")
	}
	if e == nil {
		log.item("output", *dest+" · "+elapsed(time.Since(start)))
	}
	return e
}
