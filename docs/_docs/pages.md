---
title: Pages
permalink: /docs/pages/
description: Create standalone pages in HTML or Markdown and choose their web addresses.
---

Use a page for standalone content, such as your homepage or contact details.
To create one, add an HTML file to your site folder. Name it `index.html` for
the homepage. For other pages, the filename determines the default address.

You can also write pages in Markdown. For example, save this as `about.md`
in your site folder to publish an About page at `/about.html`. The two `---`
lines mark the [front matter](/docs/front-matter/) Jigyll needs to turn
Markdown into HTML.

```markdown
---
---
# About us

We grow herbs and vegetables in a shared neighborhood garden.
```

Group related pages in a folder to give them a shared URL prefix:

| Page file | Default address |
| --- | --- |
| `garden/index.html` | `/garden/` |
| `garden/visit.md` | `/garden/visit.html` |

## Choose a page address

To publish `garden/visit.md` at `/visit/` without moving the file, set a
[permalink](/docs/permalinks/) in its front matter:

```yaml
---
permalink: /visit/
---
```

## Excerpts for pages

Jigyll uses the first paragraph of a page as its default excerpt. If your
layout displays excerpts, write that paragraph as a short introduction.
