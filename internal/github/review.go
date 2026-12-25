// Package github manages same-repository pull requests for reviewed Cairn backups.
package github

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/craigh33/cairn/pkg/models"
)

const openState = "OPEN"

const inspectQuery = `query Inspect($owner:String!,$name:String!,$base:String!,$branch:String!,$baseRef:String!,$headRef:String!) {
  repository(owner:$owner,name:$name) {
    id nameWithOwner defaultBranchRef { name }
    base:ref(qualifiedName:$baseRef) { target { oid } }
    head:ref(qualifiedName:$headRef) {
      target { oid }
      branchProtectionRule { id }
      rules(first:1) { totalCount }
    }
    open:pullRequests(first:100,headRefName:$branch,states:[OPEN]) {
      totalCount nodes { ...Review }
    }
    history:pullRequests(first:100,headRefName:$branch,baseRefName:$base,states:[CLOSED,MERGED],
                         orderBy:{field:CREATED_AT,direction:DESC}) {
      totalCount nodes { ...Review }
    }
  }
}
fragment Review on PullRequest {
  number headRepository { id } baseRefName headRefName headRefOid state reviewDecision
}`

const openMutation = `mutation Open($repo:ID!,$base:String!,$branch:String!) {
  createPullRequest(input:{
    repositoryId:$repo,baseRefName:$base,headRefName:$branch,
    title:"Update Cairn backup",body:"Review the portable Cairn changes before merging."
  }) { pullRequest { number } }
}`

// Review describes the current tips and the matching open or most recent finished pull request.
type Review struct {
	BaseSHA      string `json:"base_sha"`
	HeadSHA      string `json:"head_sha,omitempty"`
	PRHead       string `json:"pr_head,omitempty"`
	URL          string `json:"url,omitempty"`
	State        string `json:"state,omitempty"`
	Decision     string `json:"decision,omitempty"`
	RepositoryID string `json:"repository_id"`
}

type ref struct {
	Target struct {
		OID string `json:"oid"`
	} `json:"target"`
	BranchProtectionRule *struct{} `json:"branchProtectionRule"`
	Rules                *struct {
		TotalCount *int `json:"totalCount"`
	} `json:"rules"`
}

type pulls struct {
	TotalCount int `json:"totalCount"`
	Nodes      []struct {
		Number         int `json:"number"`
		HeadRepository struct {
			ID string `json:"id"`
		} `json:"headRepository"`
		BaseRefName    string `json:"baseRefName"`
		HeadRefName    string `json:"headRefName"`
		HeadRefOID     string `json:"headRefOid"`
		State          string `json:"state"`
		ReviewDecision string `json:"reviewDecision"`
	} `json:"nodes"`
}

type repository struct {
	ID               string `json:"id"`
	NameWithOwner    string `json:"nameWithOwner"`
	DefaultBranchRef struct {
		Name string `json:"name"`
	} `json:"defaultBranchRef"`
	Base    ref   `json:"base"`
	Head    *ref  `json:"head"`
	Open    pulls `json:"open"`
	History pulls `json:"history"`
}

type response struct {
	Errors []json.RawMessage `json:"errors"`
	Data   struct {
		Repository        repository `json:"repository"`
		CreatePullRequest struct {
			PullRequest struct {
				Number int `json:"number"`
			} `json:"pullRequest"`
		} `json:"createPullRequest"`
	} `json:"data"`
}

// Repository returns the owner/name of an unambiguous github.com remote.
func Repository(remote string) (string, error) {
	const address = `^(?:https://(?i:github\.com)/|git@(?i:github\.com):)?([a-zA-Z0-9][a-zA-Z0-9-]{0,38})/([a-zA-Z0-9_.-]+)$`
	match := regexp.MustCompile(address).FindStringSubmatch(remote)
	if match != nil {
		owner, name := match[1], strings.TrimSuffix(match[2], ".git")
		const maxName = 100
		if !strings.HasSuffix(owner, "-") && !strings.Contains(owner, "--") && len(name) <= maxName &&
			name != "" && name != "." && name != ".." && !strings.HasSuffix(name, ".git") {
			return owner + "/" + name, nil
		}
	}
	return "", errors.New("use owner/repo or a github.com HTTPS or git@github.com SSH remote without credentials")
}

func validBranch(name string) bool {
	return name != "" && utf8.ValidString(name) && models.ValidRef(name) &&
		!strings.EqualFold(name, "HEAD") && !strings.HasPrefix(name, "refs/")
}

func validSHA(oid string) bool {
	return regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(oid) && strings.Trim(oid, "0") != ""
}

// Inspect reads both branches and their pull requests without changing the repository.
func Inspect(ctx context.Context, repo, base, branch string) (Review, error) {
	if name, err := Repository(repo); err != nil || name != repo {
		return Review{}, errors.New("choose a GitHub repository by owner/name")
	}
	if !validBranch(base) || !validBranch(branch) || strings.EqualFold(base, branch) {
		return Review{}, errors.New("choose distinct base and working branch names")
	}
	owner, name, _ := strings.Cut(repo, "/")
	result, err := query(ctx, inspectQuery, "owner="+owner, "name="+name, "base="+base, "branch="+branch,
		"baseRef=refs/heads/"+base, "headRef=refs/heads/"+branch)
	if err != nil {
		return Review{}, err
	}
	return result.Data.Repository.review(repo, base, branch)
}

