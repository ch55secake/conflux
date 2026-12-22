package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/ch55secake/conflux/internal/backend"
	"io"
	"os"
	"os/exec"
	"slices"
	"time"
)

func packageCommand(ctx context.Context, args []string, out, stderr io.Writer) error {
	fs := flag.NewFlagSet("package", flag.ContinueOnError)
	path := fs.String("config", "conflux.toml", "configuration")
	dest := fs.String("dest", "dist", "empty output path")
	var g backend.Go
	target := fs.String("target", "", "native OS/architecture")
	source := fs.String("source", "", "OCI source digest reference")
	version := fs.String("tag", "", "OCI: promote a digest to vX.Y.Z in the same repository instead of copying")
	apply := fs.Bool("apply", false, "copy the image")
	fs.StringVar(&g.Binary, "binary", "", "binary name")
	fs.StringVar(&g.Main, "main", ".", "main package")
	fs.StringVar(&g.Prepare, "prepare", "", "make target")
	name, flags := commandTarget(args)
	if e := parseFlags(fs, flags, out); e != nil {
		return e
	}
	if !slices.Contains([]string{"go", "rust", "swift", "aggregate", "oci"}, name) || fs.NArg() != 0 {
		return fmt.Errorf("%w: select a packaging backend; run conflux package --help", errUsage)
	}
	log := output(out)
	start := time.Now()
	if name == "oci" {
		log.row("•", "OCI", "Checking image digests")
		var err error
		if *version != "" {
			if *dest != "dist" {
				return fmt.Errorf("choose either --tag or --dest")
			}
			start := time.Now()
			var finish func(string, time.Time, error)
			if *apply {
				finish = beginStageTelemetry("promote", start)
			}
			err = backend.Tag(ctx, *source, *version, *apply)
			if finish != nil {
				finish("", time.Now(), err)
			}
		} else {
			err = backend.Copy(ctx, *source, *dest, *apply)
		}
		if err != nil {
			return err
		}
		message := "Image checked · preview only"
		if *apply {
			message = "Destination image verified"
		}
		log.result("✓", good, message, start)
		return log.err
	}
	c, e := loadConfig(*path)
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
	log.item("backend", name+" · "+c.Repository+" "+tag)
	switch name {
	case "rust":
		e = backend.Rust(ctx, c, tag, *dest, g.Binary, *target, run)
	case "aggregate":
		e = backend.Aggregate(c, tag, *dest)
	case "swift":
		e = (backend.Signing{Identity: os.Getenv("CONFLUX_SIGN_IDENTITY"), Profile: os.Getenv("CONFLUX_NOTARY_PROFILE")}).Swift(ctx, g.Binary, tag, *dest, run)
	case "go":
		e = g.Package(ctx, c, tag, *dest, run)
	}
	if e == nil {
		log.item("output", *dest+" · "+elapsed(time.Since(start)))
		return log.err
	}
	return e
}
