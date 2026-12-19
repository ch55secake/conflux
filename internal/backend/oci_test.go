package backend

import (
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalRegistry(t *testing.T) {
	server := httptest.NewServer(registry.New())
	defer server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	tag, e := name.NewTag(host + "/source:fixture")
	if e != nil {
		t.Fatal(e)
	}
	if e = remote.Write(tag, empty.Image); e != nil {
		t.Fatal(e)
	}
	hash, e := empty.Image.Digest()
	if e != nil {
		t.Fatal(e)
	}
	src, dst := host+"/source@"+hash.String(), host+"/target@"+hash.String()
	if Copy(t.Context(), src, host+"/target@sha256:"+strings.Repeat("0", 64), true) == nil {
		t.Fatal("digest drift")
	}
	for range 2 {
		if e = Copy(t.Context(), src, dst, true); e != nil {
			t.Fatal(e)
		}
	}
}
