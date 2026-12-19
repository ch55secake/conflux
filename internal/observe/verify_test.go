package observe

import (
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
	"testing"
)

func TestIntegrity(t *testing.T) {
	c, s := fixture(t)
	s.AssetIDs = map[string]int64{}
	for n := range s.Assets {
		id := int64(len(s.AssetIDs) + 1)
		s.AssetIDs[n] = id
		s.Assets[n] = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(id))))
		if n != "checksums.txt" {
			s.Checksums[n] = s.Assets[n]
		}
	}
	get := func(id int64, w io.Writer) error { _, e := fmt.Fprint(w, id); return e }
	var verified []string
	track := func(name string) { verified = append(verified, name) }
	if r := c.Verify(s, get, track); r.Integrity != "verified" || len(verified) != len(s.Assets) {
		t.Fatal(r)
	}
	s.AssetIDs["checksums.txt"] = 99
	verified = nil
	if r := c.Verify(s, get, track); r.Integrity != "failed" || slices.Contains(verified, "checksums.txt") {
		t.Fatal(r)
	}
	s.Assets["extra"] = "bad"
	if r := c.Verify(s, nil, nil); r.Action != "blocked" {
		t.Fatal(r)
	}
	delete(s.Assets, "extra")
	c.Artifacts.Archive = "renamed_{arch}_{os}"
	if r := c.Verify(s, nil, nil); r.Integrity != "failed" {
		t.Fatal(r)
	}
	line := s.Assets["checksums.txt"] + "  file\n"
	if ParseChecksums([]byte(line+line)) != nil {
		t.Fatal("duplicate")
	}
}

func TestGitHubDigestOnly(t *testing.T) {
	c, s := fixture(t)
	c.Artifacts.GitHubDigests = true
	c.Artifacts.Checksums = ""
	delete(s.Assets, "checksums.txt")
	s.Checksums = nil
	s.AssetIDs = map[string]int64{}
	for n := range s.Assets {
		id := int64(len(s.AssetIDs) + 1)
		s.AssetIDs[n] = id
		s.Assets[n] = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprint(id))))
	}
	get := func(id int64, w io.Writer) error { _, err := fmt.Fprint(w, id); return err }
	if r := c.Verify(s, get, nil); r.Integrity != "verified" {
		t.Fatal(r)
	}
	for n := range s.Assets {
		s.AssetIDs[n] = 99
		break
	}
	if r := c.Verify(s, get, nil); r.Integrity != "failed" {
		t.Fatal(r)
	}
}
