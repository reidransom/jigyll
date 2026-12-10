---
title: Upgrading
permalink: /docs/upgrading/
description: How to upgrade the Jigyll binary.
---

Jigyll is a single binary versioned with semver tags — there is no Bundler,
no `Gemfile.lock`, and no `gem update`. Upgrade through whatever channel you
[installed](/docs/installation/) with:

```bash
# Homebrew cask
brew upgrade --cask reidransom/tap/jigyll

# Scoop
scoop update jigyll

# Docker
docker pull docker.io/reidransom/jigyll

# Install script — re-run it
curl -fsSL https://raw.githubusercontent.com/reidransom/jigyll/main/install.sh | bash

# From source
go install github.com/reidransom/jigyll@latest
```

If you still have the old Homebrew formula and Homebrew does not migrate it
automatically, switch to the cask:

```bash
brew uninstall --formula jigyll
brew install --cask reidransom/tap/jigyll
```

Check what you're running with:

```bash
jigyll version
```

Find release notes on [GitHub Releases](https://github.com/reidransom/jigyll/releases).

## Upgrading from Jekyll

Migrating a site *from Ruby Jekyll to Jigyll* usually means deleting the
`Gemfile`, moving the plugin list into `_config.yml` under `plugins:`, and
checking the [differences page](/docs/differences/) for anything your site
relies on. Jekyll's own major-version upgrade guides (0→2, 2→3, 3→4) don't
apply here.
