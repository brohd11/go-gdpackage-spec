package gdpspec

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Mode says what Place takes from a tree.
type Mode string

const (
	// ModeInstall takes everything a zip holds, asset packs and bundles included (gdaddon).
	ModeInstall Mode = "install"
	// ModePackage takes exactly the repo's own package, or fails (dependency resolvers, gdsh-pkg).
	ModePackage Mode = "package"
)

// The spec's layout error kinds.
var (
	ErrEmpty     = errors.New("the package is empty")
	ErrNoPath    = errors.New("cfg at the package root but no path= (or dir=)")
	ErrNoPackage = errors.New("no package cfg anywhere in the package")
	ErrAmbiguous = errors.New("several package folders")
)

// junkFiles are archive noise dropped before placing, beside anything under __MACOSX/.
var junkFiles = []string{".DS_Store", "Thumbs.db", "desktop.ini", "ehthumbs.db"}

// IsJunk reports archive noise: anything under __MACOSX/ and OS metadata files.
func IsJunk(rel string) bool {
	return strings.HasPrefix(rel, "__MACOSX/") || slices.Contains(junkFiles, path.Base(rel))
}

// versionStamped matches a release asset's version-stamped wrapper folder (MyPlugin-1.2.3,
// foo_v2.0), not a plain layout folder (addon_lib).
var versionStamped = regexp.MustCompile(`(^|[-_.])v?\d+(\.\d+)+`)

// PlaceOptions are Place's inputs beside the tree.
type PlaceOptions struct {
	Mode          Mode
	RepoID        string // package mode: the repo whose package is wanted
	RootDefault   string // package mode: install path for a root cfg without one
	Name          string // install mode: fallback folder name
	Pinned        string // install mode: the user's chosen install path
	SourceArchive bool   // the tree is a host's generated source archive
}

// Placement is one folder of the tree and where it installs. Src is slash-separated and
// relative to the tree's root ("" is the root); Dest is relative to res://.
type Placement struct {
	Src  string
	Dest string
}

// Place decides which folders of a tree install where (SPEC.md section 4). files are
// slash-separated paths relative to the tree's root; cfgAt reads the package cfg in a dir
// that holds one. The GDScript library's Layout.place follows the same steps, and both pass
// fixtures/layout.json.
func Place(files []string, cfgAt func(dir string) (Cfg, bool), opts PlaceOptions) ([]Placement, error) {
	var clean []string
	for _, f := range files {
		f = strings.TrimPrefix(f, "./")
		if f != "" && !strings.HasSuffix(f, "/") && !IsJunk(f) {
			clean = append(clean, f)
		}
	}
	if len(clean) == 0 {
		return nil, ErrEmpty
	}
	cfgDirs := map[string]bool{}
	for _, f := range clean {
		if slices.Contains(Names, path.Base(f)) {
			cfgDirs[dirOf(f)] = true
		}
	}

	wrapper := wrapperOf(clean, cfgDirs, opts.SourceArchive)
	if wrapper != "" {
		for i := range clean {
			clean[i] = strings.TrimPrefix(clean[i], wrapper+"/")
		}
		inner := map[string]bool{}
		for d := range cfgDirs {
			if d == wrapper {
				inner[""] = true
			} else {
				inner[strings.TrimPrefix(d, wrapper+"/")] = true
			}
		}
		cfgDirs = inner
	}
	rootName := opts.Name
	if wrapper != "" && !opts.SourceArchive {
		rootName = wrapper // the author's own folder
	}
	unwrap := func(dir string) string { return joinRel(wrapper, dir) }
	cfgOf := func(dir string) (Cfg, bool) {
		if !cfgDirs[dir] {
			return Cfg{}, false
		}
		return cfgAt(unwrap(dir))
	}
	installPath := func(dir string) string {
		if c, ok := cfgOf(dir); ok {
			return cleanInstallPath(c.InstallPath())
		}
		return ""
	}
	pinned := cleanInstallPath(opts.Pinned)

	// Root cfg: the whole tree is the package.
	if cfgDirs[""] {
		dest := installPath("")
		if opts.Mode == ModeInstall {
			dest = first(pinned, dest, "addons/"+rootName)
		} else if dest == "" {
			if dest = cleanInstallPath(opts.RootDefault); dest == "" {
				return nil, fmt.Errorf("%w; add path=\"addons/...\" to it", ErrNoPath)
			}
		}
		return []Placement{{Src: wrapper, Dest: dest}}, nil
	}

	// Candidates: the shallowest addons/ folder's children, else the top-level cfg folders.
	base := shallowestAddons(clean, cfgDirs)
	var candidates []string
	if base != "" {
		for _, child := range childDirsOf(clean, base) {
			childDir := base + "/" + child
			if cfgDirs[childDir] {
				candidates = append(candidates, childDir)
			} else if nested := topCfgDirs(cfgDirs, childDir); len(nested) > 0 {
				candidates = append(candidates, nested...)
			} else {
				candidates = append(candidates, childDir) // no cfg at all, e.g. an icon pack
			}
		}
	}
	if len(candidates) == 0 {
		base = ""
		candidates = topCfgDirs(cfgDirs, "")
	}
	defaultDest := func(c string) string {
		if own := installPath(c); own != "" {
			return own
		}
		if base != "" {
			return "addons/" + strings.TrimPrefix(c, base+"/")
		}
		return "addons/" + c
	}

	if opts.Mode == ModeInstall {
		switch len(candidates) {
		case 0:
			return []Placement{{Src: wrapper, Dest: first(pinned, "addons/"+rootName)}}, nil
		case 1:
			return []Placement{{Src: unwrap(candidates[0]), Dest: first(pinned, defaultDest(candidates[0]))}}, nil
		}
		out := make([]Placement, 0, len(candidates))
		for _, c := range candidates {
			out = append(out, Placement{Src: unwrap(c), Dest: defaultDest(c)})
		}
		slices.SortFunc(out, func(a, b Placement) int { return strings.Compare(a.Src, b.Src) })
		return out, nil
	}

	if len(candidates) == 0 {
		return nil, ErrNoPackage
	}
	var withCfg, matching []string
	for _, c := range candidates {
		cfg, ok := cfgOf(c)
		if !ok {
			continue
		}
		withCfg = append(withCfg, c)
		if opts.RepoID != "" && RepoIDFromURL(cfg.URL()) == opts.RepoID {
			matching = append(matching, c)
		}
	}
	var chosen string
	switch {
	case len(matching) == 1:
		chosen = matching[0]
	case len(matching) > 1:
		return nil, fmt.Errorf("%w: several have url= naming %s: %s", ErrAmbiguous, opts.RepoID, strings.Join(matching, ", "))
	case len(withCfg) == 1:
		chosen = withCfg[0]
	case len(withCfg) == 0 && len(candidates) == 1:
		chosen = candidates[0]
	default:
		return nil, fmt.Errorf("%w and none has url= naming %s: %s", ErrAmbiguous, opts.RepoID, strings.Join(candidates, ", "))
	}
	return []Placement{{Src: unwrap(chosen), Dest: defaultDest(chosen)}}, nil
}

