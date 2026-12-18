---
title: Command-Line Usage
permalink: /docs/usage/
description: Jigyll's command-line interface.
---

Jigyll's CLI mirrors Jekyll's most-used commands:

```bash
jigyll new ./my-site # create a blank site
jigyll build         # build the site in the current directory into _site
jigyll serve         # serve at http://localhost:4000; reload on changes
jigyll up            # start the preview in the background
jigyll status        # check whether this site's preview is serving
jigyll logs          # follow this site's background preview log
jigyll down          # stop this site's background preview
jigyll clean         # remove the generated _site directory
jigyll help          # list commands
jigyll help build    # help for a specific command
```

## Common flags

These work on both `build` and `serve`:

| Flag | Purpose |
| --- | --- |
| `--source`, `-s` | Source directory (default: current) |
| `--destination`, `-d` | Output directory (default: `./_site`) |
| `--follow-directory-symlinks` | Follow directory symlinks in site sources (off by default; CLI only) |
| `--config` | Comma-separated config files; later files override earlier ones |
| `--drafts`, `-D` | Render posts in `_drafts` |
| `--future` | Render posts with future dates |
| `--unpublished` | Render pages/posts marked `published: false` |
| `--incremental`, `-I` | Rebuild changed files; `jigyll-llms-txt` refreshes the complete generation |
| `--watch`, `-w` | Rebuild on file changes (default: off for `build`, on for `serve`) |
| `--force_polling` | Use a polling file watcher |
| `--quiet`, `-q` / `--verbose`, `-V` | Less / more output |

Flags take precedence over `_config.yml`. Set `JEKYLL_ENV=production` to
build in production mode.

## `build`

Renders the site to the destination directory. `--dry-run` (`-n`) builds
without writing.

## `new`

Creates a minimal, runnable blank site at `PATH`, or installs a theme:

```sh
jigyll new PATH
jigyll new PATH --theme owner/repository@latest
jigyll new PATH --theme https://github.com/owner/repository@v1.2.3
jigyll new PATH --theme GIT_URL
```

Repository/tag examples are syntax placeholders. For GitHub, use either
shorthand or the full repository URL. Archive references accept `latest`
(the latest published release), exact tags, or full commit SHAs, without
Git. Git URLs retain the existing cloning workflow. Both select a local
theme under `_theme/`. See [Start a new site](/docs/new/) for generated files,
provenance, integrity limits, and theme requirements, and
[Themes](/docs/themes/) for using `remote_theme` with a GitHub commit or
an HTTPS release directory.

## `serve`

Builds the site and serves it locally, rebuilding on change.
For [hosted themes](/docs/themes/#hosted-theme-releases), restart the server
after changing the release or adding or removing a local asset override.

| Flag | Purpose |
| --- | --- |
| `--host`, `-H` | Host to bind (default `127.0.0.1`) |
| `--port`, `-P` | Port (default `4000`) |
| `--open-url`, `-o` | Open the site in a browser |

> **Differs from Jekyll.** `serve` renders pages on the fly and does **not**
> write to the filesystem; **live reload is always on**; and watching also
> reloads `_config.yml` and data files. `--baseurl`, `--detach`, and
> `--ssl-*` are not implemented.

With [`jigyll-llms-txt`](/docs/plugins/#builds-and-preview-refreshes) enabled,
watch mode prepares a fresh index and Markdown companions before replacing the
served generation. Invalid updates leave the previous exports available; a
successful refresh updates canonical links and removes obsolete routes.
`build --watch` also uses full generations with this plugin, even when
`--incremental` is set. It validates exports before cleaning the destination,
but does not provide filesystem-wide transactional writes. Documentation
exports retain their explicit incremental-mode restriction.

Fetch advertised canonical paths on the loopback origin to inspect exports
locally; for example, `curl http://127.0.0.1:4000/project/llms.txt`. Keep the
configured public `url` and `baseurl` for canonical citations. Localized projects
likewise serve one aggregate index and actual locale companions from a completed
generation; their disk builds use staged project promotion.

## `up`

Starts `serve` in the background with the same flags and waits up to 30 seconds
for the new preview to answer over HTTP. If this site's preview is already
serving at that address, `up` prints its URL and leaves it alone. If another
service occupies the address, `up` fails without stopping it.

```sh
jigyll up -s docs -P 4100
```

For a new launch, `up` prints the URL and the path to its log. Startup errors
also include the log path. Use `serve` instead when you want foreground output
and Ctrl-C to stop the preview.

## `logs`

Prints the active background launch's log from the beginning, then follows
new output. Use the same `--source`, `--config`, `--host`, and `--port` as `up`:

```sh
jigyll logs -s docs -P 4100
```

Ctrl-C stops following without stopping the preview. `logs` keeps following
the same file until detached; rerun it after a restart to follow the new
launch. If no managed preview is running, it exits nonzero. For a failed
launch, use the log path printed by `up`.

## `down`

Gracefully stops the background preview started by `up`. Pass the same
`--source`, `--config`, `--host`, and `--port` as you did to `up`:

```sh
jigyll down -s docs -P 4100
```

If no managed preview is running, `down` succeeds without changing anything.
It leaves foreground `serve` sessions and other listeners alone. If the
managed preview doesn't confirm shutdown before the deadline, `down` exits
nonzero.

## `status`

Checks whether `jigyll serve` is answering for the selected site. Use the same
`--source`, `--config`, `--host`, and `--port` as `serve`. For example:

```sh
jigyll status -s docs -P 4100
```

Exits successfully if this site's preview answers or nothing is listening.
Exits nonzero if the listener can't be identified as this site's Jigyll or
the probe fails. `status` does not start the server or render any pages.

## Preview commands in scripts

Pass `--json` to `up`, `status`, or `down` to get one JSON object on stdout,
followed by a newline. On failure, stdout is empty; read stderr for the
diagnostic. `--profile` cannot be combined with `--json`.

| Command | Result |
| --- | --- |
| `jigyll up --json` | `url`, `running: true`, and `started` (false when reusing a preview). |
| `jigyll status --json` | `url` and `running`. An idle address returns `running: false` and exits successfully. |
| `jigyll down --json` | `url` and `stopped`. A foreground `serve` stays up and returns `stopped: false` from `down`. |

`up` and `status` also include `log` when the managed preview's log path is
available. Use `status` to check whether the site is serving after `down`.

## Jigyll-only commands

> **Jigyll-only.** These have no Jekyll counterpart:

| Command | Purpose |
| --- | --- |
| `jigyll plugins` | List the plugin names the binary recognizes |
| `jigyll render PATH` | Render one file or URL path to stdout |
| `jigyll routes` | Print the site's permalinks and their source files |
| `jigyll variables [PATH]` | Print the site's (or one document's) Liquid variables |
| `jigyll benchmark` | Rebuild repeatedly for ten seconds, with CPU profiling |
| `jigyll version` | Print the version |

## Not implemented

Jekyll's `new-theme`, `doctor`, and `import` commands don't exist, nor do the
`--lsi` and `--limit-posts` flags.
