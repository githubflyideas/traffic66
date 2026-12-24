# traffic66 HTTP API: what stays the same

This page is the promise behind the `API-Version` header, and the list of
routes at its end. Each route's parameters, request body and answer are in
`GET /api/openapi.json` on every installation. Both the list here and that
file are held equal to the routes the server registers by tests, so the list
is complete and `openapi.json` is the reference for the details; this page is
the rule.

## Version

- Every answer under `/api` carries `API-Version: 1`.
- The current version also answers under `/api/v1/…`, the same as `/api/…`.
  A program that writes `/api/v1/` keeps working if a later version is added
  next to it.
- The program's own version (`/api/status`, the footer) is not the API's
  version. A release of traffic66 does not change the API version unless
  something below is broken on purpose.

## What is not changed inside version 1

- A route is not removed or renamed, and its method does not change.
- A field in an answer is not removed or renamed, and its meaning and unit
  do not change (bytes stay bytes, `bps` stays bits per second, times in
  `*_at` and `from`/`to` stay milliseconds since 1970).
- A query parameter that is accepted is not dropped.
- A list in an answer is a JSON array; an empty list is `[]`, never
  `null`.
- An error keeps its `code`. The `error` sentence is for a person and may be
  reworded; read `code`. The explicit `/api/v1/` prefix uses the original error
  codes. Unversioned routes use the 2.31.0 names listed in `CHANGELOG.md`.
- A feature that needs a registration answers `403` with the code
  `not_registered` and the name of the feature, as it does now. A page that
  is free today is not made paid in version 1.

## What may change in version 1

- New routes, new fields in an answer, new optional parameters and new error
  codes. A program should ignore fields it does not know and treat an
  unknown `code` like any other error.
- The order of keys in an answer, and the order of rows where a route does
  not name one.
- Limits that protect the program (the widest window of a query, how many
  rows a list may hold, rate limits). They are answered with their own
  codes (`bad_range`, `rate_limited`), and the limit of a route is in
  `/api/openapi.json`.

## Errors

Every error is one JSON shape: `{"error": "a sentence", "code": "a_code"}`,
and some carry more fields (for example `feature`, `limit`, `kind`). For a
request that was wrong, the sentence says what was wrong. The status says
whose problem it is:

| Status | Meaning | Codes (examples) |
|---|---|---|
| 400 | the request is wrong: a missing or malformed parameter or body | `bad_request`, `bad_range`, `bad_ip`, `bad_filename`, `bad_ssl`, `billing_refused` |
| 401 | not signed in, or the token is invalid or expired | `not_signed_in`, `bad_credentials`, `token_invalid`, `token_expired` |
| 403 | signed in, but not allowed | `token_scope`, `not_admin`, `session_required`, `not_registered`, `readonly_scope`, `cross_origin`, `change_password` |
| 404 | no such route or object | `not_found`, `user_not_found`, `token_not_found`, `product_not_found` |
| 405 | wrong method; the `Allow` header names the right ones | `method_not_allowed` |
| 409 | the feature is not available on this installation | `unavailable` |
| 413 | the body or upload is over its size limit | `too_big`, `file_limit`, `too_many_files` |
| 429 | too many attempts | `too_many_logins`, `rate_limited`, `trial_busy` |
| 500 | the server failed; the reason is in its log, not in the answer | `internal`, `file_error`, `ssl_unavailable`, `bad_statement` |
| 502 | a service the request depends on failed (a download, a mail server, a webhook) | `upstream`, `send_failed` |
| 503 | the database could not answer, or sign-in is busy | `database` (with `kind`), `storage_unhealthy`, `login_busy` |

On explicit `/api/v1/` routes the renamed codes keep their original
names (`login` for `not_signed_in`, `no_user` for `user_not_found`, and
so on; the full table is in `CHANGELOG.md` under 2.31.0). Unversioned
routes use the new names shown above.

