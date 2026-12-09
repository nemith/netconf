# Documentation site

Docusaurus 3 documentation for `nemith.io/netconf`. Use Node.js 20 or newer.

```sh
cd website
npm ci
npm start
```

Open the local URL printed by Docusaurus, under `/netconf/`. For a production
preview, run `npm run build` followed by `npm run serve`.

## Hosting at nemith.io/netconf

The production configuration uses `url: 'https://nemith.io'` and
`baseUrl: '/netconf/'`. Upload the contents of `build/` beneath the host's
`/netconf/` path. Serve directory index files and redirect `/netconf` to
`/netconf/`, preserving query strings. This repository's CI builds and uploads
the static artifact; it does not change the domain's hosting or DNS.

The generated HTML includes the existing `go-import` and `go-source` metadata
pointing to `github.com/nemith/netconf`. Keep those tags in the initial HTML so
`go get nemith.io/netconf` can discover the repository without JavaScript.

The current host responds to `/netconf?go-get=1` with import metadata and redirects
browsers to pkg.go.dev. When deploying, replace the browser redirect with the
documentation. Preserve metadata responses for **every** `/netconf/...?...go-get=1`
package lookup, including paths such as `/netconf/transport/ssh` that have no
documentation page. The existing vanity-import handler can continue to handle
those requests ahead of the static-site route. It should return:

```html
<meta name="go-import" content="nemith.io/netconf git https://github.com/nemith/netconf">
```

Verify `/netconf?go-get=1`, `/netconf/rpc?go-get=1`, and
`/netconf/transport/ssh?go-get=1` on the deployed host before switching traffic.
Do not rely on a client-side redirect for Go module discovery. See the
[Go module lookup documentation](https://go.dev/ref/mod#vcs-find).
