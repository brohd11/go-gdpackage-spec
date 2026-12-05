# go-gdpackage-spec

The Go reader for the cfg that makes a folder a Godot package, and for the require specs that name its
dependencies, as
[godot-gdpackage-spec](https://github.com/brohd11/godot-gdpackage-spec) (`src/package_cfg.gd`) defines
it. gdaddon and gdsh-pkg both read cfgs through it, so they agree with the exporter.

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
```

## Conformance

The spec itself (`SPEC.md`) and its shared test cases live in godot-gdpackage-spec under
`_export_ignore/spec/`. That repo is checked out here as the `testdata/gdpackage-spec` submodule, pinned to the
spec tag this module passes, and `fixtures_test.go` runs its fixtures. The submodule is test-only: Go
module downloads leave submodules out, so the constants above stay written in Go and the fixtures
keep them honest.

```sh
git submodule update --init       # then: go test ./...
GDPACKAGE_SPEC_DIR=/path/to/godot-gdpackage-spec go test ./...   # an unpushed checkout
```
Without either, the fixture tests skip.
