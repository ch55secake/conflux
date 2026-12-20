package overview

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strings"
	"sync"
)

// Batch discovery, tag history and Actions metadata by owner rather than
// spawning a gh process for every workflow, repository and release.
const repositories = `{
  repositories(first: 100, after: $cursor, isArchived: false, ownerAffiliations: $affiliations) {
    pageInfo { hasNextPage endCursor }
    nodes {
      nameWithOwner
      config: object(expression: "HEAD:conflux.toml") { ... on Blob { text } }
      deployment: object(expression: "HEAD:conflux-deployment.toml") { ... on Blob { text } }
      head: object(expression: "HEAD:.github/workflows") { ...workflows }
      defaultBranchRef { name target { ...runs } }
      latestRelease {
        tagName publishedAt url
        tagCommit {
          oid messageBody
          file(path: ".github/workflows") { object { ...workflows } }
          ...runs
          parents(first: 1) { nodes { oid ...runs } }
        }
      }
    }
  }
} }
fragment workflows on Tree {
  entries { name object { ... on Blob { text } } }
}
fragment runs on Commit {
  checkSuites(last: 20) {
    nodes { status conclusion workflowRun { file { path } event url createdAt updatedAt } }
  }
}`

func gh(ctx context.Context, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "gh", append([]string{"api", "--hostname", "github.com"}, args...)...)
	b, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) != 0 {
		return b, errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	return b, err
}

type page struct {
	Data struct {
		Scope struct {
			Repositories struct {
				Nodes    []repository
				PageInfo struct {
					HasNextPage bool
					EndCursor   string
				}
			}
		}
	}
	Errors []struct {
		Type, Message string
		Path          []any
	}
}

func scan(ctx context.Context, owner string) ([]Project, error) {
	query := `query($cursor: String, $affiliations: [RepositoryAffiliation]) { scope: viewer ` + repositories
	args := []string{"graphql"}
	if owner != "" {
		query = `query($cursor: String, $owner: String!, $affiliations: [RepositoryAffiliation]) { scope: repositoryOwner(login: $owner) ` + repositories
		args = append(args, "-f", "owner="+owner, "-f", "affiliations[]=OWNER")
	}
	args = append(args, "-f", "query="+query)
	var projects []Project
	var deploymentErrors []error
	for cursor := ""; ; {
		request := args
		if cursor != "" {
			request = append(request, "-f", "cursor="+cursor)
		}
		b, err := gh(ctx, request...)
		var p page
		if parseErr := json.Unmarshal(b, &p); parseErr != nil || len(p.Errors) == 0 && err != nil {
			return projects, cmp.Or(err, parseErr)
		}
		// GitHub returns partial data and a nonzero gh exit code when a
		// historical tag predates the repository's workflows directory.
		for _, issue := range p.Errors {
			path := issue.Path
			if issue.Type != "NOT_FOUND" || len(path) < 2 || path[len(path)-2] != "tagCommit" || path[len(path)-1] != "file" {
				return projects, errors.New(issue.Message)
			}
		}
		repos := p.Data.Scope.Repositories
		for _, repo := range repos.Nodes {
			if repo.Deployment.Text != "" {
				d, err := repo.deployment(ctx)
				if err != nil {
					deploymentErrors = append(deploymentErrors, fmt.Errorf("%s deployment: %w", repo.NameWithOwner, err))
					continue
				}
				projects = append(projects, Project{Repository: repo.NameWithOwner, Deployment: d})
				continue
			}
			if project, ok := repo.project(); ok {
				projects = append(projects, project)
			}
		}
		if !repos.PageInfo.HasNextPage {
			return projects, errors.Join(deploymentErrors...)
		}
		if repos.PageInfo.EndCursor == "" || repos.PageInfo.EndCursor == cursor {
			return projects, errors.New("GitHub did not advance the repository cursor")
		}
		cursor = repos.PageInfo.EndCursor
	}
}

// Discover includes organization repositories not listed among the viewer's
// direct collaborations. Explicit owner selection skips account discovery.
func Discover(ctx context.Context, owner string) ([]Project, error) {
	owners := []string{owner}
	var problems []error
	if owner == "" {
		b, err := gh(ctx, "user/orgs?per_page=100", "--paginate", "--jq", ".[].login")
		if err != nil {
			problems = append(problems, fmt.Errorf("list organizations: %w", err))
		} else {
			owners = append(owners, strings.Fields(string(b))...)
		}
	}
	projects := map[string]Project{}
	var mu sync.Mutex
	var group sync.WaitGroup
	slots := make(chan struct{}, 4)
	for _, scope := range owners {
		slots <- struct{}{}
		group.Go(func() {
			defer func() { <-slots }()
			results, err := scan(ctx, scope)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				problems = append(problems, fmt.Errorf("%s: %w", cmp.Or(scope, "GitHub account"), err))
			}
			for _, project := range results {
				projects[project.Repository] = project
			}
		})
	}
	group.Wait()
	for _, p := range projects {
		if d := p.Deployment; d != nil {
			d.Published = projects[d.Application].Tag
		}
	}
	rows := slices.Collect(maps.Values(projects))
	slices.SortFunc(rows, func(a, b Project) int {
		return cmp.Or(b.PublishedAt.Compare(a.PublishedAt), strings.Compare(a.Repository, b.Repository))
	})
	return rows, errors.Join(problems...)
}
