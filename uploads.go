package gdpspec

import (
	"errors"
	"fmt"
	"path"
	"strings"
)

// GdshBuildSuffix names gdpackage's command-only export, which gdsh's package manager installs.
// It sits beside a plugin's own zip in the same release.
const GdshBuildSuffix = "-gdsh.zip"

// The spec's upload error kinds.
var (
	ErrNoSource        = errors.New("no source archive")
	ErrNoUpload        = errors.New("no uploaded release asset")
	ErrAmbiguousUpload = errors.New("no automatic pick among several uploads")
	ErrNoMatch         = errors.New("no upload matches the glob")
)

// AmbiguousUploadError is ErrAmbiguousUpload with the uploads that tied.
type AmbiguousUploadError struct {
	Tag     string
	Glob    string // "" when no glob narrowed them
	Uploads []string
}

func (e *AmbiguousUploadError) Error() string {
	if e.Glob != "" {
		return fmt.Sprintf("%v: %q matches %s of %s", ErrAmbiguousUpload, e.Glob, strings.Join(e.Uploads, ", "), e.Tag)
	}
	return fmt.Sprintf("%v: %s has %s", ErrAmbiguousUpload, e.Tag, strings.Join(e.Uploads, ", "))
}

func (e *AmbiguousUploadError) Is(target error) bool { return target == ErrAmbiguousUpload }

// IsGdshBuild reports whether an upload is a gdsh command build, case ignored.
func IsGdshBuild(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), GdshBuildSuffix)
}

// IsUpload reports whether a release file counts as an upload: a .zip, case ignored.
func IsUpload(name string) bool { return strings.HasSuffix(strings.ToLower(name), ".zip") }

// PickUpload is the download a require spec installs from a release (SPEC.md section 3):
// the upload's name, or generated for the host's source archive. uploads are the release's
// file names; hasGenerated says whether the host offers a source archive. The GDScript
// library's Uploads.pick follows the same rules, and both pass fixtures/assets.json.
func PickUpload(uploads []string, hasGenerated bool, r Require) (name string, generated bool, err error) {
	if r.Kind != KindRelease {
		if hasGenerated {
			return "", true, nil
		}
		return "", false, fmt.Errorf("%w for %s", ErrNoSource, r.Tag)
	}
	var zips []string
	for _, u := range uploads {
		if IsUpload(u) {
			zips = append(zips, u)
		}
	}
	listed := "no uploads"
	if len(zips) > 0 {
		listed = strings.Join(zips, ", ")
	}
	if r.Glob != "" {
		var matched []string
		for _, u := range zips {
			if ok, _ := path.Match(r.Glob, u); ok {
				matched = append(matched, u)
			}
		}
		switch len(matched) {
		case 1:
			return matched[0], false, nil
		case 0:
			return "", false, fmt.Errorf("%w: %s of %s (%s)", ErrNoMatch, r.Glob, r.Tag, listed)
		}
		return "", false, &AmbiguousUploadError{Tag: r.Tag, Glob: r.Glob, Uploads: matched}
	}
	var addon []string
	for _, u := range zips {
		if !IsGdshBuild(u) {
			addon = append(addon, u)
		}
	}
	switch len(addon) {
	case 1:
		return addon[0], false, nil
	case 0:
		if len(zips) > 0 {
			return "", false, fmt.Errorf("%w: %s uploads only gdsh command builds (*-gdsh.zip); pick one with :<glob>", ErrNoUpload, r.Tag)
		}
		return "", false, fmt.Errorf("%w for %s", ErrNoUpload, r.Tag)
	}
	return "", false, &AmbiguousUploadError{Tag: r.Tag, Uploads: addon}
}
