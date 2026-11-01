# Agent guidance

## Keep the LAN site current

The owner uses the existing Shoal Catalog LAN development site. After changes
that affect the running application, refresh that site as part of the task;
do not leave the owner to build or restart it. Preserve its existing HTTPS
route, service configuration, upload limit, environment, database, and media.
Do not create a new public route or treat this development site as production.

On the managed VM, discover the current URL and service with
`basaltwater-web forward list --json` and the user service manager. Confirm
that the service belongs to this checkout before restarting it. The existing
`shoal-catalog-dev.service` runs `scripts/preview.sh` and the compiled
`bin/shoal-catalog` against the private development data directory. For a
backend or frontend change, build the matching frontend and backend, then
restart the verified service, for example:

```sh
npm run build --prefix frontend
go build -o bin/shoal-catalog.next ./cmd/server
mv bin/shoal-catalog.next bin/shoal-catalog
systemctl --user restart shoal-catalog-dev.service
```

Preserve data through upgrades. Before starting a binary that migrates an
existing database, make a private, consistent SQLite backup. Check that the
service remains active, run `basaltwater-web doctor shoal-catalog`, and verify
that a changed resource or behavior is served through HTTPS; readiness alone
is not a freshness check. Investigate and report any failure, and leave the
working site running. Follow the managed gateway skill when it is available.

Include a clickable link to the currently discovered LAN site regularly in
user-facing updates when reporting application changes, testing, or site
status. Discover the URL rather than relying on a recorded IP address; do not
put credentials, bootstrap tokens, or private inventory data in messages or
repository files.
