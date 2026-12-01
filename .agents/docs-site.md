# Documentation site

## Local development

Check `servd status` for the site being live-reloaded and served on the fly.

Use `servd which jigyll` to see detailed info including path and command.

Run `just build` from `docs/`, or `just docs-build` from the repository root.
Both build the site with Jigyll compiled from this checkout.

## Production deployments

From `docs/` on `main`, run `just deploy`. It rebuilds `_site/`, revises the
assets with cdnware, then publishes with Takeoff. Both tools use
`docs/project.toml`. Takeoff reads `DASH_API_TOKEN` or your local Dash
credentials. Run `just prepare` to build and revise without publishing.

Dash's Git-triggered deployment is configured outside this repository. Do not
push to `origin main` to trigger a deploy; pause for manual review.

## Copy writing

Lead with a specific fact, action, or outcome; name the actor and avoid claims 
that could apply to any product, service, or business.

Use plain, active language and short sentences; choose concrete details, examples, 
numbers, or mechanisms over jargon, hype, and filler.

Write like a person with a point of view: vary sentence rhythm, acknowledge real 
tradeoffs, and say what you actually think instead of sounding neutral or promotional.
