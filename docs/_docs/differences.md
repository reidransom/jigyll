---
title: Differences from Jekyll
permalink: /docs/differences/
description: Where Jigyll's behavior diverges from Ruby Jekyll.
---

Jigyll ships as a single binary. You can [install Jigyll]({{ '/docs/installation/' | relative_url }}) without Ruby or Bundler, even when you’re building an existing Jekyll site.

The preview workflow differs, too: `jigyll serve` renders your site in memory. Use `jigyll build` when you need the generated files on disk.

As you browse the docs, look for badges beside topics in the sidebar. A callout at the top of each marked page explains what works differently from Jekyll. For GitHub Pages plugins, see the [plugin compatibility baseline]({{ '/docs/compatibility-roadmap/' | relative_url }}#current-plugin-baseline).

{% include compat_legend.html %}
