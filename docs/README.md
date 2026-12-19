# Jigyll documentation

Build [jigyll.r2ware.app](https://jigyll.r2ware.app) from the repository root.
The tasks in `mise.toml` run the site commands in `docs/`.

```sh
mise run docs-build   # build to docs/_site/
mise run docs         # build, watch, and serve locally
```

## Before enabling sharing and publishing

Verify compatible versions of Dash and its database schema, Walgit,
`takeoffd`, `git-credential-r2ware`, pFly, Takeoff, mise, Go, Jigyll, Dart
Sass and cdnware together. Record evidence that all independent deployments
on Git push are disabled for this site, including Dash webhooks and CI jobs.
An enabled or unverified trigger blocks enablement. A push alone must never
publish the site.

## Using pFly

Use a dedicated website checkout where both fetch and push URLs for
`origin` are exactly `https://r2ware.dev/git/jigyll.git`. Keep the Forgejo
release checkout separate. Sharing and publishing save **all unignored
changes** across the repository, including Go code outside `docs/`.

From the root, run `pfly doctor` to check the setup and preview, then
`pfly preview` to open Local Preview. Run `pfly status` to check local,
shared and live URLs. While signed out, you can still see local status
with a warning. Use `pfly login` to sign in.

After enablement, use `pfly share` for a Shared Preview of your working
branch. To update the Live Website, run `pfly publish`, review the revision
and live URL, and confirm. Follow the browser prompt if approval is required.

If publication stops without a clear result, run `pfly status --upload <uuid>`
with the original upload ID. Wait for a definite outcome before retrying.
A new one-time approval is required if the previous one was spent.
