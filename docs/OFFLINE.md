# Offline browser edition

Shoal Catalog can run as a static website on GitHub Pages or any HTTPS host.
Open it once while connected and wait for **Ready to reopen offline**. You can
then reopen the same URL and manage your catalog without a connection. The
first visit downloads the app and the SQLite WebAssembly engine.

## Local catalog and backups

Create an owner account in the browser with a password of at least eight
characters. The catalog belongs to that browser profile and site address.
Open one tab per catalog. A second tab shows a message while the first holds
the catalog open.

Browser data stays local. The owner password gates the application interface.
The data in browser storage is unencrypted, and software with access to your
profile or scripts on the same origin can read it. GitHub Pages project sites
under the same account can share an origin. Use a dedicated origin for catalogs
that require isolation from other sites you host.

Use **Account & preferences → Archive → Download archive** to keep a backup
outside the browser. Clearing site data, deleting the profile, or browser
storage eviction can remove the catalog. For a move to a different browser,
address, or installation, create an owner account there and import the ZIP.
Import adds copies of collections, items, and media to the signed-in account.
The native service can also restore the ZIP with its operator restore command.

The offline edition buffers files in memory while processing them. It allows
up to 256 MiB per request and 256 MiB of expanded data per archive import.
Actual capacity depends on the browser's storage quota and available memory.
For large catalogs and archives, use the native service.

## Build and test

Use the same Go and Node versions as the native build.

```bash
npm ci --prefix frontend
scripts/build-offline.sh
python3 -m http.server 8080 --bind 127.0.0.1 --directory bin/pages
```

Open [the local offline build](http://127.0.0.1:8080/). The browser allows
service workers on loopback HTTP. Use HTTPS for other hosts. The browser test
uses a repository-style URL, shuts down the static server, disconnects the
browser, and checks reload, writes, full-text search, photo persistence,
exclusive tab access, and archive export and import. It also tests incomplete
deployments, cache repair, and rollback on a browser storage write failure.

```bash
(cd frontend && npx playwright install chromium)
npm run test:offline --prefix frontend
```

The test also supports an installed Chrome via `SHOAL_BROWSER_CHANNEL=chrome`.

## Publish to GitHub Pages

In the repository settings, set the Pages source to **GitHub Actions**. Run the
[Publish offline edition workflow](../.github/workflows/pages.yml) on `main`.
The workflow uploads only the generated `bin/pages` directory. The build
works at a repository subpath or at the root of a custom domain. It has no
separate API endpoint or cross-origin isolation header requirement.

An update downloads and verifies the files for the new release while online.
Close all open tabs for the site and reopen the same URL to let the new version
take over. If app files are missing from the cache, reopen while connected and
wait for **Ready to reopen offline** again. The app cache and catalog storage
are independent, so app updates retain catalog data.

See [GitHub's Pages setup instructions](https://docs.github.com/en/pages/getting-started-with-github-pages/configuring-a-publishing-source-for-your-github-pages-site).
