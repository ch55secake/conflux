package backend

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
)

func TestHelios(t *testing.T) {
	for _, fail := range []string{"lipo", "sh", ""} {
		dest := t.TempDir() + "/out"
		run := func(_ context.Context, args ...string) error {
			if args[0] == fail {
				return fmt.Errorf("invalid metadata")
			}
			if args[0] == "hdiutil" && args[1] == "create" {
				return os.WriteFile(args[len(args)-1], []byte("dmg"), 0600)
			}
			return nil
		}
		e := Swift(t.Context(), "Helios", "v0.1.8", dest, run)
		if (e == nil) != (fail == "") {
			t.Fatal(e)
		}
		if e == nil {
			b, e := os.ReadFile(dest + "/checksums.txt")
			if e != nil || string(b) != fmt.Sprintf("%x  Helios-v0.1.8-aarch64.dmg\n", sha256.Sum256([]byte("dmg"))) {
				t.Fatal(string(b), e)
			}
		}
	}
}
func TestNotarisation(t *testing.T) {
	s := Signing{"developer", "sensitive"}
	d := t.TempDir() + "/dist"
	e := s.Swift(t.Context(), "App", "v1.0.0", d, func(_ context.Context, args ...string) error {
		if args[0] == "xcrun" {
			return fmt.Errorf("sensitive")
		}
		return nil
	})
	if e == nil || e.Error() != "signing or notarisation failed: xcrun" {
		t.Fatal(e)
	}
	if _, e = os.Stat(d + "/checksums.txt"); !os.IsNotExist(e) {
		t.Fatal("premature digest")
	}
}