// PlaceDir runs Place on a tree on disk, such as an extracted zip.
func PlaceDir(root string, opts PlaceOptions) ([]Placement, error) {
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	return Place(files, func(dir string) (Cfg, bool) {
		c, err := Load(filepath.Join(root, filepath.FromSlash(dir)))
		return c, err == nil
	}, opts)
}

// wrapperOf is the one top folder every file sits in, when it is a wrapper rather than a
// layout level like addons/ or addon_lib/.
func wrapperOf(files []string, cfgDirs map[string]bool, sourceArchive bool) string {
	top := ""
	for _, f := range files {
		seg, _, ok := strings.Cut(f, "/")
		if !ok {
			return ""
		}
		if top == "" {
			top = seg
		} else if seg != top {
			return ""
		}
	}
	if sourceArchive || cfgDirs[top] || len(topCfgDirs(cfgDirs, top)) == 0 || versionStamped.MatchString(top) {
		return top
	}
	return ""
}

// shallowestAddons is the shallowest dir named addons that a file sits under, outside any
// cfg dir (an export's vendor/addons belongs to its package); ties go to the alphabetically first.
func shallowestAddons(files []string, cfgDirs map[string]bool) string {
	best, bestDepth := "", -1
	for _, f := range files {
		segs := strings.Split(f, "/")
		for i := 0; i < len(segs)-1; i++ { // the last segment is the file name
			if segs[i] != "addons" {
				continue
			}
			p := strings.Join(segs[:i+1], "/")
			if insideCfgDir(p, cfgDirs) {
				break
			}
			if best == "" || i < bestDepth || (i == bestDepth && p < best) {
				best, bestDepth = p, i
			}
			break
		}
	}
	return best
}

func insideCfgDir(p string, cfgDirs map[string]bool) bool {
	for d := range cfgDirs {
		if d != "" && strings.HasPrefix(p, d+"/") {
			return true
		}
	}
	return false
}

func childDirsOf(files []string, dir string) []string {
	seen := map[string]bool{}
	for _, f := range files {
		rest, ok := strings.CutPrefix(f, dir+"/")
		if !ok {
			continue
		}
		if child, _, nested := strings.Cut(rest, "/"); nested {
			seen[child] = true
		}
	}
	out := make([]string, 0, len(seen))
	for c := range seen {
		out = append(out, c)
	}
	slices.Sort(out)
	return out
}

// topCfgDirs is the cfg dirs under `under` (anywhere, for "") not inside another one there.
func topCfgDirs(cfgDirs map[string]bool, under string) []string {
	var inside []string
	for d := range cfgDirs {
		if d != "" && d != under && (under == "" || strings.HasPrefix(d, under+"/")) {
			inside = append(inside, d)
		}
	}
	var out []string
	for _, d := range inside {
		nested := false
		for _, o := range inside {
			if o != d && strings.HasPrefix(d, o+"/") {
				nested = true
				break
			}
		}
		if !nested {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

// cleanInstallPath trims res:// and a trailing /, and drops an absolute or escaping path.
func cleanInstallPath(p string) string {
	p = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(p), "res://"), "/")
	if strings.HasPrefix(p, "/") || slices.Contains(strings.Split(p, "/"), "..") {
		return ""
	}
	return p
}

func dirOf(f string) string {
	if i := strings.LastIndex(f, "/"); i >= 0 {
		return f[:i]
	}
	return ""
}

func joinRel(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "/" + b
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
