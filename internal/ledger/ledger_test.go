package ledger

import (
	"crypto/sha256"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPortable(t *testing.T) {
	path := t.TempDir() + "/release.json"
	m := Manifest{nil, Schema, "a/b", "v1.0.0", strings.Repeat("a", 40), "stable", "local", map[string]string{"app": fmt.Sprintf("%x", sha256.Sum256([]byte("app")))}, []Event{{"package", "ok", "", time.Now().UTC()}}}
	if e := m.Save(path); e != nil {
		t.Fatal(e)
	}
	bad := m
	bad.Schema++
	if bad.Save(path) == nil {
		t.Fatal("unknown schema accepted")
	}
	got, e := Read(path)
	if e != nil || !reflect.DeepEqual(m, got) {
		t.Fatal(got, e)
	}
	dir := t.TempDir()
	for _, value := range []string{"app", "modified"} {
		if e = os.WriteFile(dir+"/app", []byte(value), 0600); e != nil {
			t.Fatal(e)
		}
		if (got.Check(dir) == nil) != (value == "app") {
			t.Fatal(value)
		}
	}
}
