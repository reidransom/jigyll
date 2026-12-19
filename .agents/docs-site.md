# Documentation site

## Local development

Check `servd status` for the site being live-reloaded and served on the fly.

Use `servd which jigyll` to see detailed info including path and command.

Run `mise run docs-build` to build the site with Jigyll compiled from this checkout.

## Sharing and publishing with pFly

Before enabling sharing or publishing, verify Dash and its schema, Walgit,
`takeoffd`, `git-credential-r2ware`, pFly, Takeoff, mise, Go, Jigyll, Dart
Sass and cdnware work together. Require evidence that independent
push-triggered deployments are disabled for this site, including external
Dash webhooks and CI. Any enabled or unverified trigger blocks enablement.

Use a dedicated website checkout with `https://r2ware.dev/git/jigyll.git` as
both fetch and push URLs for `origin`. Run `pfly doctor`, `pfly preview` and
`pfly status` from the root. The tasks run in `docs/`. Signed-out status
keeps local information and warns about unavailable remote data.

After enablement, check for unrelated edits before using `pfly share` for
the working branch or `pfly publish` for the reviewed live update. Both
commands save unignored changes across the checkout. If the result is
uncertain, check `pfly status --upload <uuid>` with the original upload ID
before retrying. See the [site guide](../docs/README.md).

## Copy writing

Lead with a specific fact, action, or outcome; name the actor and avoid claims 
that could apply to any product, service, or business.

Use plain, active language and short sentences; choose concrete details, examples, 
numbers, or mechanisms over jargon, hype, and filler.

Write like a person with a point of view: vary sentence rhythm, acknowledge real 
tradeoffs, and say what you actually think instead of sounding neutral or promotional.
