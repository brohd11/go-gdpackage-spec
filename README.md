# go-gdpackage-spec

The Go side of the gdpackage spec: the cfg that makes a folder a Godot package, the require specs that
name its dependencies, how tags compare, which release download to install, and where a fetched
package goes, as
[godot-gdpackage-spec](https://github.com/brohd11/godot-gdpackage-spec) (`_export_ignore/spec/SPEC.md`) defines
it. gdaddon and gdsh-pkg build on it, so they agree with the exporter.

- **File:** the first of `plugin.cfg`, `package.cfg`, `addon.cfg`, `version.cfg` in the folder is the
  only one read (`Find`). More than one is a mistake (`FindAll`).
- **Keys:** `[package]`, `[addon]` and `[plugin]` merge key by key, earlier winning, so a plugin.cfg
  keeps Godot's `[plugin]` keys beside package metadata (`Merged`).
- **Arrays:** `ParseINI` shields Godot arrays from ini's line and inline-comment rules, so a `require`
  may span lines and hold `;` or `#` inside strings.

```go
c, err := gdpspec.Load(dir)  // errors.Is(err, gdpspec.ErrNoCfg) for a plain folder
c.Version(); c.InstallName() // "namespace" from path="addons/namespace" (dir= wins over path=)
c.Require()                  // require=, or the older deps= when require is unset

r, err := gdpspec.ParseRequire("u/r/release@v1.0.0:*-linux.zip") // a cfg's require item
r.Kind; r.Tag; r.Glob; r.RepoID()                                 // release, v1.0.0, *-linux.zip, github.com/u/r
gdpspec.ParseTypedRequire("u/r/clone@main")                       // typed at install time: /clone allowed

name, generated, err := gdpspec.PickUpload(uploads, hasSourceArchive, r) // which release download
ps, err := gdpspec.PlaceDir(extracted, gdpspec.PlaceOptions{Mode: gdpspec.ModePackage, RepoID: r.RepoID()})
// ps[0].Src is the package folder, ps[0].Dest its res:// path; ModeInstall takes a whole zip, as gdaddon does

gdpspec.CompareVersions("v1.0.2-stable", "1.0.2") // 0, true: -stable/-release/-final/-ga are the release
i := gdpspec.PickLatest(tags)                      // the @latest pick among []TagInfo{Tag, Prerelease}
```

## Conformance

The spec itself (`SPEC.md`) and its shared test cases live in godot-gdpackage-spec under
`_export_ignore/spec/`. That repo is checked out here as the `testdata/gdpackage-spec` submodule, pinned to the
spec tag this module passes, and `fixtures_test.go` runs its fixtures. The submodule is test-only: Go
module downloads leave submodules out, so the constants above stay written in Go and the fixtures
keep them honest.

```sh
git submodule update --init       # then: go test ./...
GDPACKAGE_SPEC_DIR=/path/to/godot-gdpackage-spec go test -count=1 ./...   # an unpushed checkout; -count=1 because the test cache misses fixture edits outside the module
```
Without either, the fixture tests skip.
