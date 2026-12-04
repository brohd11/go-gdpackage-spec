# go-gdpackage-spec

The Go reader for the cfg that makes a folder a Godot package, as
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
```
