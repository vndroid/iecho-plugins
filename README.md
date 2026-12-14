# iEcho Plugins

English · [简体中文](README.zh-CN.md) · [新加坡简体](README.zh-SG.md) · [台灣繁體](README.zh-TW.md) · [香港繁體](README.zh-HK.md)

This repository holds iEcho's official plugins and the Go plugin SDK. Plugins are released apart from
iEcho itself: each plugin has its own version and changelog, and pushing a tag publishes it on its own
to this repository's GitHub Releases. The plugin host (the `iecho-plugins` image), the plugin protocol
and installing from the admin console belong to iEcho itself; see `docs/PLUGINS.md` in the iEcho
repository.

| Plugin | Description |
| --- | --- |
| [HelloWorld](helloworld/README.md) | Example plugin that shows a line in the admin top bar; a starting template |
| [Comment2MailGun](comment2mailgun/README.md) | Email notifications for comments and replies, sent through MailGun |
| [Comment2Telegram](comment2telegram/README.md) | Pushes new comments to Telegram through a bot |
| [Comment2SMTP](comment2smtp/README.md) | Email notifications for comments and replies, sent over SMTP |

## Compatibility

Each plugin declares `requires` (the minimum iEcho version) and `api` (the plugin protocol version,
currently 1) in its `plugin.toml`. The plugin host checks both when installing; a package that does not
meet them is listed under unloadable plugins. Both are also stated at the end of each release's notes, so
check them against your iEcho before downloading.

Versions released before this repository existed (HelloWorld, Comment2MailGun and Comment2Telegram 1.0.2
and earlier, Comment2SMTP 0.1.1 and earlier) remain in the iEcho repository's releases, with the same
`plugin/<id>/vX.Y.Z` tags and download URLs. The iEcho repository is private, so downloading them needs a
GitHub token that can read it.

## Download and install

Admin console → Plugins → Install online accepts a release asset URL directly, for example:

```text
https://github.com/vndroid/iecho-plugins/releases/download/plugin/helloworld/v1.0.3/helloworld-1.0.3-linux-amd64.tar.gz
```

You can also download first and install afterwards. `download.sh` needs only GNU wget, jq and sha256sum
and can be copied to a server on its own. It downloads the package for the machine's architecture and the
checksum list of tag `plugin/<id>/v<version>` into the current directory and verifies them; the arguments
are the plugin id and version, and `ARCH=amd64|arm64` picks the architecture. This repository is public,
so no token is needed; set `GITHUB_TOKEN` to download from a private repository, and `REPO` to use another
repository. A missing command or tag, a missing asset or a failed checksum stops it with exit code 1,
leaving no partial files:

```sh
sh download.sh                                   # helloworld 1.0.3
sh download.sh comment2mailgun 1.0.3
ARCH=arm64 sh download.sh comment2telegram v1.0.3
```

With the GitHub CLI installed, `gh` works too:

```sh
gh release download plugin/helloworld/v1.0.3 --repo vndroid/iecho-plugins \
  --pattern '*-linux-amd64.tar.gz' --pattern '*-SHA256SUMS'
grep -- '-linux-amd64.tar.gz$' helloworld-1.0.3-SHA256SUMS | sha256sum -c -
```

Once verified, install it from iEcho's Compose directory:

```sh
docker compose exec -T plugins iecho-plugin install < helloworld-1.0.3-linux-amd64.tar.gz
```

## Building

Requires Go 1.26 or later (releases use the latest patch of the Go version in `.go-version`, the same as
iEcho's plugin host image).

```sh
./build.sh helloworld            # both the amd64 and arm64 packages
./build.sh helloworld arm64      # just one
```

The script runs the plugin's `go vet` and tests, then builds it statically into
`dist/<id>-<version>-linux-<arch>.tar.gz`, holding `plugin.toml`, the program, and the optional
`locales/` and `README.md`.

## Writing a plugin

Go plugins can use `sdk/` and only supply what to do with their settings and hooks:

```go
sdk.Main(sdk.Plugin{
	Configure: func(settings json.RawMessage) error { … },
	Hooks:     map[string]sdk.Hook{"admin_nav": adminNav},
	Events:    map[string]sdk.Event{"comment_submitted": notify},
})
```

Each plugin uses this repository's SDK through `replace iecho.local/plugins/sdk => ../sdk`.
`helloworld/` is a complete example and the template for new plugins. The package format, hooks, events
and protocol are described in `docs/PLUGINS.md` in the iEcho repository. A plugin in another language
only has to serve HTTP over the Unix socket the plugin host gives it, following that protocol.

A change to `sdk/` affects every plugin; it reaches the published packages only when each plugin is
given a new version and tag.

## Releasing a plugin version

While changing a plugin, leave version numbers alone: `version` and `requires` in `<id>/plugin.toml`,
and the version, compatibility and package file name in its README, keep describing the released
version. Record the change under a `## Unreleased` section at the top of `<id>/CHANGELOG*.md` (all five
languages; `## 未发布` in zh-CN and zh-SG, `## 未發布` in zh-TW, `## 未發佈` in zh-HK), with entries written
as `* (Category) …;`. Versions change only when releasing:

1. Raise `version` in `<id>/plugin.toml`, update `api` and `requires` when the protocol or the host
   requirement changes, and update the README to match;
2. Rename the unreleased section of `<id>/CHANGELOG*.md` to `## vX.Y.Z - *YYYY-MM-DD*`; the workflow
   fails if the English one lacks it;
3. Commit this as one commit per plugin, titled `chore(<id>): 发布 X.Y.Z`, whose body lists all the
   changes in this release since the previous one;
4. Tag that commit and push the tag:
   `git tag -s plugin/<id>/vX.Y.Z -m plugin/<id>/vX.Y.Z && git push origin plugin/<id>/vX.Y.Z`.

The `release-plugins` workflow then checks that the tag's id and version match `plugin.toml`, tests the
SDK and the plugin, builds Linux amd64 and arm64 packages, and uploads them to the GitHub Release of the
same name with a `<id>-<version>-SHA256SUMS` checksum list. The notes are that version's section of
`<id>/CHANGELOG.md`, followed by `requires` and `api`. No plugin release is marked Latest. An existing tag
can be built again from Actions → release-plugins → Run workflow by giving `tag`; a manual run uses the
workflow on the default branch but always checks out the source at the tag. An existing release keeps its
notes, and a rerun replaces only assets of the same name.
