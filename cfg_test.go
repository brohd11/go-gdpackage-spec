package gdpspec

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseINIArrays(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"empty", "require=[]", "[]"},
		{"CRLF and no final newline", "require=[\r\n\"u/r\",\r\n]", "[\r\n\"u/r\",\r\n]"},
		{"quoted brackets and comments", `require=["u/r/release@v1:x[0];#.zip", 'u/s]'] ; end`, `["u/r/release@v1:x[0];#.zip", 'u/s]']`},
		{"escaped quote", `require=["a\"]#;b", "c\\", "d"]`, `["a\"]#;b", "c\\", "d"]`},
		{"nested array", "require=[\n[\"a\", \"b\"], # ] ignored\n[\"c\"],\n]", "[\n[\"a\", \"b\"], \n[\"c\"],\n]"},
		{"comment before closing bracket", "require=[\n; ]\n# ]\n\"u/r\"\n] # end", "[\n\n\n\"u/r\"\n]"},
		{"last key wins", "require=[\n\"u/old\"\n]\nrequire=[\"u/new\"]", `["u/new"]`},
		{"scalar overrides array", "require=[\n\"u/old\"\n]\nrequire=u/new", "u/new"},
		{"quoted key", "\"require\"=[\n\"u/r\"\n]", "[\n\"u/r\"\n]"},
		{"token collision", "other=__gdpspec_array_0__\nrequire=[\"u/r\"]", `["u/r"]`},
		{"after multiline scalar", "description=\"\"\"text\nrequire=[fake\n\"\"\"\nrequire=[\n\"u/r\"\n]", "[\n\"u/r\"\n]"},
		{"after backtick scalar", "description=`text\nrequire=[fake\n`\nrequire=[\"u/r\"]", `["u/r"]`},
		{"after continuation", "description=text\\\nrequire=[fake\nrequire=[\"u/r\"]", `["u/r"]`},
		{"quoted scalar ignores continuation", "description=`text` ; \\\nrequire=[\n\"u/r\"\n]", "[\n\"u/r\"\n]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := ParseINI([]byte("[plugin]\n" + tc.body))
			if err != nil {
				t.Fatal(err)
			}
			if got := Merged(cfg).Key("require").Value(); got != tc.want {
				t.Fatalf("require = %q, want %q", got, tc.want)
			}
			if tc.name == "token collision" && Merged(cfg).Key("other").Value() != "__gdpspec_array_0__" {
				t.Fatal("scalar token collision")
			}
		})
	}
}

func TestParseINIArrayErrors(t *testing.T) {
	for _, value := range []string{"[", "[\n\"u/r\"", "[\"u/r]", "[[\"u/r\"]", "[\"u/r\"] garbage", "[ # ]"} {
		_, err := ParseINI([]byte("[plugin]\nname=Demo\nrequire=" + value))
		if err == nil || !strings.Contains(err.Error(), "key require at line 3") {
			t.Fatalf("array %q: expected key and line in error, got %v", value, err)
		}
	}
}

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFindOrder(t *testing.T) {
	dir := t.TempDir()
	if Has(dir) || Find(dir) != "" {
		t.Fatal("empty dir has a cfg")
	}
	for i := len(Names) - 1; i >= 0; i-- {
		write(t, dir, Names[i], "[plugin]\n")
		if got := filepath.Base(Find(dir)); got != Names[i] {
			t.Fatalf("Find = %s, want %s", got, Names[i])
		}
	}
	if got := len(FindAll(dir)); got != len(Names) {
		t.Fatalf("FindAll found %d", got)
	}
	if _, err := Load(t.TempDir()); !errors.Is(err, ErrNoCfg) {
		t.Fatalf("Load of an empty dir: %v", err)
	}
}

// [package] overrides key by key: keys it lacks still come from [addon], then [plugin].
func TestSectionPrecedence(t *testing.T) {
	c, err := Parse([]byte("[plugin]\nname=\"base\"\nversion=\"1.0.0\"\npath=\"addons/p\"\n" +
		"[addon]\nname=\"legacy\"\nversion=\"2.0.0\"\n[package]\nversion=\"3.0.0\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Version() != "3.0.0" || c.Name() != "legacy" || c.InstallPath() != "addons/p" || c.InstallName() != "p" {
		t.Fatalf("got version %q name %q path %q", c.Version(), c.Name(), c.InstallPath())
	}
}

func TestPluginCfgPackage(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "plugin.cfg", "[plugin]\n\nname=\"Namespace\"\nversion=\"0.8.0\"\nscript=\"plugin.gd\"\n\n"+
		"path=\"addons/namespace\"\nurl=\"https://github.com/o/godot-namespace.git\"\nrequire=[\n\"o/util-r@v1\", ; bundled\n\"o/dialogs@v2\",\n]\n")
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(c.File) != "plugin.cfg" || c.InstallName() != "namespace" || c.URL() != "https://github.com/o/godot-namespace.git" {
		t.Fatalf("got %+v name %q", c, c.InstallName())
	}
	if want := []string{"o/util-r@v1", "o/dialogs@v2"}; !reflect.DeepEqual(c.Require(), want) {
		t.Fatalf("Require = %q", c.Require())
	}
}

func TestInstallPathDirWins(t *testing.T) {
	c, _ := Parse([]byte("[package]\npath=\"addons/a\"\ndir=\"addons/b/\"\n"))
	if c.InstallPath() != "addons/b/" || c.InstallName() != "b" {
		t.Fatalf("path %q name %q", c.InstallPath(), c.InstallName())
	}
	if (Cfg{}).InstallName() != "" {
		t.Fatal("zero Cfg has an install name")
	}
}

// `require` wins over `deps` whenever it is set, even empty.
func TestRequireAliasesDeps(t *testing.T) {
	for _, tc := range []struct {
		body string
		want []string
	}{
		{"deps=[\"u/old\"]", []string{"u/old"}},
		{"deps=[\"u/old\"]\nrequire=[\n]", nil},
		{"deps=[\"u/old\"]\n[addon]\nrequire=[\"u/new\"]", []string{"u/new"}},
	} {
		c, err := Parse([]byte("[plugin]\n" + tc.body))
		if err != nil {
			t.Fatal(err)
		}
		if got := c.Require(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: Require = %q, want %q", tc.body, got, tc.want)
		}
	}
}

func TestParseList(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want []string
	}{
		{"[]", nil},
		{"[\n\"a\",\n 'b' ,\n]", []string{"a", "b"}},
		{`["x,y", "z]"]`, []string{"x,y", "z]"}},
		{"a, b", []string{"a", "b"}},
	} {
		if got := ParseList(tc.raw); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParseList(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}
