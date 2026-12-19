package observe

import (
	"context"
	"fmt"
	"github.com/ch55secake/conflux/internal/brew"
	"strings"
)

// RecoverHomebrew has no build, tag or release writer. A nil store is a preview.
func (c Config) RecoverHomebrew(ctx context.Context, s Snapshot, get Download, store brew.Store, validate brew.Validate, verified func(string)) (Report, map[string]string) {
	r := c.Verify(s, get, verified)
	if r.Integrity != "verified" || r.Action != "open_pr" && r.Action != "update_pr" {
		return r, nil
	}
	block := func(e error) (Report, map[string]string) { r.Action = "blocked"; r.Reason = e.Error(); return r, nil }
	if s.Latest != s.Tag || s.Commit == "" || s.TapCommit == "" {
		return block(fmt.Errorf("missing pinned release or tap"))
	}
	h := c.Homebrew
	recipe := brew.Recipe{Source: s.FormulaSource, Path: h.Formula, Current: s.Tap.Tag[1:]}
	var recipes []brew.Recipe
	for n, role := range c.Names("v{version}") {
		name := strings.ReplaceAll(n, "{version}", s.Tag[1:])
		if h.Cask != "" && role != "cli" {
			if role == "desktop" {
				recipes = append(recipes, brew.Recipe{Path: h.Cask, Source: s.CaskSource, Current: s.Tap.Tag[1:], Pins: []brew.Pin{{URL: "https://github.com/" + c.Repository + "/releases/download/v{version}/" + n, Digest: s.Assets[name]}}})
			}
			continue
		}
		recipe.Pins = append(recipe.Pins, brew.Pin{URL: "https://github.com/" + c.Repository + "/releases/download/v{version}/" + n, Digest: s.Assets[name]})
	}
	for _, resource := range h.Resources {
		recipe.Pins = append(recipe.Pins, brew.Pin{URL: "https://raw.githubusercontent.com/" + c.Repository + "/v{version}/" + resource.Path, Digest: s.Resources[resource.Name]})
	}
	if h.Formula != "" {
		recipes = append(recipes, recipe)
	}
	files, e := brew.Render(s.Tag[1:], recipes...)
	if e != nil {
		return block(e)
	}
	if store == nil {
		return r, files
	}
	head, e := store.Inspect(ctx, h.Branch)
	if e != nil {
		return block(e)
	}
	if head.Base != s.TapCommit || head.Number != s.PR || head.Commit != s.ProposalCommit {
		return block(fmt.Errorf("tap changed since observation"))
	}
	p := brew.Proposal{Branch: h.Branch, Owner: c.Repository, Target: s.Tag[1:], Files: files, Expected: head}
	number, e := p.Apply(ctx, store, validate)
	if e != nil {
		return block(e)
	}
	r.Action = "wait"
	r.Reason = fmt.Sprintf("Homebrew PR #%d", number)
	return r, files
}
