package backend

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func checksums(dir, file string, names []string) error {
	slices.Sort(names)
	var sums strings.Builder
	for _, n := range names {
		if filepath.Base(n) != n || !filepath.IsLocal(n) {
			return fmt.Errorf("invalid artifact name")
		}
		f, e := os.Open(filepath.Join(dir, n))
		if e != nil {
			return e
		}
		h := sha256.New()
		size, e := io.Copy(h, f)
		_ = f.Close()
		if e != nil {
			return e
		}
		if size == 0 {
			return fmt.Errorf("empty artifact %s", n)
		}
		fmt.Fprintf(&sums, "%x  %s\n", h.Sum(nil), n)
	}
	if filepath.Base(file) != file {
		return fmt.Errorf("invalid checksum name")
	}
	return os.WriteFile(filepath.Join(dir, file), []byte(sums.String()), 0644)
}
func Swift(ctx context.Context, app, tag, dest string, run Run) error {
	if app == "" || filepath.Base(app) != app || !strings.HasPrefix(tag, "v") || filepath.Base(tag) != tag {
		return fmt.Errorf("expected application name and tag")
	}
	temp, e := os.MkdirTemp("", "conflux-dmg-")
	if e != nil {
		return e
	}
	defer func() { _ = os.RemoveAll(temp) }()
	bundle := filepath.Join(temp, app+".app")
	name := app + "-" + tag + "-aarch64.dmg"
	dmg := filepath.Join(dest, name)
	if e = os.Mkdir(dest, 0755); e != nil {
		return e
	}
	steps := [][]string{
		{"ditto", filepath.Join("build", app+".app"), bundle},
		{"lipo", "-verify_arch", "arm64", filepath.Join(bundle, "Contents/MacOS", app)},
		{"sh", "-ec", `test "$(plutil -extract CFBundleShortVersionString raw "$1")" = "$2"`, "metadata", filepath.Join(bundle, "Contents/Info.plist"), tag[1:]},
		{"codesign", "--force", "--sign", "-", bundle},
		{"codesign", "--verify", "--deep", "--strict", bundle},
		{"ln", "-s", "/Applications", filepath.Join(temp, "Applications")},
		{"hdiutil", "create", "-volname", app, "-srcfolder", temp, "-format", "UDZO", dmg},
		{"hdiutil", "verify", dmg},
	}
	for _, argv := range steps {
		if e = run(ctx, argv...); e != nil {
			return e
		}
	}
	return checksums(dest, "checksums.txt", []string{name})
}
