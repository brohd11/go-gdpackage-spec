// Package gdpspec reads the cfg that makes a folder a Godot package, as gdpackage's
// spec library (godot-gdpackage-spec, src/package_cfg.gd) defines it, so every Go tool
// that installs or inspects packages agrees with the exporter on which file and keys count.
package gdpspec

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"gopkg.in/ini.v1"
)

// Names are the cfg files, in lookup order: the first found is the only one read.
// addon.cfg and version.cfg are legacy.
var Names = []string{"plugin.cfg", "package.cfg", "addon.cfg", "version.cfg"}

// Sections hold package keys, in precedence order, merged key by key: a plugin.cfg keeps
// Godot's [plugin] keys beside package metadata. [addon] is legacy.
var Sections = []string{"package", "addon", "plugin"}

// ErrNoCfg is returned by Load for a folder without any of Names.
var ErrNoCfg = errors.New("no package cfg")

// Find is the path of dir's cfg (the first of Names present), or "".
func Find(dir string) string {
	for _, name := range Names {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// FindAll lists every cfg in dir, in Names order. More than one is a mistake: only the
// first is read.
func FindAll(dir string) []string {
	var out []string
	for _, name := range Names {
		p := filepath.Join(dir, name)
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// Has reports whether dir is a package folder.
func Has(dir string) bool { return Find(dir) != "" }

// Merged overlays the package sections of f into one section, Sections precedence winning.
func Merged(f *ini.File) *ini.Section {
	merged := ini.Empty().Section("")
	for i := len(Sections) - 1; i >= 0; i-- {
		s, err := f.GetSection(Sections[i])
		if err != nil {
			continue
		}
		for _, k := range s.Keys() {
			merged.Key(k.Name()).SetValue(k.Value())
		}
	}
	return merged
}

// Cfg is a package cfg's merged keys.
type Cfg struct {
	File string // the file read; "" from Parse
	sec  *ini.Section
}

// Parse reads cfg text.
func Parse(data []byte) (Cfg, error) {
	f, err := ParseINI(data)
	if err != nil {
		return Cfg{}, err
	}
	return Cfg{sec: Merged(f)}, nil
}

// Load reads dir's cfg (see Find). A folder without one returns ErrNoCfg.
func Load(dir string) (Cfg, error) {
	p := Find(dir)
	if p == "" {
		return Cfg{}, fmt.Errorf("%s: %w", dir, ErrNoCfg)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return Cfg{}, err
	}
	c, err := Parse(data)
	if err != nil {
		return Cfg{}, fmt.Errorf("%s: %w", p, err)
	}
	c.File = p
	return c, nil
}

// Section is the merged section, for callers that need ini's own API.
func (c Cfg) Section() *ini.Section {
	if c.sec == nil {
		return ini.Empty().Section("")
	}
	return c.sec
}

// Has reports whether any package section sets key.
func (c Cfg) Has(key string) bool { return c.Section().HasKey(key) }

// Raw is key's value as ini returns it: an array keeps its brackets.
func (c Cfg) Raw(key string) string { return c.Section().Key(key).String() }

// String is key's value, trimmed and unquoted, or "".
func (c Cfg) String(key string) string { return unquote(c.Raw(key)) }

// List is key's Godot array as strings, unquoted; empty items are dropped.
func (c Cfg) List(key string) []string { return ParseList(c.Raw(key)) }

func (c Cfg) Name() string    { return c.String("name") }
func (c Cfg) Version() string { return c.String("version") }
func (c Cfg) URL() string     { return c.String("url") }

// InstallPath is the project path the package installs to (`dir`, else `path`), e.g.
// addons/_lib/util_r, or "".
func (c Cfg) InstallPath() string {
	if p := c.String("dir"); p != "" {
		return p
	}
	return c.String("path")
}

// InstallName is InstallPath's last segment, the folder name, or "".
func (c Cfg) InstallName() string {
	p := strings.TrimRight(filepath.ToSlash(c.InstallPath()), "/")
	if p == "" {
		return ""
	}
	return path.Base(p)
}

// Require lists the package's dependency specs ("owner/repo@tag"). `require` aliases the
// older `deps` and wins whenever it is set, even empty.
func (c Cfg) Require() []string {
	if c.Has("require") {
		return c.List("require")
	}
	return c.List("deps")
}

// ParseList splits a Godot array literal into unquoted items, honouring quotes so a comma or
// bracket inside a string stays in it. A value without brackets is read as a bare list.
func ParseList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "[") && strings.HasSuffix(raw, "]") {
		raw = raw[1 : len(raw)-1]
	}
	var out []string
	var cur strings.Builder
	var quote byte
	flush := func() {
		if item := unquote(cur.String()); item != "" {
			out = append(out, item)
		}
		cur.Reset()
	}
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		switch {
		case quote != 0:
			if ch == '\\' && i+1 < len(raw) {
				cur.WriteByte(ch)
				i++
				ch = raw[i]
			} else if ch == quote {
				quote = 0
			}
		case ch == '"' || ch == '\'':
			quote = ch
		case ch == ',':
			flush()
			continue
		}
		cur.WriteByte(ch)
	}
	flush()
	return out
}

func unquote(s string) string {
	return strings.Trim(strings.TrimSpace(s), `"'`)
}
