# Custom short codes

Backend POST /url accepts optional `shortKey` (3–32 ASCII letters/digits/underscore/hyphen). Omit it to generate a code. Codes are case-sensitive; reserved names are rejected; deleted codes stay reserved. A database unique index handles concurrent requests; duplicates return HTTP 409 with a Chinese error message. Codes are immutable after creation to preserve shared links.

Set `SHORT_BASE_URL=https://s.example.com` on the backend. Create/list/detail responses include `shortUrl`. The UI displays a full link and offers clipboard copying. This release targets the backend and jump modules; portal/openapi are not deployed and do not expose the custom-code feature.

Jump queries the indexed code directly rather than serving URL/negative cache entries. Updates, expiration, freeze/unfreeze and deletion take effect on the next request. This adds one indexed database query per redirect; benchmark before high-volume deployment.

## Existing database migration

1. Back up the database and stop backend/other writers.
2. Run `python3 deploy/migrate_short_codes.py short_link` on this Docker host. It adds the code column with ASCII binary collation, backfills the exact original Base62 values (including deleted rows), checks duplicates, and adds a unique index. The script is restartable and preserves rows.
3. Start the new backend/jump image together with SHORT_BASE_URL configured.
4. Verify legacy links and new codes. Retain the pre-upgrade backup and old image.

Do not simply roll back to the old writer after custom links exist: old versions cannot serve custom codes and omit the new mandatory column. Keep the new schema/application or plan a maintenance-window restore, accounting for links created after the backup.

## Build and checks

`docker build -f Dockerfile.deploy -t short-link:custom .` builds frontend and both Go services. No credentials are included in the image.

Unit tests: `go test ./app/share/tool`.
Integration tests: `python3 deploy/test_short_codes.py` against a disposable database, backend localhost:28083 and jump localhost:28082 (with SHORT_BASE_URL=https://s.jokertest.eu.cc). Tests create records and must not be pointed at production.

Browser acceptance: install Playwright in a test environment and run `node deploy/browser-check.cjs` with the isolated services running. It verifies creation, full-link rendering, actual clipboard content and duplicate error feedback. Use a fresh staging database when repeating the tests.
