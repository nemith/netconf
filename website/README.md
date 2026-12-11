# Documentation site

Docusaurus 3 documentation for `nemith.io/netconf`, published at
<https://nemith.github.io/netconf/>. Use Node.js 20 or newer.

```sh
cd website
npm ci
npm start
```

Open the local URL printed by Docusaurus, under `/netconf/`. For a production
preview, run `npm run build` followed by `npm run serve`.

## GitHub Pages

The Documentation workflow builds the site and checks links on pull requests.
Changes to `website/` or the workflow on `main` deploy through GitHub Actions.
The dedicated `codex/netconf-docs` branch also deploys so the documentation can
be published while the library changes it describes are still under review.
Once the documentation is merged, remove that branch from the workflow's push
trigger, deploy condition, and the `github-pages` environment's allowed branches.

The repository's Pages source must be **GitHub Actions**. The `github-pages`
environment permits deployments from `main` and `codex/netconf-docs`. Pull
requests build but never deploy. The workflow can also be run manually from
either publishing branch once it exists on the default branch.

The site uses `url: 'https://nemith.github.io'`, `baseUrl: '/netconf/'`, and no
custom domain. The Go module remains `nemith.io/netconf`; its existing import
metadata and pkg.go.dev redirect are served independently by `nemith.io`.

## Moving to nemith.io later

Change the site URL to `https://nemith.io` and serve the build beneath
`/netconf/`. The generated HTML already includes the repository's `go-import`
and `go-source` metadata. Keep the existing vanity-import handler for
`?go-get=1` requests, including package paths such as `/netconf/transport/ssh`
that have no documentation page. See the
[Go module lookup documentation](https://go.dev/ref/mod#vcs-find).
