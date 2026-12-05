package gdpspec

import (
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

// SPEC.md section 7: a tag is a semver version after normalizing. The GDScript library's
// Versions reads tags the same way, and both pass fixtures/versions.json.

var dateTag = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`)

// normalizeVersion accepts optional v/V prefixes, shortened numeric cores, and exact
// stable/release/final/ga suffixes (case-insensitive). Other suffixes retain SemVer
// precedence. The original tag is never changed.
func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		v = v[1:]
	}
	if dateTag.MatchString(v) {
		return ""
	}
	core, suffix := v, ""
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		core, suffix = v[:i], v[i:]
	}
	for strings.Count(core, ".") < 2 {
		core += ".0"
	}
	normalized := "v" + core + suffix
	if !semver.IsValid(normalized) {
		return normalized
	}
	prerelease := semver.Prerelease(normalized)
	switch strings.ToLower(prerelease) {
	case "-stable", "-release", "-final", "-ga":
		return "v" + core + strings.TrimPrefix(suffix, prerelease)
	}
	return normalized
}

// CompareVersions returns -1, 0, or 1 and whether both tags are versions. Stable release
// suffixes compare equal to bare versions; build metadata does not affect precedence.
func CompareVersions(a, b string) (order int, ok bool) {
	a, b = normalizeVersion(a), normalizeVersion(b)
	if !semver.IsValid(a) || !semver.IsValid(b) {
		return 0, false
	}
	return semver.Compare(a, b), true
}

// IsVersion reports whether a tag reads as a version.
func IsVersion(v string) bool { return semver.IsValid(normalizeVersion(v)) }

// IsPrerelease reports whether a tag is a version with a prerelease suffix that is not a
// stable alias.
func IsPrerelease(v string) bool { return semver.Prerelease(normalizeVersion(v)) != "" }

// TagInfo is a release (or a bare git tag) as PickLatest weighs it.
type TagInfo struct {
	Tag        string
	Prerelease bool // the host's flag; a prerelease suffix counts too
}

// PickLatest is the index of the @latest pick, or -1 for none: a stable release beats any
// prerelease; within a kind the highest version wins, a version beats a tag that isn't one,
// and a tie keeps the earlier entry.
func PickLatest(tags []TagInfo) int {
	best := -1
	pre := func(t TagInfo) bool { return t.Prerelease || IsPrerelease(t.Tag) }
	for i, t := range tags {
		if best == -1 || (pre(tags[best]) && !pre(t)) {
			best = i
			continue
		}
		if pre(tags[best]) != pre(t) {
			continue
		}
		if order, ok := CompareVersions(t.Tag, tags[best].Tag); (ok && order > 0) ||
			(!IsVersion(tags[best].Tag) && IsVersion(t.Tag)) {
			best = i
		}
	}
	return best
}