Paths outside the API (the web UI's files) answer a wrong method with `405`
and an unknown path with `404` in the same shape.

## Signing in

A program uses a token of the scope it needs (`read` may only look, `write`
may do everything the account can), made by an administrator in the
settings, through `POST /api/tokens` or with `traffic66 gen-token`, sent as
`Authorization: Bearer …` (the scheme name in any case). Only a token's hash
is kept. A token may carry an expiry (`expires_at` or `expires_in_days` when
it is made, `-days` on the command line); after it, the token is refused with
`401 token_expired`. Tokens are listed, made and revoked from a signed-in
session only: a token of either scope gets `403 session_required` there, so
a leaked token cannot make copies of itself. A browser session is not meant
for programs.

## When something has to break

A change that breaks a rule above is a new API version, `2`, announced in
`CHANGELOG.md` in the release before it appears. Version 1 keeps answering
next to it for at least a year.

## Not part of the API

The pages of the web UI, the terminal UI, the files in the data directory and
the log lines. They change with the program. The files of monthly statements
(`statements/YYYY-MM/*.json`) are the exception to the last point: their
`format` field names their layout, and a new layout gets a new number.

## Billing resolution

Billing detail reports `archive_step` in seconds when it reads address-pair
summaries. The value is 900 for new archives, 300 for older five-minute
data and 3600 for legacy hourly data. Mixed windows use the coarsest step.
`partial_archive: true` indicates that a window cuts a bucket. The displayed
volume includes buckets starting in the requested half-open interval and
may be high or low. The overview and exports mark such windows incomplete.

`p95_step` describes the displayed percentile. Only five-minute samples can
price a 95th-percentile contract. If pricing is unavailable, billing detail
returns `charge_unavailable: true` and omits `charge`. A missing amount is
not zero. A monthly freeze skips incomplete objects, keeps valid statements
and returns `400 billing_refused` with the affected names.

## Routes

Every route under `/api/` also answers under `/api/v1/…`. "No sign-in" marks the routes
that need none; every other route needs a session, HTTP Basic credentials or
an API token, and a `read` token may only `GET`.

<!-- routes: made from the route table; TRAFFIC66_UPDATE_API_MD=1 go test ./internal/api -run TestAPIMarkdown rewrites it -->

### The API

| Method | Path | What it does |
|---|---|---|
| POST | `/api/login` | sign in; sets the session cookie (no sign-in) |
| POST | `/api/logout` | sign out; clears the session cookie (no sign-in) |
| GET | `/api/loginhint` | what the sign-in page shows: whether the default password is still in use (no sign-in) |
| GET | `/api/status` | the installation's state: version, collectors, storage, licence |
| GET | `/metrics` | Prometheus metrics |
| GET | `/api/manual` | the user manual as Markdown |
| GET | `/api/manual/images/{name}` | an image of the manual |
| GET | `/api/me` | the signed-in user |
| POST | `/api/password` | change the signed-in user's password |
| GET | `/api/users` | the accounts |
| POST | `/api/users` | add an account, or reset its password (administrator) |
| DELETE | `/api/users` | delete an account (administrator); its sessions and tokens end |
| GET | `/api/tokens` | the API tokens, never their secrets (administrator, signed-in session only) |
| POST | `/api/tokens` | make an API token; the secret is shown this once (administrator, signed-in session only) |
| DELETE | `/api/tokens` | revoke an API token (administrator, signed-in session only) |
| GET | `/api/openapi.json` | this document (no sign-in) |
| GET | `/api/overview` | totals, series and top lists for the window, with a comparison |
| GET | `/api/topn` | a ranking of one dimension |
| GET | `/api/sankey` | flow paths: three columns and the traffic between them |
| GET | `/api/series` | a measure over time split by a dimension |
| GET | `/api/records` | flow records, newest first |
| GET | `/api/threats` | traffic with addresses on the threat lists |
| GET | `/api/rings` | two-level split: an inner dimension and an outer one within each value |
| GET | `/api/geolines` | traffic by country pair for the map |
| GET | `/api/report` | a printable report of the window |
| GET | `/api/export/rollups` | hourly interface totals as CSV (up to the summary retention) |
| GET | `/api/ifaces` | the exporters' interfaces with their traffic |
| GET | `/api/recon` | one interface's SNMP counters against its flows (licence) |
| GET | `/api/sources` | the exporters sending to the collectors |
| POST | `/api/sources/block` | ignore an exporter (administrator) |
| DELETE | `/api/sources/block` | stop ignoring an exporter (administrator) |
| POST | `/api/resolve` | reverse DNS names of addresses |
| GET | `/api/inventory` | the inventory file: product lines, pools, groups, limits (licence) |
| POST | `/api/inventory` | replace the inventory file (administrator, licence) |
| POST | `/api/iface` | name an interface (administrator, licence) |
| GET | `/api/racks` | devices by room and rack |
| GET | `/api/threats/lists` | the threat lists |
| POST | `/api/threats/lists` | add or replace a threat list (administrator) |
| POST | `/api/threats/trusted` | replace the trusted addresses (administrator) |
| POST | `/api/threats/retro` | search the kept flows for a threat list's addresses (administrator, licence) |
| GET | `/api/geopolicy` | the countries/regions traffic with is reported |
| POST | `/api/geopolicy` | replace the country/region policy (administrator, licence) |
| DELETE | `/api/threats/lists` | delete a threat list (administrator) |
| POST | `/api/racks/device` | describe a device and its ports (administrator, licence) |
| POST | `/api/racks/iface` | describe one port (administrator, licence) |
| GET | `/api/findings` | attacks and anomalies found (licence) |
| POST | `/api/findings` | mark findings open, done or false (licence) |
| GET | `/api/watches` | the traffic limits and how they stand (licence) |
| POST | `/api/watches/test` | try a traffic limit line against the past days; nothing is saved (licence) |
| GET | `/api/watches/suggest` | propose a ceiling and a floor from how the traffic ran (licence) |
| GET | `/api/notify` | the traffic alert settings (mail password left out), the sending so far and the addresses watched (administrator, licence) |
| POST | `/api/notify` | replace the traffic alert settings; an empty smtp_pass keeps the saved one (administrator, licence) |
| POST | `/api/notify/test` | send a test alert with the saved settings (administrator, licence) |
| GET | `/api/report/mail` | the scheduled report settings and the sending so far (administrator, licence) |
| POST | `/api/report/mail` | replace the scheduled report settings (administrator, licence) |
| POST | `/api/report/mail/send` | send the report of the latest whole period now (administrator, licence) |
| GET | `/api/cleanup` | disk use and what can be deleted |
| POST | `/api/cleanup` | delete flow data older than some days, 0 for all; billing figures stay (administrator) |
| POST | `/api/cleanup/exporter` | delete all data of one exporter (administrator) |
| POST | `/api/cleanup/billing` | delete billing summaries and cost samples older than some days, 0 for all (administrator, signed in) |
| GET | `/api/sandbox` | the imported capture files |
| POST | `/api/sandbox/files` | import a capture file (.pcap, .pcapng) |
| DELETE | `/api/sandbox/files` | remove an imported capture file (administrator) |
| POST | `/api/sandbox/active` | choose the capture file the pages read with ds=sb |
| POST | `/api/license` | install a licence (administrator) |
| POST | `/api/logo` | set the logo (administrator, licence): PNG, SVG, JPEG, WebP or GIF, at most 1 MB |
| DELETE | `/api/logo` | remove the logo (administrator) |
| GET | `/api/ssl` | HTTPS and SSL certificate status (administrator) |
| POST | `/api/ssl` | configure HTTPS and SSL certificate (administrator; automatic ACME certificates need registration) |
| GET | `/api/ssl/cert` | download the active certificate PEM (administrator) |
| GET | `/api/geo` | the address databases in use |
| POST | `/api/geo` | install a MaxMind .mmdb or an IP-to-ASN table, optionally gzipped (administrator) |
| DELETE | `/api/geo` | remove an installed address database (administrator) |
| POST | `/api/geo/dbip` | download the latest DB-IP Lite databases (administrator); 502 upstream if the download fails |
| GET | `/api/billing` | volume and 95th percentile of one object (licence for groups and pricing) |
| GET | `/api/billing/overview` | all billed objects grouped, with a summary |
| GET | `/api/billing/lookup` | find what an address, range or name is billed under |
| GET | `/api/billing/export` | the billing figures as a file |
| GET | `/api/billing/book` | the customers and their contracts (licence) |
| POST | `/api/billing/customers` | add or change a customer (administrator, licence) |
| POST | `/api/billing/contracts` | add or change a contract (administrator, licence) |
| GET | `/api/billing/invoices` | the kept invoices (licence) |
| GET | `/api/billing/invoices/preview` | work out a cycle's invoice without keeping it (licence) |
| GET | `/api/billing/invoice` | one kept invoice (licence) |
| POST | `/api/billing/invoices/freeze` | freeze a cycle's invoice (administrator, licence) |
| POST | `/api/billing/invoices/void` | void a kept invoice (administrator, licence) |
| GET | `/api/billing/verify` | check the kept invoices against their checksums (administrator) |
| GET | `/api/billing/audit` | the book's audit log, newest first (administrator) |
| GET | `/api/cost/book` | suppliers, links and cost contracts (administrator, licence) |
| POST | `/api/cost/suppliers` | add or change a supplier (administrator, licence) |
| POST | `/api/cost/contracts` | add or change a cost contract; its objects are links (administrator, licence) |
| POST | `/api/cost/links` | add or change a link: an interface whose traffic is bought (administrator, licence) |
| DELETE | `/api/cost/links` | remove a link no contract bills (administrator, licence) |
| POST | `/api/cost/recon` | record what a supplier billed for a cycle (administrator, licence) |
| GET | `/api/cost/invoices` | the kept cost statements (administrator, licence) |
| GET | `/api/cost/invoices/preview` | work out a cycle's cost without keeping it (administrator, licence) |
| GET | `/api/cost/invoice` | one kept cost statement (administrator, licence) |
| POST | `/api/cost/invoices/freeze` | freeze a cycle's cost statement (administrator, licence) |
| POST | `/api/cost/invoices/void` | void a kept cost statement (administrator, licence) |
| GET | `/api/cost/verify` | check the kept cost statements (administrator) |
| GET | `/api/cost/audit` | the cost book's audit log (administrator) |
| GET | `/api/cost/margin` | revenue against cost per customer for the cycle containing a day (administrator, licence) |
| GET | `/api/statements` | the frozen monthly statements (licence) |
| GET | `/api/statements/file` | one frozen statement (licence) |
| GET | `/api/statements/verify` | check the frozen statements against their checksums (licence) |
| POST | `/api/statements` | freeze a finished month's statements now (administrator, licence) |
| GET | `/api/readonly` | the read-only customer accounts (administrator) |
| POST | `/api/readonly` | add a read-only account bound to an object (administrator, licence) |
| POST | `/api/readonly/update` | change a read-only account's object or disable it (administrator) |
| POST | `/api/readonly/password` | set a read-only account's password (administrator) |
| DELETE | `/api/readonly` | delete a read-only account (administrator) |

### Outside /api/

| Method | Path | What it does |
|---|---|---|
| GET | `/auto` | one-click sign-in with the one-time token printed for capture files; redirects to the page (no sign-in) |
| GET | `/healthz` | health probe: 200 while storage answers, 503 storage_unhealthy otherwise (no sign-in) |
| GET | `/logo` | the installation's logo image (no sign-in) |
| GET | `/tls.crt` | the self-signed TLS certificate the web UI is served with, for trust stores; 404 over plain HTTP (no sign-in) |
<!-- end of routes -->
