---
title: Themes
permalink: /docs/themes/
description: Use a local theme, a pinned GitHub commit or an HTTPS release with shared browser assets.
---

Themes package layouts, includes, and stylesheets in a way that can be
overridden by your site's content. A theme contributes its `_layouts`,
`_includes`, `_sass`, and `assets` directories to your site's build.

Choose one theme setting in `_config.yml`.

- `theme` selects a local `_theme/<name>` directory or a Bundler theme.
- `remote_theme` selects a pinned GitHub commit or a
  [hosted theme release](#hosted-theme-releases).

Do not configure both keys. A build with both fails with:

```text
_config.yml cannot specify both theme and remote_theme
```

## Local themes

Activate a local or Bundler theme with the `theme` key in `_config.yml`:

```yaml
theme: minima
```

> **Differs from Jekyll.** There is no gem installation step. Jigyll resolves
> `theme` in two ways, in order:
>
> 1. **A local `_theme` folder** — if `<source>/_theme/<theme-name>/` exists,
>    it is used. This is the Jigyll-native way to vendor a theme: copy (or
>    submodule) the theme's files there.
>
> 2. **Bundler fallback** — otherwise, if `bundle` is on your `PATH`, Jigyll
>    runs `bundle show <theme-name>` and uses the gem's directory. This lets an
>    existing Jekyll project with a `Gemfile` keep working, but it requires a
>    Ruby toolchain.
>
> If neither works, the build fails with an error.

### Installing a local theme

For example, install Minima as a local theme:

```sh
mkdir -p _theme
git clone https://github.com/jekyll/minima.git _theme/minima
```

Then set `theme: minima` in your site's `_config.yml`.

### Scaffolding from a repository reference

Install and select a theme from a tagged release without Git:

```sh
jigyll new my-docs --theme owner/docifly@v1.2.3
jigyll new my-docs --theme https://github.com/owner/docifly@v1.2.3
```

These owner/repository/tag values illustrate syntax, not available releases.
`owner/repository@version` defaults to GitHub. Use an exact release tag such
as `v1.2.3`, or `latest` for the latest published release.

You can also use a full 40-character hexadecimal commit SHA:

```sh
jigyll new my-docs --theme owner/docifly@FULL_COMMIT_SHA
```

Replace `FULL_COMMIT_SHA` with the full hexadecimal commit.

Jigyll resolves a commit, downloads its `.tar.gz` source archive internally,
and installs `_theme/<repository-name>/`, without a version/SHA wrapper or
Git metadata. It writes `theme: <repository-name>` to the new configuration.
The theme must supply a regular `_layouts/default.html`; the scaffold does
not override it. No separate name, checksum, or arbitrary archive URL is
required or accepted. See [Start a new site](/docs/new/) for destination
safety and archive requirements.

The adjacent `_theme/<repository-name>.source.json` records the source,
repository URL, resolved tag when applicable, resolved commit, archive URL,
and observed SHA-256. Tags and `latest` are mutable. Reinstall the recorded
source revision in a new destination with
`owner/repository@FULL_COMMIT_SHA`. The digest records the downloaded bytes;
it does not verify the publisher or provide an independently trusted checksum.
Future archives of the same commit may differ byte for byte.

Installed themes use the ordinary local `theme` lookup above, not the
`remote_theme` cache. Builds need neither Git nor a network connection.
Precompiled assets also avoid Node, npm, and Sass; themes requiring Sass
compilation still need their compiler.

### Scaffolding from a Git URL

The existing Git URL installer is separate:

```sh
jigyll new my-site --theme GIT_URL
```

It clones into `_theme/<theme-name>/` and selects `theme: <theme-name>`.
The URL must resolve to a safe theme directory name and the repository must
provide `_layouts/default.html`. Git is required for this legacy installer
only, not for builds consuming an installed local theme.

## GitHub theme releases

Install a tagged release when creating a site:

```sh
jigyll new my-docs --theme owner/docifly@v1.2.3
```

Replace `owner/docifly` and `v1.2.3` with the theme repository and release
tag. Jigyll installs the release in `_theme/docifly/` and sets
`theme: docifly` in `_config.yml`. Builds then use those local files without
a network connection. You can also replace the tag with a full
40-character hexadecimal commit SHA.

### SHA-pinned remote themes

Alternatively, configure `remote_theme` with an immutable GitHub commit:

```yaml
remote_theme: just-the-docs/just-the-docs@394d6c0ec33852f8e593145d21344a955e908acb
```

For GitHub, use `owner/repository@<40-character-hex-SHA>`. Jigyll requires a
full commit SHA and downloads the archive from `https://codeload.github.com`.
Branches, tags and shortened SHAs are unsupported in this setting.

The first build downloads and validates the archive, so it requires network
access. Validated themes are cached at
`<user-cache-dir>/jigyll/themes/<sha256-normalized-spec>/` (`$XDG_CACHE_HOME`
on Linux). Subsequent builds use that immutable cache entry without Git,
submodule checkout, or another download.

## Hosted theme releases

A homepage and documentation site can share one set of templates and
browser assets. Set `remote_theme` in each site's `_config.yml` to the
publisher's release directory, then run `jigyll build`.

```yaml
remote_theme: https://cdn.example.org/releases/Spring/
```

Jigyll downloads `theme.tar.gz` from that directory and reads the layouts,
includes, Sass partials and local assets inside it. The browser loads the
files listed in `theme.json` directly from the release directory. Only use
a publisher you trust to provide templates and scripts for your site.

The URL must use HTTPS and have a host. Leave out credentials, query strings
and fragments. The trailing slash is optional. Archive redirects must stay
on the same HTTPS host and effective port. The original directory still
determines the asset URLs.

### Upgrade or roll back

Change `remote_theme` to another release directory and rebuild. To roll back,
restore the previous URL and rebuild. **Restart `jigyll serve`** after changing
the release or adding or removing an asset override. Page edits still reload
with the templates and asset routing selected at startup.

Jigyll keys its theme cache by the full directory URL with a trailing slash.
Path case matters. `Spring` and `spring` are separate releases. A valid cache
entry lets other sites on the same machine reuse the archive's contents and
lets you build offline. Browsers still need access to the hosted files.

### Override a hosted asset

Keep using the existing URL filters in layouts and includes.

{% raw %}
```liquid
{{ '/assets/docside.css' | relative_url }}
{{ '/assets/docside.css' | absolute_url }}
```
{% endraw %}

If the manifest lists `assets/docside.css`, both expressions produce
`https://cdn.example.org/releases/Spring/assets/docside.css`. Jigyll skips
that file when writing `_site`.

To replace the stylesheet, supply `assets/docside.css` or compile
`assets/docside.scss` with front matter. The site's published path wins.
For a site with `url: https://example.org` and `baseurl: /cli`, the two
expressions now produce `/cli/assets/docside.css` and
`https://example.org/cli/assets/docside.css`.

Only exact matches use the release URL. An ordinary page such as `/usage/`
still becomes `/cli/usage/` with `relative_url`. Both filters preserve query
strings and fragments on hosted links. An archive-local SVG sprite can use
`/cli/assets/icons.svg#icon` so the browser can load it from the site's origin.

### Package a release

Use `jigyll theme pack` to build a deterministic hosted release from a theme
source directory containing `_layouts`, `_includes`, `_sass`, and `assets`:

```sh
jigyll theme pack path/to/theme releases/Spring \
  --local-asset assets/icons.svg \
  --checksums releases/Spring.sha256
```

`jigyll theme pack` writes `theme.tar.gz` (with a `theme/` root, `theme.json`,
layouts, includes, Sass, and any `--local-asset` files) alongside the remaining
hosted `assets/` files, and writes sorted SHA-256 digests when `--checksums` is
set. It rejects hidden files, symlinks, non-regular files, missing
`_layouts/default.html`, and existing destination directories.

You can also assemble the same layout manually:

{% raw %}
```sh
release=releases/Spring
mkdir -p theme/_layouts theme/_includes theme/assets "$release/assets"
cat > theme/theme.json <<'JSON'
{"assets":["assets/docside.css"]}
JSON
cat > theme/_includes/head.html <<'HTML'
<link rel="stylesheet" href="{{ '/assets/docside.css' | relative_url }}">
HTML
cat > theme/_layouts/default.html <<'HTML'
<!doctype html>
<head>{% include head.html %}</head>
<body>Spring {{ content }}</body>
HTML
printf '%s\n' '<svg xmlns="http://www.w3.org/2000/svg"><symbol id="icon"/></svg>' > theme/assets/icons.svg
printf '%s\n' 'body { color: navy }' > "$release/assets/docside.css"
tar -czf "$release/theme.tar.gz" theme
```
{% endraw %}

Publish the contents of `releases/Spring/` together.

```text
Spring/
├── theme.tar.gz
│   └── theme/
│       ├── theme.json
│       ├── _layouts/default.html
│       ├── _includes/head.html
│       └── assets/icons.svg
└── assets/docside.css
```

Use one enclosing directory in the archive. Include a regular
`_layouts/default.html` and a `theme.json` object. Its required `assets`
array lists release-relative file paths under `assets/`. The `version`
field is optional and Jigyll ignores extra fields. Use plain file paths
without leading slashes, traversal, query strings or fragments. Jigyll
rejects a release that also ships a listed file inside the archive.

Give each release a new directory. A date, commit hash or custom name works.
Replacing a published directory can leave cached templates pointing to
incompatible new files. Verify the files before publishing. Jigyll checks
the archive and manifest locally and makes no requests for listed assets.

### Load fonts and palette data

Keep fonts in the locations referenced by the hosted stylesheet. For example,
`url(fonts/inter.woff2)` in `assets/docside.css` resolves under `assets/fonts/`.
A relative `fetch()` in a browser window uses the page's base URL. In a
JavaScript module, resolve palette data against the hosted module instead.

```js
const palette = new URL('themes/index.json', import.meta.url)
const response = await fetch(palette)
```

For a classic script, capture `document.currentScript.src` while the script
executes and use it as the base URL. Configure the host to send an
`Access-Control-Allow-Origin` response header for fonts and palette JSON
that permits each site's origin. Public files fetched without credentials
can use `Access-Control-Allow-Origin: *`.

## What a theme provides

Jigyll reads these directories from the theme, with your site's own files
always taking precedence:

- `_layouts` — a page's `layout` is looked up in your site's `_layouts`
  first, then the theme's.
- `_includes` — `{% raw %}{% include %}{% endraw %}` searches your site's
  `_includes` first, then the theme's.
- `_sass` — the theme's partials are on the Sass load path; a same-named
  partial in your site's `_sass` wins.
- `assets` — theme assets are output unless your site has a file at the
  same path.

> **Differs from Jekyll.** A theme's `_data` directory (Jekyll 4.3+) and a
> theme-bundled `_config.yml` (Jekyll 4.0+) are ignored, the theme's
> gemspec `runtime_dependencies` are not auto-loaded as plugins (list the
> [emulated plugins](/docs/plugins/) you need explicitly), and there are no
> `theme.*` Liquid variables.

## Overriding theme defaults

To replace layouts or includes in your theme, make a copy in your
`_layouts` or `_includes` directory of the specific file you wish to
modify, or create the file from scratch giving it the same name as the file
you wish to override.

For example, if your selected theme has a `page` layout, you can override
the theme's layout by creating your own `page` layout in the `_layouts`
directory (that is, `_layouts/page.html`).

To modify a stylesheet, also copy the theme's main Sass file into the
`_sass` directory in your site's source. Your theme's styles can be
included in your stylesheet using the `@import` directive:

{% raw %}
```css
@import "theme-partial";
```
{% endraw %}

## Creating themes

Jekyll's `jekyll new-theme` scaffolding and RubyGems publishing workflow
don't apply to Jigyll. A Jigyll theme is just a directory with `_layouts`,
`_includes`, `_sass`, and `assets` folders — anything that follows that
shape (including any existing Jekyll theme's source) can be dropped into
`_theme/<name>/` and used directly.
