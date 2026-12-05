package gdpspec

import (
	"errors"
	"fmt"
	"strings"
)

// Kind is what a require spec asks for from its repo.
type Kind string

const (
	KindSource  Kind = "source"  // the tag's source tree (the default)
	KindRelease Kind = "release" // the tag's uploaded release asset
	KindClone   Kind = "clone"   // a live checkout at a branch; typed specs only
)

// DefaultHost is assumed when a spec names only owner/repo.
const DefaultHost = "github.com"

// LatestTag is the reserved ref for the newest non-prerelease. A real tag named `latest`
// cannot be pinned by name.
const LatestTag = "latest"

// IsLatestTag reports whether ref is the reserved LatestTag, case-insensitively.
func IsLatestTag(ref string) bool { return strings.EqualFold(ref, LatestTag) }

// legacyClonePrefix is the old `clone:owner/repo` spelling, read as plain source.
const legacyClonePrefix = "clone:"

// ErrInvalidRequire is the spec's `invalid` error kind.
var ErrInvalidRequire = errors.New("invalid require spec")

// Require is one spec in the grammar `[host/]owner/repo[/source|/release|/clone][@ref[:glob]]`
// (SPEC.md section 2). The GDScript library's Require reads the same grammar, and both pass
// fixtures/require.json.
type Require struct {
	Host  string
	Owner string
	Repo  string
	Kind  Kind
	Tag   string // a branch for KindClone; "" pins nothing
	Glob  string // which /release upload, when there are several
}

// URL is the repo's canonical https url.
func (r Require) URL() string { return fmt.Sprintf("https://%s/%s/%s", r.Host, r.Owner, r.Repo) }

// RepoID is how dependencies match: see RepoIDOf.
func (r Require) RepoID() string { return RepoIDOf(r.Host, r.Owner, r.Repo) }

// RepoIDOf is `host/owner/repo` in lower case, with `www.` and `.git` dropped.
func RepoIDOf(host, owner, repo string) string {
	return strings.ToLower(strings.TrimPrefix(host, "www.") + "/" + owner + "/" + strings.TrimSuffix(repo, ".git"))
}

// ParseRequire parses a declared spec, one from a cfg's require list. It never yields a clone.
func ParseRequire(spec string) (Require, error) { return parseRequire(spec, false) }

// ParseTypedRequire parses a spec typed at install time, which alone may ask for /clone.
func ParseTypedRequire(spec string) (Require, error) { return parseRequire(spec, true) }

func parseRequire(spec string, typed bool) (Require, error) {
	invalid := fmt.Errorf("%w: %q", ErrInvalidRequire, spec)
	spec = strings.TrimPrefix(strings.TrimSpace(spec), legacyClonePrefix)
	r := Require{Host: DefaultHost, Kind: KindSource}
	path := spec
	if at := strings.LastIndex(spec, "@"); at >= 0 {
		path, r.Tag = spec[:at], strings.TrimSpace(spec[at+1:])
		// git forbids `:` in tags, so this split is unambiguous.
		if colon := strings.Index(r.Tag, ":"); colon >= 0 {
			r.Tag, r.Glob = strings.TrimSpace(r.Tag[:colon]), strings.TrimSpace(r.Tag[colon+1:])
			if r.Glob == "" {
				return Require{}, invalid
			}
		}
	}
	// A first segment is a host only with a dot, keeping `owner/repo/release` apart from
	// `host/owner/repo`.
	parts := strings.Split(strings.Trim(strings.TrimSpace(path), "/"), "/")
	if len(parts) >= 3 && strings.Contains(parts[0], ".") {
		r.Host, parts = parts[0], parts[1:]
	}
	if len(parts) == 3 {
		r.Kind, parts = Kind(parts[2]), parts[:2]
	}
	// A colon is only allowed in the host, as a port.
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" || strings.Contains(parts[0]+parts[1], ":") {
		return Require{}, invalid
	}
	r.Owner, r.Repo = parts[0], parts[1]
	switch r.Kind {
	case KindSource, KindRelease:
	case KindClone:
		if !typed || IsLatestTag(r.Tag) {
			return Require{}, invalid
		}
	default:
		return Require{}, invalid
	}
	if r.Glob != "" && (r.Kind != KindRelease || r.Tag == "") {
		return Require{}, invalid
	}
	return r, nil
}

// RepoIDFromURL is a repo url's id (see RepoIDOf), or "". scp-style remotes are accepted; a
// file:// url has no host, so it is keyed under `local/` with its last two segments.
func RepoIDFromURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	var host, p string
	switch {
	case strings.HasPrefix(rawURL, "file://"):
		host, p = "local", strings.TrimPrefix(rawURL, "file://")
	case strings.Contains(rawURL, "://"):
		_, rest, _ := strings.Cut(rawURL, "://")
		host, p, _ = strings.Cut(rest, "/")
	case strings.Contains(rawURL, "@") && strings.Contains(rawURL, ":"):
		_, rest, _ := strings.Cut(rawURL, "@")
		host, p, _ = strings.Cut(rest, ":")
	default:
		return ""
	}
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	var parts []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) < 2 {
		return ""
	}
	if host == "local" {
		parts = parts[len(parts)-2:]
	}
	return RepoIDOf(host, parts[0], parts[1])
}
