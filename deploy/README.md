# Custom short codes

Backend POST /url accepts optional `shortKey` (3–32 ASCII letters/digits/underscore/hyphen). Omit it to generate a code. Codes are case-sensitive; reserved names are rejected; deleted codes stay reserved. A database unique index handles concurrent requests; duplicates return HTTP 409 with a Chinese error message. Codes are immutable after creation to preserve shared links.

Set `SHORT_BASE_URL=https://s.example.com` on the backend. Create/list/detail responses include `shortUrl`. The UI displays a full link and offers clipboard copying. Portal V1 also supports custom codes. OpenAPI remains disabled.

Jump queries the indexed code directly rather than serving URL/negative cache entries. Updates, expiration, freeze/unfreeze and deletion take effect on the next request. This adds one indexed database query per redirect; benchmark before high-volume deployment.

## Existing database migration

1. Back up the database and stop backend/other writers.
2. Run `python3 deploy/migrate_short_codes.py short_link` on this Docker host. It adds the code column with ASCII binary collation, backfills the exact original Base62 values (including deleted rows), checks duplicates, and adds a unique index. The script is restartable and preserves rows.
3. Start the new backend/jump image together with SHORT_BASE_URL configured.
4. Verify legacy links and new codes. Retain the pre-upgrade backup and old image.

Do not simply roll back to the old writer after custom links exist: old versions cannot serve custom codes and omit the new mandatory column. Keep the new schema/application or plan a maintenance-window restore, accounting for links created after the backup.

## Build and checks

`docker build -f Dockerfile.deploy -t durl-local:portal-v1 .` builds the frontend and all three Go services. No credentials are included in the image.

Unit tests: `go test ./app/share/tool`.
Integration tests: `python3 deploy/test_short_codes.py` against a disposable database, backend localhost:28083 and jump localhost:28082 (with SHORT_BASE_URL=https://s.jokertest.eu.cc). Tests create records and must not be pointed at production.

Browser acceptance: install Playwright in a test environment and run `node deploy/browser-check.cjs` with the isolated services running. It verifies creation, full-link rendering, actual clipboard content and duplicate error feedback. Use a fresh staging database when repeating the tests.

## Portal V1

After backing up and completing the legacy migration, run portal.sql once in the application database. Deploy the compose and Nginx examples with your own hostnames and credentials. Keep the management listener on a trusted private network behind the authenticated proxy, which must replace X-Admin with the authenticated username. Use HTTPS for the session cookie and set both origin environment variables without trailing slashes.

Open /members/ on the admin host to generate one-time invites, export codes immediately, manage users, inspect balances and set the purchase URL or contact instructions. Each account has one active session. The public root and /app/ serve the workbench. Trial creation is available for 14 days after signup; each trial link lasts 7 days after creation. Permanent balances never substitute for one another.

For integration checks use isolated MySQL with an empty migrated schema and the four loopback ports 28082–28085 for jump, backend, portal and management. Run python3 deploy/test_portal.py and node deploy/portal-browser.cjs with Playwright. test_portal_edges.py includes the API tests and requires a disposable sl-v1-testdb container with a test-only /tmp/db.cnf. It deliberately interrupts sequence allocation during a rollback test. Never run these tests against production.

To suspend new activity remove the Portal and members routes and reload Nginx. Keep the migrated database and V1 Jump running to preserve disabled-link behavior. Retain the quota ledger and new records.

## Trial extension and permanent conversion

Apply `deploy/trial_7d.sql` after backing up and stopping Portal writes. It extends only exact former default deadlines from the original signup/creation time; consumed quotas, deleted links, custom expiration overrides and permanent links are preserved. Re-running is safe. Older clients sending `trial_3d` are accepted as an alias for the new 7-day trial.

`POST /app/api/links/{id}/permanent` accepts an empty JSON object. The server derives random/custom quota from the stored link type, checks ownership and freeze/deletion, and atomically debits one unit, clears expiry and records an `upgrade` ledger entry. Expired trials may convert; disabled links remain disabled. Retries on the same converted link succeed without further debit. `quota_type=trial` preserves the creation source; expiry zero identifies conversion. No new schema columns are needed.

Run `python3 deploy/test_trial_upgrade.py` against disposable services (includes the existing API/expiry tests) and `node deploy/portal-browser.cjs` for browser coverage.