func (r repository) review(repo, base, branch string) (Review, error) {
	if r.ID == "" || !strings.EqualFold(r.NameWithOwner, repo) {
		return Review{}, errors.New("check the GitHub remote and repository access")
	}
	if !validSHA(r.Base.Target.OID) {
		return Review{}, errors.New("GitHub base branch is missing or unreadable")
	}
	if r.DefaultBranchRef.Name == "" || strings.EqualFold(branch, r.DefaultBranchRef.Name) {
		return Review{}, errors.New("choose a GitHub working branch distinct from the default branch")
	}
	review := Review{BaseSHA: r.Base.Target.OID, RepositoryID: r.ID}
	if r.Head != nil {
		if !validSHA(r.Head.Target.OID) || r.Head.Rules == nil || r.Head.Rules.TotalCount == nil {
			return Review{}, errors.New("cannot verify the GitHub working branch")
		}
		if r.Head.BranchProtectionRule != nil || *r.Head.Rules.TotalCount != 0 {
			return Review{}, errors.New("choose an unprotected GitHub working branch")
		}
		review.HeadSHA = r.Head.Target.OID
	}
	if err := review.match(r.Open, repo, base, branch, openState); err != nil {
		return Review{}, err
	}
	if review.State == "" {
		if err := review.match(r.History, repo, base, branch, "CLOSED", "MERGED"); err != nil {
			return Review{}, err
		}
	}
	return review, nil
}

func (r *Review) match(list pulls, repo, base, branch string, states ...string) error {
	if list.Nodes == nil || list.TotalCount < len(list.Nodes) {
		return errors.New("cannot verify all matching GitHub pull requests")
	}
	open := slices.Contains(states, openState)
	for _, pr := range list.Nodes {
		if open && pr.HeadRepository.ID == "" {
			return errors.New("cannot identify the GitHub pull request source")
		}
		if pr.HeadRepository.ID != r.RepositoryID || pr.HeadRefName != branch {
			continue
		}
		if pr.BaseRefName != base || r.State != "" {
			return errors.New("GitHub working branch already has a conflicting pull request")
		}
		if pr.Number <= 0 || !validSHA(pr.HeadRefOID) || !slices.Contains(states, pr.State) {
			return errors.New("cannot verify the GitHub pull request")
		}
		switch pr.ReviewDecision {
		case "", "REVIEW_REQUIRED", "CHANGES_REQUESTED", "APPROVED":
			r.Decision = pr.ReviewDecision
		default:
			return errors.New("unknown GitHub review decision")
		}
		r.State, r.PRHead = pr.State, pr.HeadRefOID
		r.URL = "https://github.com/" + repo + "/pull/" + strconv.Itoa(pr.Number)
		if !open {
			return nil
		}
	}
	if list.TotalCount > len(list.Nodes) {
		return errors.New("cannot verify all matching GitHub pull requests")
	}
	return nil
}

// Open reuses or creates a pull request only for the approved pair of branch tips.
func Open(ctx context.Context, repo, base, branch, head string, expected Review) (Review, error) {
	before, err := Inspect(ctx, repo, base, branch)
	if err != nil {
		return Review{}, err
	}
	if head == "" || before.RepositoryID != expected.RepositoryID || before.BaseSHA != expected.BaseSHA ||
		before.HeadSHA != head {
		return Review{}, errors.New("GitHub branch tips changed, review again")
	}
	switch before.State {
	case "CLOSED":
		return Review{}, errors.New("the GitHub pull request was closed without merging, choose another branch")
	case "MERGED":
		if before.PRHead == head {
			return Review{}, errors.New("the GitHub pull request already merged this revision")
		}
	case openState:
		if before.PRHead != head {
			return Review{}, errors.New("GitHub pull request head changed, review again")
		}
		return before, nil
	}

	// GitHub accepts branch names, not expected tips. Recheck even if the creation response was lost.
	result, createErr := query(ctx, openMutation, "repo="+before.RepositoryID, "base="+base, "branch="+branch)
	after, err := Inspect(ctx, repo, base, branch)
	if err != nil {
		return Review{}, fmt.Errorf("check GitHub before retrying, the pull request may exist: %w", err)
	}
	if after.RepositoryID != before.RepositoryID || after.BaseSHA != expected.BaseSHA || after.HeadSHA != head ||
		after.State != openState || after.PRHead != head {
		return Review{}, errors.New("cannot confirm the pull request and reviewed tips, check GitHub before retrying")
	}
	if number := result.Data.CreatePullRequest.PullRequest.Number; createErr == nil && number != 0 &&
		!strings.HasSuffix(after.URL, "/"+strconv.Itoa(number)) {
		return Review{}, errors.New("pull request changed, check GitHub before retrying")
	}
	return after, nil
}

type output []byte

func (out *output) Write(data []byte) (int, error) {
	const limit = 128 << 10
	if len(*out)+len(data) > limit {
		return 0, errors.New("GitHub response exceeds limit")
	}
	*out = append(*out, data...)
	return len(data), nil
}

func query(ctx context.Context, document string, fields ...string) (response, error) {
	const timeout = 15 * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args := []string{"api", "graphql", "--hostname", "github.com", "-f", "query=" + document}
	for _, field := range fields {
		args = append(args, "-f", field)
	}
	// Raw gh fields are literal strings, never file paths or flags.
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Env = append(os.Environ(), "GH_HOST=github.com", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1",
		"GH_NO_EXTENSION_UPDATE_NOTIFIER=1", "GH_DEBUG=", "GH_FORCE_TTY=", "GH_PAGER=")
	cmd.WaitDelay = time.Second
	var out output
	cmd.Stdout = &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return response{}, ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return response{}, errors.New("install GitHub CLI (gh) to use GitHub reviews")
	}
	var result response
	// Only explicit nulls indicate an absent working branch or protection rule.
	result.Data.Repository.Head = &ref{BranchProtectionRule: &struct{}{}}
	if err != nil || json.Unmarshal(out, &result) != nil || len(result.Errors) != 0 {
		return response{}, errors.New("check network, gh auth status --hostname github.com and repository permissions")
	}
	return result, nil
}
