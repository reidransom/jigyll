# jigyll

Jekyll site for [jigyll.r2ware.app](https://jigyll.r2ware.app)

Run from the checkout:

```sh
mise run docs-build   # build to docs/_site/
mise run docs         # build, watch, and serve locally
mise run docs-deploy  # build, revise CDN assets, and publish with Takeoff
```

## Using pFly

Run `pfly doctor` from the repository root to check the pFly setup, then run
`pfly preview` to edit and preview the site locally. The website files are in
`docs/`; the tasks in the root `mise.toml` run there automatically.

Use a clean checkout dedicated to docs work. `pfly share` and `pfly publish`
save changes across the repository, so unrelated code changes can be included.
For pFly's Dash sign-in and publishing approvals, use the website's Dash HTTPS
Git origin. Before enabling the pFly share/publish workflow, disable the site's
existing push-triggered deployment in Dash so a push alone doesn't publish.
