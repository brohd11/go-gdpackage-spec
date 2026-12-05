package gdpspec

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The shared spec fixtures live in godot-gdpackage-spec (_export_ignore/spec/fixtures), checked
// out as the testdata/gdpackage-spec submodule. GDPACKAGE_SPEC_DIR points at another checkout,
// e.g. an unpushed one in the Godot dev project.
func fixturesDir(t *testing.T) string {
	root := os.Getenv("GDPACKAGE_SPEC_DIR")
	if root == "" {
		root = filepath.Join("testdata", "gdpackage-spec")
	}
	dir := filepath.Join(root, "_export_ignore", "spec", "fixtures")
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("no spec fixtures at %s: run `git submodule update --init` or set GDPACKAGE_SPEC_DIR", dir)
	}
	return dir
}

type fixtureCase[In any] struct {
	Name   string         `json:"name"`
	Input  In             `json:"input"`
	Expect map[string]any `json:"expect"`
}

func loadCases[In any](t *testing.T, name string) []fixtureCase[In] {
	data, err := os.ReadFile(filepath.Join(fixturesDir(t), name))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Cases []fixtureCase[In] `json:"cases"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(file.Cases) == 0 {
		t.Fatalf("%s has no cases", name)
	}
	return file.Cases
}

// asJSON gives a Go value the shape json.Unmarshal gives a fixture value, so they compare.
func asJSON(v any) any {
	if s, ok := v.([]string); ok {
		out := make([]any, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	}
	return v
}

func TestSpecFixturesCfg(t *testing.T) {
	for _, tc := range loadCases[struct {
		Files map[string]string `json:"files"`
	}](t, "cfg.json") {
		t.Run(tc.Name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.Input.Files {
				write(t, dir, name, body)
			}
			c, err := Load(dir)
			if want, ok := tc.Expect["error"]; ok {
				if want != "no_cfg" || !errors.Is(err, ErrNoCfg) {
					t.Fatalf("want error %v, got %v", want, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var files []string
			for _, p := range FindAll(dir) {
				files = append(files, filepath.Base(p))
			}
			got := map[string]any{
				"file": filepath.Base(c.File), "files": files, "name": c.Name(), "version": c.Version(),
				"url": c.URL(), "install_path": c.InstallPath(), "install_name": c.InstallName(),
				"require": append([]string{}, c.Require()...),
			}
			for key, want := range tc.Expect {
				if have := asJSON(got[key]); !reflect.DeepEqual(have, want) {
					t.Errorf("%s = %#v, want %#v", key, have, want)
				}
			}
		})
	}
}

func TestSpecFixturesRequire(t *testing.T) {
	for _, tc := range loadCases[struct {
		Spec    string `json:"spec"`
		Context string `json:"context"`
	}](t, "require.json") {
		t.Run(tc.Name, func(t *testing.T) {
			parse := ParseRequire
			if tc.Input.Context == "typed" {
				parse = ParseTypedRequire
			}
			r, err := parse(tc.Input.Spec)
			if want, ok := tc.Expect["error"]; ok {
				if want != "invalid" || !errors.Is(err, ErrInvalidRequire) {
					t.Fatalf("want error %v, got %+v, %v", want, r, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]any{
				"host": r.Host, "owner": r.Owner, "repo": r.Repo, "kind": string(r.Kind),
				"tag": r.Tag, "glob": r.Glob, "repo_id": r.RepoID(),
			}
			for key, want := range tc.Expect {
				if have := got[key]; !reflect.DeepEqual(have, want) {
					t.Errorf("%s = %#v, want %#v", key, have, want)
				}
			}
		})
	}
}

func TestSpecFixturesLayout(t *testing.T) {
	for _, tc := range loadCases[struct {
		Files         map[string]string `json:"files"`
		Mode          string            `json:"mode"`
		RepoID        string            `json:"repo_id"`
		Name          string            `json:"name"`
		Pinned        string            `json:"pinned"`
		RootDefault   string            `json:"root_default"`
		SourceArchive bool              `json:"source_archive"`
	}](t, "layout.json") {
		t.Run(tc.Name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range tc.Input.Files {
				if strings.HasSuffix(name, "/") {
					os.MkdirAll(filepath.Join(dir, name), 0o755)
					continue
				}
				os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755)
				write(t, dir, name, body)
			}
			got, err := PlaceDir(dir, PlaceOptions{
				Mode: Mode(tc.Input.Mode), RepoID: tc.Input.RepoID, Name: tc.Input.Name,
				Pinned: tc.Input.Pinned, RootDefault: tc.Input.RootDefault, SourceArchive: tc.Input.SourceArchive,
			})
			if want, ok := tc.Expect["error"]; ok {
				kinds := map[string]error{"empty": ErrEmpty, "no_path": ErrNoPath, "no_package": ErrNoPackage, "ambiguous": ErrAmbiguous}
				if !errors.Is(err, kinds[want.(string)]) {
					t.Fatalf("want error %v, got %v, %v", want, got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var have []any
			for _, p := range got {
				have = append(have, map[string]any{"src": p.Src, "dest": p.Dest})
			}
			if want := tc.Expect["placements"]; !reflect.DeepEqual(have, want) {
				t.Errorf("placements = %v, want %v", have, want)
			}
		})
	}
}

func TestSpecFixturesAssets(t *testing.T) {
	for _, tc := range loadCases[struct {
		Uploads   []string `json:"uploads"`
		Generated bool     `json:"generated"`
		Spec      string   `json:"spec"`
	}](t, "assets.json") {
		t.Run(tc.Name, func(t *testing.T) {
			r, err := ParseRequire(tc.Input.Spec)
			if err != nil {
				t.Fatal(err)
			}
			name, generated, err := PickUpload(tc.Input.Uploads, tc.Input.Generated, r)
			if want, ok := tc.Expect["error"]; ok {
				kinds := map[string]error{"no_source": ErrNoSource, "none": ErrNoUpload, "ambiguous": ErrAmbiguousUpload, "no_match": ErrNoMatch}
				if !errors.Is(err, kinds[want.(string)]) {
					t.Fatalf("want error %v, got %q, %v", want, name, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if generated {
				name = "@generated"
			}
			if want := tc.Expect["pick"]; name != want {
				t.Errorf("pick = %q, want %v", name, want)
			}
		})
	}
}

func TestSpecFixturesVersions(t *testing.T) {
	for _, tc := range loadCases[struct {
		Op       string `json:"op"`
		A        string `json:"a"`
		B        string `json:"b"`
		Tag      string `json:"tag"`
		Releases []struct {
			Tag        string `json:"tag"`
			Prerelease bool   `json:"prerelease"`
		} `json:"releases"`
	}](t, "versions.json") {
		t.Run(tc.Name, func(t *testing.T) {
			in := tc.Input
			var got any
			key := ""
			switch in.Op {
			case "compare":
				key = "order"
				order, ok := CompareVersions(in.A, in.B)
				got = float64(order)
				if !ok {
					got = "incomparable"
				}
			case "is_prerelease":
				key, got = "prerelease", IsPrerelease(in.Tag)
			case "latest":
				tags := make([]TagInfo, len(in.Releases))
				for i, r := range in.Releases {
					tags[i] = TagInfo{Tag: r.Tag, Prerelease: r.Prerelease}
				}
				key, got = "pick", "none"
				if i := PickLatest(tags); i >= 0 {
					got = in.Releases[i].Tag
				}
			default:
				t.Fatalf("unknown op %q", in.Op)
			}
			if want := tc.Expect[key]; !reflect.DeepEqual(got, want) {
				t.Errorf("%s = %#v, want %#v", key, got, want)
			}
		})
	}
}
