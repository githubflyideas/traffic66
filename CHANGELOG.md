# Changes

The release notes on GitHub are taken from this file: the section whose
heading is the version number.

## 2.32.0

- Store new address-pair summaries in 15-minute buckets. Keep priced
  samples at five minutes. Mark partial archive windows and refuse to
  freeze statements based on split buckets or missing priced samples.
- Keep integer byte totals and use the same billing range for members
  and totals. Archived ranges select buckets by their start time.
- Preserve the original error codes on explicit `/api/v1/` routes.
- Respect skipped clock hours and the mail retry delay after restart.

## 2.31.1

- **S3 backup housekeeping.** Deleting old backups now also removes the
  archived flow files none of the kept backups name. An upload or restore
  that stops half-way no longer leaves work waiting behind it, and a
  plain object in an encrypted backup is refused instead of read as it is,
  and key derivation parameters read from a folder are bounded before use.

## 2.31.0

- **Alert destinations are checked more thoroughly** before anything is
  sent, in every network setup. Error answers for HTTPS settings and
  statements now carry their own sentences, the Integrations page says
  what each locked tab does, and a capture interface that cannot be used
  says so plainly and names the command that lists the usable ones.

- **Webhooks behind a proxy.** With a proxy set (`HTTPS_PROXY`), a webhook whose host name does not resolve on this machine is refused with a message that says so, instead of being handed to the proxy unchecked. Such a name is made resolvable here (DNS or the hosts file).
- **Integrations tabs.** Syslog, links for other platforms and read-only accounts show the licence notice only when the server says this build or licence does not offer them; a request that fails shows the error instead. Going back or forward to the page no longer lets the first of its two drawings put the licence notice over the second.

- **Error codes renamed to one pattern.** A missing object answers `<thing>_not_found`, a wrong request `bad_<thing>`, and the licence codes spell out `licence_`. A program that reads `code` changes these names; the status of each answer is unchanged:

  | Old | New |
  |---|---|
  | `login` | `not_signed_in` |
  | `no_user`, `no_token` | `user_not_found`, `token_not_found` |
  | `unknown_product`, `unknown_pool`, `unknown_group` | `product_not_found`, `pool_not_found`, `group_not_found` |
  | `no_object` | `object_required` |
  | `no_collector` | `collector_not_running` |
  | `exists` | `already_exists` |
  | `self` | `cannot_delete_self` |
  | `fixed` | `accounts_fixed` |
  | `default` | `default_password` |
  | `wrong_old`, `too_short` | `wrong_password`, `password_too_short` |
  | `user_limit` | `account_limit` |
  | `file` | `file_error` |
  | `busy` | `trial_busy` |
  | `brand_invalid`, `ldap_config`, `not_capture` | `bad_brand`, `bad_ldap_config`, `bad_capture_file` |
  | `lic_…` (`lic_expired`, `lic_unsigned` and the rest) | `licence_…` (`licence_expired`, `licence_unsigned` and the rest) |

- **Fixed: after an S3 backup, flow files no longer expired until traffic66 was restarted.** A backup released its hold on retention twice, the count went below zero, and every later retention pass took the files as still being copied: `raw/` only grew until the disk guard stepped in. A hold released twice now counts once.
- **S3 defaults.** `-s3-bucket` alone now takes a backup once a day and keeps the newest 30; `-s3-every 0` takes none and `-s3-keep 0` keeps all. A start no longer takes an overdue backup a few minutes in: it waits a whole `-s3-every` from the start.
- **`-s3-archive` sends the flow files of `-archive-dir` in S3 backups too.** Off by default, since the archive can be large. A file sent from `raw/` before it moved to the archive is named again, not sent twice. A restore puts them in the folder `archive` of the data directory, and traffic66 reads them from there.
- **S3 backups can be encrypted before they leave the machine.** Set `TRAFFIC66_S3_PASSPHRASE` and every object traffic66 sends is encrypted with AES-256-GCM, under a key made from the passphrase (scrypt, with a salt kept in `encryption.json` in the folder); the store holds nothing it can read, and only the list of a backup's files stays plain. A folder that holds encrypted backups refuses a backup with no passphrase or another one, and `traffic66 restore` needs the same variable. Size and SHA-256 are still checked on restore, after decrypting, and a changed, cut or reordered object is refused. Turning encryption on sends every flow file once more; `-s3-list` marks encrypted backups.
- **`docs/API.md` lists every route**, with what it does and whether it needs a sign-in. The list is made from the same route table as `/api/openapi.json`, and a test fails when the two differ.
- **Manuals.** The 14 translations that lacked them now carry the sections the English manual has: signing in with LDAP / Active Directory, S3 backup and restore (with `-s3-sse`), the mail and webhook alerts and the scheduled report, HTTPS with `-tls`, the reverse proxy and `-trusted-proxies`, and the command-line help; Hindi and Bengali also gained pricing, customer billing and upstream cost. The Chinese manual no longer repeats the scheduled-report paragraph.

## 2.30.0

- **Windows service.** Registered with `New-Service`, traffic66 runs under the Windows service manager: `Stop-Service` and a Windows shutdown stop it cleanly, and the log goes to `traffic66.log` in the data directory. The manual's Windows service section uses it; an installation set up as a scheduled task keeps working.
- **S3 server-side encryption.** `-s3-sse AES256` or `-s3-sse aws:kms` (with `-s3-sse-kms-key`) has the store encrypt each backup; without it the bucket's default applies.
- **Forwarded headers, last value first.** Of `X-Forwarded-Proto`, `X-Forwarded-Host` and `Forwarded`, the last value counts, the one the proxy in front of traffic66 added. `X-Forwarded-For` is read from the end: the client is the last address that is not one of the `-trusted-proxies`.
- **The forwarded host.** `X-Forwarded-Host` and `Forwarded` are taken from a proxy on the same machine and from the `-trusted-proxies`, as `X-Forwarded-Proto` is. A proxy on another machine that passes the host name only in those headers (Apache's default) is named in `-trusted-proxies`, or `-public-url` is set.
- **Tray icon.** After Explorer restarts, the icon comes back with what it said before (starting, running or stopping).

## 2.29.0

- **The forwarded scheme.** `X-Forwarded-Proto` is taken from a proxy on the same machine and from the proxies named in `-trusted-proxies`, the same list that `X-Forwarded-For` is taken from. A proxy on another machine that ends HTTPS is named there, so that the session cookie is marked Secure, HSTS is sent and Strict HTTPS lets its requests through.
- **Alert destinations.** A cloud metadata address (169.254.0.0/16, fd00:ec2::254, 100.100.100.200) cannot be the mail server or the webhook of the alerts, also when a name leads there. A webhook that answers with a redirect is reported with that answer instead of being followed.
- **S3 backups over plain HTTP.** With an `http://` endpoint on another machine, the start and `traffic66 restore` warn that the backups cross the network unencrypted.
- **Windows tray icon.** Double-clicked on Windows, traffic66 runs behind an icon in the notification area that opens the web UI, shows the log and stops traffic66 cleanly on Exit or when Windows signs out or shuts down.
- **Mail servers by IPv6 address.** The mail server of the alerts may be written `[IPv6 address]:port`.
- **Recipients pasted from a spreadsheet.** Recipients may be separated by tabs and Windows line ends as well as commas, semicolons, spaces and new lines.
- **Report settings while a report is sent.** The Scheduled report tab can be opened and saved while a report is being built and sent.
- **Geo table uploads.** A table with a line too long to read is refused with that line's number.

## 2.28.0

- **Scheduled report by email (Enterprise, MSP).** A new Scheduled report tab under Integrations mails the report of the previous day, week or month as plain text at a chosen hour, through the mail server of the traffic alerts.
- **Mail and webhook alerts (Enterprise, MSP).** A new Traffic alerts tab under Integrations sends a mail and a webhook (JSON, WeCom, DingTalk, Feishu or Slack) when one of the busiest single addresses surges or drops. Only product VIPs whose usual traffic reaches a threshold are watched (default 3 Gbit/s, surge 100 %, drop 50 %, 10 minutes), at most 30 messages an hour, no message on recovery; every value is set on the page. A drop is not reported while a device that usually exports sends nothing.
- **Backup to S3 while running.** With `-s3-bucket` and `-s3-every`, traffic66 backs itself up to Amazon S3 or an S3-compatible store (`-s3-endpoint`) without stopping: the database as it was at one moment, the small files, and each flow file once (a later backup sends only the hours sealed since). `-s3-keep` deletes older backups; without it nothing is deleted. `traffic66 restore -s3-bucket` lists and restores them, checking every file against its SHA-256.
- **Restore into another directory.** A data directory restored somewhere else, or moved, showed no flow detail, though every flow file was there: the files were looked for in the old place. They are now found where the directory is.

## 2.27.0

- **Baseline x86-64 builds.** The amd64 downloads are built for the original x86-64 instruction set, and before a release is published the pipeline runs the Linux amd64 build on an emulated baseline CPU, database included. A build that needs a newer CPU now fails the release instead of reaching a machine that cannot start it.
- **Billing: the 95th percentile over five-minute points.** The billing summaries hold five-minute rows, and the billing page takes the 95th percentile over five-minute points whatever the chart's buckets are, as providers and customers compute it. Previously an hour with one busy five minutes was averaged and the figure came out low. Ranges before the upgrade are still read by the hour. Frozen statements keep their figures. The summaries keep traffic by address only for our own addresses (inventory networks, product VIPs, pools and named hosts; every address when no network is defined).
- **Bounded hourly summaries.** Each completed hour keeps its 20,000 largest conversations (plus every conversation a threat list flagged) and its 20,000 largest remote addresses per role; the rest is folded into `*` rows with exact sums, so no total changes. Our own addresses are never folded. Top lists leave the `*` rows out, and the overview's count of remote hosts is shown as a lower bound (≥) for hours that were folded.
- **Top lists for short ranges from the summaries.** The summaries by dimension (application, port, country, protocol, direction, device, segment, encapsulation, VLAN, AS) are kept by the minute from the upgrade on, so a Top list over any range that starts after it is read from them instead of scanning the flow records. Retention folds minute rows into hours once the flow records of those hours expire. The data format goes to 2: an older version refuses the data directory after this upgrade.
- **Busy database pages.** Pages that read the database run a few at a time (at least four, or one per core); the others wait up to 15 seconds, then get 503 `overloaded` with Retry-After instead of all timing out together. The overview runs its queries in parallel, four at a time, and the comparison for its top clients is read in one pass (at 36 million records, 1.4 s instead of 30.8 s). The first page's queries are warmed up in the background after a start.
- **Fix: requests refused after a large query.** Every new database connection set the temporary directory, which the database refuses once a query has spilled to disk; after one large query, pages and `/healthz` answered 503. The directory is now set once.
- **Threat lists read as published.** Ranges written as first and last address (DShield) were read as their first address only, and Spamhaus ASN-DROP (JSON) not at all; both are read in full now. Entries in private or reserved space (FireHOL level 1 carries the bogons) are left out and counted, as they would mark the operator's own hosts; a list with nothing else is refused. The list page shows where the common public lists can be downloaded; traffic66 still never fetches them itself.
- **Interface check: merged or separate lines.** The selected interfaces are drawn as one line in and one out, or as one line per interface (up to 20). Both read the same records by the same rule, so the separate lines add up to the merged line. `GET /api/series` takes `by=ifsplit` with `dir=in|out`.
- **Traffic limits.** The buttons are named "Auto-fill limit" and "Replay 7 days".
- **Billing: duplicate samples.** Two samples of the same billing object in the same five minutes make that bucket no measurement instead of adding up, so a duplicate can no longer raise a bill.
- **Invoices: an interrupted freeze.** While an earlier freeze of an invoice waits to be recovered, a new freeze is refused with 409 `invoice_pending` and the page says to restart; previously it failed with a misleading error.
- **HTTPS by default, after a failed first start.** Whether the default HTTPS setup has been done is kept in a marker file in the data directory, so a first start that stopped before it no longer leaves the installation on plain HTTP for good. Existing installations are treated as done.
- **Strict HTTPS.** With HTTPS on and the redirect enabled, plain HTTP answers only with a redirect (GET, HEAD) or a refusal (other methods, 403 `https_required`). Settings → SSL Certificate shows the mode: off, compatible (plain HTTP still served) or strict.
- **Fix: Cisco IOS-XR IPFIX sampling read as 1:1.** IOS-XR declares its random samplers with samplingPacketInterval (305) and a sample size and population (309, 310), with no packet space (306). The decoder read 305 as packets selected, so one in 256 came out as one in one and sampled traffic was undercounted 256 to 4096 times. 305 is read with 306 when both are present, the size and population next, and 305 alone as the interval.
- **Fix: flow times near the uptime counter.** A NetFlow v9 flow that ended a few milliseconds after the header's uptime was placed 49.7 days in the past, and IPFIX flows timed from the system start time went wrong once the exporter had been up for 49.7 days. Both are read correctly now.
- **Cisco ASA (NSEL).** Firewall event records are counted at once as unsampled, unless the device declares a rate, instead of waiting five minutes and being marked as assumed. The event time gives the end of the flow, so ASA flows keep their times.
- **Decoder tests from real devices.** Template layouts from Cisco IOS-XR (v9 and IPFIX), ASA, ISR and ASR 1000, and Juniper MX and SRX are tested for sampling rate and flow times.

## 2.26.10

- **Contracts.** A contract item that would bill the same traffic twice is refused when the contract is saved; items that bill different directions, or a rate beside a volume, are accepted as before. A contract saved before this check still computes, with a warning.
- **Billing dates and completeness.** A revision date is read in the customer's time zone, so a cycle is not shifted west of UTC, and a billing bucket that has not settled yet is no measurement, so a freeze does not count it as complete.
- **Interface samples.** An interface bucket is written once a counter reading past its end is in, so an interface stopped for a day no longer holds every fold back.
- **Read-only accounts.** Changes are refused while the role file cannot be read, instead of lifting the restriction.
- **HTTPS.** The listener retries temporary accept errors, and the strict-transport header is sent only with a trusted certificate.

## 2.26.9

- **Billing integrity.** Frozen invoices survive an interrupted freeze: a restart recovers an audited invoice or sets the unfinished one aside, an invoice number is never reused, and verification now reports a missing or damaged invoice instead of passing over it. A damaged void marker is refused rather than ignored, and a bill's completeness is judged per object, so duplicate samples cannot mask a missing one.
- **Cleaner stops and recovery.** Shutdown drains the records already received before stopping, and recovery rebuilds billing samples only up to the point the folder had committed, leaving the rest to the next fold. Errors while closing or recovering are reported instead of being passed over.

## 2.26.8

- **HTTPS by default on a fresh installation.** A new installation starts on HTTPS with a self-signed certificate (no HTTP redirect, so the first visit is not pushed into the browser warning twice); switch to plain HTTP in Settings → SSL Certificate — the page warns that sign-ins and data then cross the network unencrypted — or start with `-http` to force plain HTTP for that run, which locks the page the way the `-tls` flags do. An existing installation keeps its current scheme when it upgrades, so nobody is moved by an update.

## 2.26.7

- **HTTPS in the page.** Settings gains an SSL Certificate tab: switch HTTPS on or off without a restart, on the same port. A self-signed certificate (made here, valid a year, renewed by itself) and an uploaded certificate are free on every installation; automatic Let's Encrypt certificates are a registered feature. Automatic certificates need this server reachable from the public internet — the domain resolving to it and ports 80 and 443 reaching it — and the page, the manual and the README say so. HTTP can be redirected to HTTPS, the certificate can be downloaded, and switching HTTPS off removes the stored certificate and key. The `-tls` command-line flags keep working as before and take precedence over the page.
- **Certificate checks.** Names, domains and the contact address are checked when they are entered, with the likely correction named for a near-miss; an uploaded certificate is checked for its validity window and server use before it is accepted. A refused change leaves the previous settings serving.

## 2.26.6

- **Geo databases.** Strengthened validation of uploaded and downloaded database files: a file over its size limit, or a damaged one, is refused whole instead of being installed in part.

## 2.26.5

- **README.** Fresh screenshots of the current interface in all 16 languages, and a new section with example exporter configurations for VyOS, MikroTik, Cisco, FortiGate, pfSense and OPNsense that can be copied as they are.

## 2.26.4

- **Customer billing.** One page with Bills, Inventory, Customers, Contracts and Invoices tabs; the inventory moved here from the settings.
- **Bills.** One toolbar with the period, a look-up box for an IP, several IPs or a subnet, and export; a shorter bill table; a bill opens in place of the list with a way back; tiered prices are written out.
- **Integrations.** Syslog, links for other platforms, read-only accounts and traffic limits are tabs of their own.
- **Settings.** API tokens have a tab of their own.

## 2.26.3

- **Data cleanup.** The cleanup page can delete the billing figures and the upstream cost samples on their own, older than 13 months or all.
- **Settings.** The device column on the sources page keeps a readable width.

## 2.26.2

- **Data cleanup.** Clearing old data removes flow data only; the billing figures and the upstream cost samples are kept, and have a cleanup call of their own.
- **Billing page.** The tabs are grouped, and an empty customers, suppliers or contracts list says what to do next.
- **Build.** traffic66 is built with Go 1.27.5.

## 2.26.1

- **Collector.** A device that has sent its template and not yet its data keeps its place when many new sources arrive at once; the table gives up the places of the address holding the most first.
- **Sign-in.** The accounts remembered as signed in from an address are kept in `signins.json` in the data directory, so they are still remembered after a restart.

## 2.26.0

Two changes break what 2.25.0 clients may rely on; they are listed first.

- **Breaking — sankey keys.** `GET /api/sankey` links are `{"source", "target", "value"}`; they were `{"S", "T", "V"}`. The page is updated; a script that reads the old keys must change.
- **Breaking — error statuses.** An unexpected server failure is now `500 internal` (it was `400 bad_request`); a mistake in the request stays `400`, and its `error` now says what is wrong (`dim is required, one of: …`, `at must be a day, YYYY-MM-DD, or unix milliseconds`) instead of a bare "bad request". A body over a route's limit is `413 too_big` with the limit, where it was `400`. A feature that is not set up on the installation (offline analysis, threat lists, traffic limits, statements without a data directory) is `409 unavailable`; a failed database download is `502 upstream`. `docs/API.md` has the table of statuses and codes.
- **API tokens.** A token can carry an expiry: `expires_at` (RFC 3339) or `expires_in_days` (1–3650) when it is created, `traffic66 gen-token -days N` on the command line; an expired token is refused with `401 token_expired`, and the list shows the date. Tokens are listed, created and deleted from a signed-in session only: a token, read or write, gets `403 session_required` there. The `Bearer` scheme is matched without regard to case. Tokens made before keep working and never expire.
- **Responses.** Every response carries `X-Content-Type-Options: nosniff`. An unknown page or file is a JSON `404 not_found`, a POST to a page `405` with `Allow: GET, HEAD`, and an `/api` path with `..`, `//` or `.` in it a JSON `404` instead of a redirect.
- **Collector memory.** Templates, template fields and held data sets are now limited across all exporters together, not only per exporter, and records held for a sampling rate are capped at 250 000 in total.
- **Exporter table.** When the table of 10 000 exporters is full, an exporter that has delivered no record gives its place to a new one, as does one silent for more than 10 minutes; the same holds for sFlow agents, and one source address may speak for at most 1 024 agents.
- **Sampling-rate lookup.** Finding the one sampling rate an exporter uses is much faster when its sampler table is large.
- **Sign-in lockout behind a shared address.** After 30 failed sign-ins from one address under any names the address is refused for a minute, except for accounts that have signed in from it before (remembered 30 days); the administrator's own failures still lock the administrator.
- **OpenAPI.** `/api/openapi.json` documents each route's own query parameters, request body and response, marks the sign-in routes as public, lists `servers` for `/api` and `/api/v1`, and gives every operation an id.
- **Billing page.** The upstream-cost tabs and column labels (Suppliers, Links, Cost contracts, Statements, Margin) showed their text keys instead of words; they now have text in every language.
- **Translations.** The texts that were still English in several languages (long-range notes on the TOP and flow-record pages, the 30-day query limit, the subnet look-up, the inbound + outbound line) are translated; the translation tests now fail on any phrase left the same as the English one.
- **Manual.** Upstream cost, supplier statements, margin and the 5-minute interface history are described in every language.

## 2.25.0

- **Upstream cost.** Administrators get supplier, link, cost-contract, statement and margin tabs on the billing page: a link is one interface of one device, a supplier contract is priced from that interface's measured rates with the same rules as customer contracts, and the margin tab shows revenue, cost and margin per customer, the cost shared by the traffic each customer carried.
- **Supplier statements.** The other side's bill for a cycle can be recorded beside ours, with the difference shown in money and percent.
- **Interface history.** Interface counters are kept as 5-minute rates for 13 months.
- **Billing page.** Contract lines, fees and adjustments are edited as lists with dialogs, reasons are asked in dialogs, and an invoice shows a chart of the measured rates with the percentile mark.

## 2.24.0

- **Customer billing.** A new page, reached from the navigation, bills customers by contract: a customer with a currency, tax rate and time zone, and a contract naming its products, dates and lines (95th percentile, peak, average or volume, with minimum, price tiers, fixed fees and discounts); a cycle is previewed while it runs, and a finished one is frozen as an invoice that is never changed, with its measurements, a SHA-256 and a hash-chained audit log; a correction is a new version, a withdrawal a void, each with a reason. Invoices export to CSV or JSON and print on A4.
- **Phone layout.** The time-range buttons wrap instead of being cut off, the status tag stays clear of the browser toolbar, and the navigation fades at its edge to show that it scrolls.
- **Sign-in.** When many sign-ins arrive at once, the page asks you to try again in a moment.
- **Accessibility.** The time-range buttons are announced with the text they show, and the browser test now runs an accessibility check on every page.
- **Documentation.** The manuals say that the collector ports should be open only to the devices that export to the server.

## 2.23.0

- **Billing page.** Traffic statistics is now a Billing page: the same figures by product line, billing pool, IP group, single IP or subnet, with a look-up box for one address or a CIDR, drill-down from a product line to its addresses, and export to CSV or JSON — one file, or one file per group in a zip, with the file name yours to set. Read-only accounts see only the objects they are bound to, in the page, the look-up and the exports alike.
- **Billing amounts.** A product line can carry its price on its inventory line: `billing=95 commit=300Mbps price=3000/Mbps` bills the 95th percentile of 5-minute samples (the highest 5% of the month set aside, each sample the higher of inbound and outbound unless `dir=` says otherwise), `billing=volume included=1TB price=10/GB` bills total volume, and `tiers=` prices the overage in bands. `pool` lines bill several product lines and single addresses as one, sharing the commit or allowance, and `currency` says how amounts are written (yen by default). The Billing page shows the accrued amount, a forecast to the period's end and the previous period's bill beside the volumes; exports and monthly statements carry the amounts too. Five-minute samples are kept only for priced objects, for 13 months. A line with no billing fields shows volumes only.

## 2.22.1

- **Simpler command line.** `traffic66 serve -h` now groups the options (common options first, then collection and data, reverse proxy, and the Enterprise LDAP and syslog options), and every option shows its default. Three options are removed: `-dns-rate` and `-dns-cache` (their defaults are now fixed) and `-tui` on `serve` (run `traffic66 tui` in another terminal instead). A start script that still passes one of these stops with an error; remove it from the script.
- **Disk guard.** With `-min-free auto` traffic66 now keeps between 1 and 5 GB free on the data disk (before, up to 20 GB on a large disk), so flow detail is kept longer on large disks. The guard itself is unchanged.
- **Password on the command line.** `-password` still works, but traffic66 now warns when it is used: a password in the command line is visible in the process list. Use the `TRAFFIC66_PASSWORD` environment variable or the password file instead.
- **Documentation.** The README and the manual are now also in Traditional Chinese, so all 16 interface languages have them. The languages are listed in order of how many people speak them, in the documentation and in the language picker.

## 2.22.0

- **Backup and restore.** `traffic66 backup` writes a checked snapshot of the data directory; stop traffic66 first. `traffic66 restore FILE` restores it into the default data directory when it is empty, and `traffic66 restore -check FILE` only checks the snapshot. On Windows, backup now gives the right message when traffic66 is still running.
- **Disk guard.** traffic66 keeps free space on the data disk by default (`-min-free auto`). When space runs low, the oldest flow detail is removed first and the summaries stay. `-min-free 0` turns this off.
- **Data that cannot be opened.** The message now says what to restore from or move aside.
- **API.** Empty lists are always `[]`, never `null`.
- **Documentation.** The README and manuals now describe backup, restore and the disk guard, make clear that normal use needs no parameters, and present the Linux UDP receive-buffer change as optional.

## 2.21.1

- **Sources page.** When a device sends NetFlow or IPFIX packets but no flow can be counted, the page says why: its templates carry no IP addresses (and how many records arrived without them), or no flow record has followed the templates at all. In both cases the device's template fields are shown.

## 2.21.0

- **Device clocks.** A device whose clock is off (a local time sent as UTC, a clock set by hand) has its record times corrected from its first export on, no longer after the offset has held for five exports. A jump of hours (the clock set right, NTP coming up) is followed at once. Every page shows a notice while a device's clock is off, with a button to the sources page; the offset is shown as hours, minutes and seconds.
- **Traffic limits** moved from the Findings page to a tab of their own on Integrations.
- **Current bandwidth** on the overview is the average of the last five minutes whose data has arrived, labelled as such. It read low before, because it counted minutes still being received.
- **Storage.** The hourly summaries no longer keep one partial row per minute: each hour is merged into one row per key when it is sealed, so they take far less space over their 180 days.
- **sFlow from many sources.** The number of sub-agents per agent (64) and of data sources (200,000) that are tracked is capped, so made-up agent and source numbers cannot grow memory without end; samples beyond the cap are counted on the sources page. The sources list no longer slows down with many agents.
- **Health check.** A failed write makes `/healthz` and the status bar report a problem for ten minutes, no longer until the next restart.
- The footer names the watermark as it reads ("traffic66 unregistered").

## 2.20.0

- **sFlow: interface numbers above 2^24.** In an expanded flow sample (format 3) the data source index is a 32-bit word, and some switches number their interfaces up there (Cisco NX-OS: Ethernet1/1 is 0x1a000000, Ethernet1/2 0x1a000200, port-channel1 0x16000000). The index was cut to 24 bits: traffic was put under the wrong interface or under none (Ethernet1/1 and port-channel1 under 0, Ethernet1/2 under 512), and interfaces whose index differed only above bit 24 shared one sequence of sample numbers, so the collector took the other's samples for losses and raised the effective sampling rate. Totals came out too high; each interface is now kept under its own number. Compact samples (format 1), which pack the index in 24 bits, are unchanged.
- **Intake no longer waits for the database.** Writing rows, the minute summaries, interface counters and the hourly seal now runs beside the intake instead of in it. While a write ran, nothing was taken off the queue, and at high intake rates the queue overflowed during writes. Past what the machine processes, records that find the queue full are dropped and counted as before (`dropped` in the status, `traffic66_records_dropped_total`); nothing is estimated in their place. When the database falls behind, the intake writes the oldest waiting job itself, one at a time, so memory stays bounded.
- **Settings saved at the same time.** Found under load (two administrators, or one page saving several things at once):
  - Settings files were replaced through a temporary file with a fixed name (`blocked.txt.tmp` and the like). Two saves at once wrote the same temporary file: one failed with a server error, and one could put the other's half-written file in place. A half-written blocklist loses blocked sources at the next restart. Every settings file (blocklist, inventory, threat and trusted lists, country policy, read-only accounts, licence, logo, address databases, sandbox index, certificate, accounts and tokens) is now written through a temporary file of its own, synced to disk before it replaces the old one. Saves in one process go through one at a time, as Windows refuses a rename onto a file another rename is replacing.
  - The inventory was written straight over the old file, so a crash or two saves at once could leave a mixture. It is written the same way now.
  - Naming an interface or a device reads the inventory, changes one line and saves it. Two at once each started from the same text and the second undid the first. One edit now finishes before the next starts.
  - The blocklist, the inventory and the settings saved from the web UI were applied in memory and written to disk in two steps, so two changes at once could reach the disk in the other order. After a restart, a source that had been unblocked was blocked again, or a blocked one was let through. A change and its file are now one step.

- **Billing counted twice after a crash during a summary build.** The billing, conversation and interface summaries of existing flow files are built in the background (after an upgrade, or on the first start); the build reads one file at a time without the write lock. Start-up after an unclean stop rebuilds the summaries of the last hours: the files the build had not reached yet were counted by the rebuild and again by the build, and stayed counted twice. Deleting a device during a build could likewise write its traffic back. Both now stop the build and start it over afterwards, as deleting old data already did.
- **Deleting a device failed** when some hour's flow file held only that device's records: the file was removed, but the rebuild of the summaries still read the list of files from before and stopped with an error, leaving the device's traffic in the hourly summaries. The list is refreshed before the rebuild.
- Stopping the summary builds (for a deletion, or at shutdown) stopped them one by one and waited after each, and the wait was for all of them: a deletion could wait for the other builds to finish their whole run. All are stopped before the wait now.

## 2.19.1

- **Detection eval.** A labelled evaluation set of our own (`internal/eval`): 41 events (25 attacks of ten kinds at several strengths, 8 attacks just below a rule's threshold, and 8 kinds of normal traffic that resemble an attack) mixed into six hours of the demo network and seen unsampled, at 1:1000 and at 1:4096. Every test run scores the detector against the labels and fails on any false finding or on an attack the recorded baseline found and this run did not. CI adds the scorecard to the job summary.

## 2.19.0

- **Licence.** traffic66 now uses two standard licences and no terms of its own: PolyForm Noncommercial 1.0.0 for noncommercial use (personal use, schools, charities, research, government), and PolyForm Free Trial 1.0.0 for a company's evaluation of less than 32 days. Every other use, production use by a company included, needs a commercial licence; see `LICENSING.md`. The Additional Use Grant is withdrawn. Nothing in the program changes: an unregistered installation keeps working, with its mark and limits. Releases up to 2.18.0 stay under the terms they shipped with.

## 2.18.0

- **Licence.** Additional Use Grant 1.3 removes the free production use for small organizations. Evaluation, testing, development and demonstration stay free without time limit; schools, the other noncommercial organizations the base licence covers, and personal noncommercial use stay free; every other organization may run traffic66 in production for 30 days, and after that a Registration License is needed. A Registration License can be free of charge where the licensor chooses so (ask). Releases up to 2.17.1 stay under the grant they shipped with. The change lets the project plan its maintenance and support around the installations it knows about. *Superseded: since 2.19.0 the Additional Use Grant is withdrawn and there is no free production use by a company; see `LICENSING.md`.*

## 2.17.1

- A query the hourly summaries cannot answer — one filtered by address or port — is read from the flow records, which reach back only as far as their retention. For a range that started earlier the answer silently covered just the recent part. The overview, TOP and series answers now carry `partial_from` (ms) when that happens, and the page shows a note saying from when the answer counts.
- A NetFlow/IPFIX device whose clock is off by a steady amount — a time zone set as if it were UTC, a clock set by hand — now has that offset taken off its record times, measured on its export headers (after five datagrams within 30 s of each other; offsets from 2 minutes to a year). Before, an error under three hours was shown as it was, putting traffic in the wrong hour and, for a flow two devices both saw, defeating the duplicate check. A clock that jumps about, or was never set, still has its records set to the arrival time. The source list carries `clock_fix_ns`.
- **Traffic limits** (Enterprise, MSP): `watch` lines in the inventory tell the detector to watch a product line or one address — `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`. A ceiling (`max`), a floor (`min`), and a rise (`surge`) or fall (`drop`) of so many percent against the median of the same time in the last four weeks, each holding for `for` minutes (5 to 60, default 10), is a finding of kind `volume` in Findings and in the syslog feed. The finding names who the traffic was with (the addresses and ports that grew or fell most). It stays one finding while the limit is broken, closes only after the traffic has been clear of it with a 10 % margin, and a `volume_ok` finding then states how long it lasted and the peak; a cooldown keeps a flapping line from opening a new finding every few minutes. Nothing is judged while no flows arrive at all (a collector or link that is down is not a fall in traffic), on fewer than ten sampled rows, nor against a baseline under 100 kbit/s or from before the data began. The Findings page has a Traffic limits panel: the state of each rule, suggested limits from the last 30 days, and a trial run of a limit on the last 7 days before it is written to the inventory (`GET /api/watches`, `GET /api/watches/suggest`, `POST /api/watches/test`).

## 2.17.0

- Overview: next to the automatic comparison, a **Compare with** control offers the same time last week and the mean of the same time in the previous four weeks (Enterprise, MSP; ranges up to 7 days). The mean skips weeks without data. `GET /api/overview?base=week|avg4`; the answer carries `basis`, and `base_weeks` for the mean.
- `-archive-dir` (Enterprise, MSP): flow files past `-retention-days` are moved to that directory instead of deleted. Queries still read them. traffic66 never deletes from the archive, and a data purge does not touch it. Without a registration the option is ignored and the log says so.
- Traffic statistics: **Monthly statements**. Once a month is over, the hourly figures of every product line are frozen into a file of its own with its SHA-256 (`<data>/statements/YYYY-MM/`), written once and never changed. List, download (JSON, CSV), print or save as PDF, and check against the checksums on the page; an administrator can freeze the last month at once. `GET /api/statements`, `/api/statements/file`, `/api/statements/verify`, `POST /api/statements?month=YYYY-MM` (Enterprise, MSP).
- The menu of an address offers five sites (BGP / Hurricane Electric, ipinfo, AbuseIPDB, VirusTotal, Shodan), opening on that address; none for private or reserved addresses. traffic66 itself contacts none of them.
- Details of an address: look at it as the client, as the server, or both; **Top peers** are loaded on a click, so the page runs no more queries than before.
- Fuzz tests for capture files (pcap, pcapng), frame parsing and SNMP messages join the flow decoders', and CI runs each for 20 seconds. A browser smoke test walks the main pages of the demo in CI.
- `docs/API.md` states what the HTTP API keeps the same inside version 1.
- The range bar can pick a day and step a day at a time (‹ ›), so the days before yesterday are one click away.

## 2.16.3

- Local web accounts are limited by edition: 3 when unregistered, 10 with Standard, no limit with Enterprise and MSP. Read-only accounts and LDAP / AD sign-ins are not counted. Accounts that already exist keep working; adding one beyond the limit is refused with `user_limit` (403), on the Accounts page and by `traffic66 passwd`. `GET /api/users` carries the `limit` (0 means no limit), and the Accounts page shows how many are in use.
- The manual points to the new place of the LDAP / AD settings, Settings → Third-party authentication.
- `GET /api/geopolicy` answers an empty list instead of null when no country/region is set.

## 2.16.2

- Settings has a new **Intelligence sources** page (formerly IP database). It holds the country/region and network databases, the threat lists and the trusted addresses.
- Threat lists are uploaded on that page. A list can be a plain list, a commented list, a CSV export (the first address in each line is taken) or AS numbers written as `AS64500`. Each list shows its entries, upload time and status, and can carry a note and an expiry date, after which it stops matching. Lists apply at once, with no restart. traffic66 never downloads a list.
- Trusted addresses: addresses and networks that no threat list matches.
- Retro search (Enterprise, MSP): a list is run over the flow records of the last 30 days, so contacts from before the upload are found as well. It runs after each upload and from a button beside every list.
- Country/region policy (Enterprise, MSP): traffic with the countries/regions named there is reported in Findings. A connection from one of them counts once the internal host answers it.
- The Threat intel page shows matches only, now with the remote side's network (AS).
- Syslog: every kind of finding now has its own description, including fast scans, regular check-ins, hop chains, model APIs and the country/region policy.
- LDAP / AD settings moved to a new Settings tab, **Third-party authentication**.
- The CSV export buttons on the traffic pages are gone. *(Correction: CSV export came back on the billing side in later releases — monthly statements in 2.17.0, the Billing page export in 2.23.0 and invoices in 2.24.0.)*
- Pages that need a licence are shown in a lighter tone in the menu instead of carrying a tag, and say which licences include them. Interface text is more formal throughout.

## 2.16.1

- The official builds of 2.16.0 were missing what its notes describe for the registered releases: LDAP / AD sign-in, white labelling, and embedded charts needing an Enterprise or MSP licence. 2.16.1 includes them; nothing else changes. If you installed 2.16.0, upgrade.

## 2.16.0

- Three editions. **Standard** takes the evaluation mark off and makes production use lawful; nothing else changes. **Enterprise** adds the Findings, Traffic statistics, Interface check and Inventory pages, read-only accounts, embedded charts, a logo of your own, syslog output and LDAP / AD sign-in. **MSP** adds white labelling. Until now any registration opened those pages; they now need a licence that includes them (the `pages` feature), and the pages' refusals say so. Uploading a logo of your own, open to every installation before, now comes with Enterprise and MSP; a logo uploaded earlier is kept and shown again when such a licence is installed.
- Licence: the Traffic66 Additional Use Grant is now version 1.2. A small organization, free to use traffic66 in production, is now one with fewer than 100 people (employees plus contractors) **and** less than USD 1,000,000 (2019, adjusted for inflation by the US CPI-U) total revenue in its prior tax year, counted across the whole organization. Releases already published keep the grant they came with (section 10). *Superseded: since 2.19.0 the Additional Use Grant is withdrawn and there is no free production use by a company; see `LICENSING.md`.*
- Accounts are no longer limited. An unregistered installation used to allow 3 web accounts and each licence its own number; now any installation has as many as it needs, and a licence decides only which features are switched on and whether reports carry the evaluation mark. The `user_limit` error code is gone, and `GET /api/users` no longer carries a `limit`. Limits by edition were introduced again in 2.16.3.
- Sign-in with LDAP / Active Directory, with an Enterprise or MSP licence. Set it up in Settings → Account or with the new `-ldap…` options; a **Test** button runs a sign-in step by step and shows where it stops. People can be let in by group, a second group signs in as administrators, nested AD groups count, and someone disabled or taken out of the group loses their session within five minutes. Local accounts keep working beside it and always win over a directory name, so `admin` still gets in when the directory is down. The manual's "Signing in with LDAP / Active Directory" section has the details.
- White label, for registered installations whose licence includes it (MSP, or added to another licence): Registration & purchase → White label sets the customer's own product name and help address. Everyone but the administrators then sees that name instead of traffic66 in the pages, the browser title, embedded charts and the names of exported CSV files; without an uploaded logo the name is drawn as the logo, and the page arrives with the name already in its title. The version, the licence and the manual are shown to administrators only. Program, options, files, log and metric names are unchanged.
- Sign-in answers a new code, `directory_unavailable` (503), when the directory cannot be reached. `POST /api/password` answers `directory_account` (409) for a directory account, whose password is changed in the directory.

## 2.15.1

- Strengthened sign-in handling behind reverse proxies: failed sign-ins are counted per account and per client address, so one person's failures no longer lock anyone else out. A new `-trusted-proxies` option names the proxies (addresses or CIDR ranges) whose `X-Forwarded-For` header names the client; from every other peer the header is still ignored. The manual's reverse-proxy section explains it.
- Sign-in responses no longer reveal whether an account exists: an unknown user is answered exactly like a wrong password.

## 2.15.0

- A non-GET request to `/logo`, `/auto` or `/tls.crt` now answers 405 JSON with an `Allow: GET` header and the same `API-Version` and security headers as `/healthz`, instead of the static server's plain-text 404.
- `GET /tls.crt` when no certificate is configured, or the certificate file is missing, answers JSON 404 (`not_found`). A missing built-in logo file does the same.
- Traditional Chinese is listed immediately after Korean in the web interface and embed language menus.

## 2.14.0

- **Breaking (API):** every error answer now has the one shape the product family uses: `{"error": "short message", "code": "stable_code"}`. The stable code moved from `error` to `code`, and `error` now carries a short English message; programs must read `code` for the stable value (the web UI does). The version header is spelled `API-Version`, as in fogping and pingping.
- The OpenAPI description at `/api/openapi.json` can be fetched without signing in, and it now also documents `/healthz`, `/auto`, `/logo` and `/tls.crt`.
- Errors that used to answer plain text now answer JSON with a stable code: a non-GET request to `/healthz` gets 405 with an `Allow: GET` header, an unhealthy `/healthz` gets a JSON 503 (`storage_unhealthy`), a missing manual image gets a JSON 404, and uploading a file that is not a capture — or too many files — to the sandbox gets `not_capture` / `too_many_files` instead of a sentence.
- An error the API does not classify no longer echoes its internal text to the client; the detail is written to the server log only, and the client gets a generic code.
- `/healthz` now carries the same headers as every other answer (`API-Version` and the security headers), and the evaluation header of an unregistered installation is short ("evaluation copy - not registered"); the full evaluation notice still appears as the page watermark.
- Documentation: the interface language count is 16 everywhere, Traditional Chinese included. The Linux install steps now make raising `net.core.rmem_max` a required step, with the command and how to verify it.
- Terminal UI: Traditional Chinese locales (zh_TW, zh_HK, zh_MO, zh-Hant) select the Traditional Chinese dictionary instead of Simplified.

## 2.13.0

- Traditional Chinese is a sixteenth interface language, written in Taiwan usage and a formal register, available in the web interface and in embedded pages.
- Interface text revised in Simplified Chinese, English, Japanese, German and Spanish: sentences that were still shown in English are translated, mistranslations are corrected, and the core terms (traffic, sampling rate, VIP groups and others) now read the same everywhere in each language. The wording is more formal throughout.
- The manual's 404 answers JSON like every other error.

## 2.12.0

- Registered pages: traffic statistics, interface check, findings and the inventory are registered features. Unregistered, they stay in the menu with a Pro tag and open on a page that says what they do and leads to registration; their API answers not_registered, reads and writes alike. Naming an address from its menu needs the inventory, so it is offered on registered installations. What the inventory already holds keeps applying, and the detection rules keep running. The demo shows every page.
- Reverse DNS: lookups stay in every installation; tuning them (-dns-upstream, -dns-rate, -dns-cache) is a registered feature. Unregistered, the flags are ignored for the system resolver, 20 lookups a second and a 2-minute cache, and the log says which were ignored. -no-dns works everywhere.
- Traffic statistics are a registered feature as a whole: an unregistered installation is refused every query, one VIP as much as a group or a subnet, on the page, its CSV and the read-only accounts alike. The three-VIP allowance for unregistered installations is gone.
- Inventory: `sampling=` on device lines is gone. The sampling rate is always the one the device declares (sFlow in every sample, NetFlow v9 and IPFIX in their sampler options); a device that exports every packet is still marked `unsampled`. An older inventory with `sampling=` still loads: the word is ignored.

## 2.11.4

- Inventory: product lines are called VIP groups on every page. Picking the type VIP group, the form asks for the group's name (say "Product A public") and its VIPs; commas, full-width commas, 、 and spaces all separate them, and the line is saved in the standard form. The table shows the group's name and its VIPs.
- Traffic statistics: one query covers a month at most (it was 186 days), so a many-VIP group or a wide subnet never ties the database up; a longer custom range says so.

## 2.11.2

- Traffic statistics: the window is picked from presets matched to how the data is kept: today, 1 day, 3 days and 1 week (from the flow records, a point every 5 or 15 minutes, or every hour), 30 days, this month and last month (from the hourly summaries), or a custom range. A read-only account has today to 2 weeks.
- Traffic statistics: the 95th percentile of the total rate, with the point width it was taken over, beside the average and the peak; the peak and the percentile leave out buckets still filling and buckets from before there was any data.
- Traffic statistics: usage per day as bars, under the bandwidth chart, for windows of two days or more. The days are added up from the same buckets as the total, so they always add up to it exactly, and they are the viewer's calendar days.
- Traffic statistics: an empty window says there is no data in it, instead of a message about waiting for a device.

## 2.11.1

- Interface check: the Inbound and Outbound views of the bandwidth chart show the traffic into and out of the interface being inspected, as the overview does. Before, they split by the inventory's own networks and stayed on "not yet" on a network whose ranges were not in the inventory.
- Traffic statistics: the object list offers every address the inventory names (the product lines' VIPs and the named hosts), and several VIPs can be billed together, separated by commas (`203.0.113.10, 203.0.113.11`).
- Traffic statistics: this month's usage of the object, inbound plus outbound in GB, as one figure above the window's.

## 2.11.0

- Traffic statistics: a subnet (`10.0.0.0/24`) can be billed as a whole, beside one VIP and a product line; traffic inside the subnet is counted once (registered installations).
- Traffic statistics on an unregistered installation: one VIP, or a product line of at most three VIPs, per query; a larger line is answered with the limit.

- Licences are signed with ECDSA P-521 (message v4); Ed25519 licences are no longer accepted. A licence issued before this release must be issued again; the installation number does not change.
- A new installation gets a 128-bit random installation number instead of 8 digits; an existing installation keeps its number.

## 2.10.1

- Licence: the Additional Use Grant is now version 1.1. Production use is free for organizations of fewer than 50 people (before, 100); larger organizations register after 30 days of production use, as before. *Superseded: since 2.19.0 the Additional Use Grant is withdrawn and there is no free production use by a company; see `LICENSING.md`.*
- API: a from/to span of centuries no longer slips past the thirty-day limit (it overflowed when converted and came out negative). The rollup export and the traffic statistics, which had no limit, take at most 186 days.
- Export CSV: an interface name that starts like a spreadsheet formula (=, +, -, @) is written as text.
- Inventory: `speed=` takes 100M, 10G and the like; a speed that cannot be read is refused instead of quietly read as 0, which dropped the interface's utilisation.
- Manual: traffic statistics, product lines and read-only accounts are described in all 15 languages; the example inventory has a product line.

## 2.10.0

- Traffic statistics (registered installations): a new page in the sidebar for the traffic of one VIP or of a whole product line — the VIPs a line bills together are written in the inventory as a product line (`product Shop vip=203.0.113.10,203.0.113.11`; one address belongs to one line only). Inbound and outbound are added together as the headline figure, with the split kept underneath, the members listed per address, and a CSV export with the same figures. Traffic between two VIPs of the same line is counted once. The figures say they come from the sampled flow records and cover the settled part of the window.
- Read-only accounts (registered installations): the administrator can give a business an account of its own, bound to one VIP or one product line. It signs in with a password like any other account, counts toward the installation's account limit like any other account, and then sees only that object's traffic statistics — a window it picks of at most fourteen days, a per-minute query limit, and no other page and no writes. Accounts are made, rebound, disabled, reset and removed beside the platform links on the Integrations page.
- Top over long ranges is much faster: a range that reaches past the flow records is answered from the summaries as a whole, and the answer says where it came from. The records themselves are kept for seven days by default (before, thirty) and the summaries for 180 days (before, 400); one query can span at most thirty days. Past the records, the record list says that only summaries remain.
- The traffic statistics no longer depend on how long the flow records are kept: they have hourly summaries of their own, kept for 180 days. When an installation is upgraded, the summaries are first built from all the records on hand, and records are deleted only after that, so the billing figures do not change.

## 2.8.0

- Interface counter snapshots dropped because processing fell behind are now counted (status, metrics and the self page), like dropped flow records already were. A gap in the counters no longer looks exactly like an interface disagreeing with its flows.
- Interfaces page: each interface now has a checkbox. Untick interfaces to subtract them and the page adds a panel for what remains — the selected interfaces' combined load (in and out, counted the way the device counters count, so the two can be compared), their totals, and their top applications and clients. One button narrows to the interface being inspected, another brings everything back.
- The web interface's font sizes, corner radii and monospace stack are now defined once, as variables the whole stylesheet and the embed page share, instead of being repeated rule by rule.

## 2.7.0

- Settings: the IP databases (country/region and operator) have a tab of their own, before registration and purchase.
- The version and registration under the logo in the sidebar are centred.
- Interface check: the bandwidth chart at the top has the same total / inbound / outbound switch as the overview, and the note about the dashed line (yesterday at the same time) sits next to the chart title.
- Pages on a 7-day or 30-day range refresh every 30 seconds (before, up to 5 minutes).
- Export CSV: the hourly device counters of the range on show as a spreadsheet file — one row per hour, device and interface, with average bit rates. The counters are kept for the whole rollup retention (400 days), long after the flow detail is gone.
- API version 1: every answer carries an Api-Version header, /api/v1/ works next to /api/, the machine-readable description is at /api/openapi.json, errors are JSON with stable codes, and a wrong method is answered 405 with the methods that are allowed.
- API tokens: a program can be given its own token, read-only or read-write, on the account page or with `traffic66 gen-token` — no browser session needed.
- Security: sign-ins and sign-outs, account changes and token changes are written to the log; password hashing is strengthened (a stored password is re-hashed at its next sign-in); account limits are hardened; HTTPS answers carry HSTS.
- API: an invalid time range is answered with an error (bad_range) instead of silently using the default window.
- SECURITY.md added. Release checksums and the SBOM are covered by the build attestation, like the packages themselves.

## 2.6.6

- Top 66 is now called TOP; it still shows 33 servers and 33 clients.
- New time ranges: 30 minutes and 12 hours, in the web UI, the terminal UI and the API.
- Shorter range buttons, the same in every language: 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D (M minutes, H hours, D days, W weeks); the full name shows as a tooltip and is read by screen readers.
- sFlow: switches that share one sample sequence across interfaces are no longer counted several times too high; reordered or repeated datagrams are not taken as loss; a sampling-rate change is followed at once; heavy loss is compensated up to 20×, also on quiet interfaces, and agent restarts do not cause spikes.
- sFlow samples over 512 KB are refused, counted and logged.
- Settings: an observation domain that is waiting for its template is no longer hidden.
- Licence install errors are shown in your language.
- A page with a panel that scrolls sideways (for example the overview in Japanese) no longer ends in a script error.
- Right-to-left languages: the evaluation badge no longer covers Sign out.
- Manual in all 15 languages updated for the current pages, themes and ranges; release packages no longer contain Go source in docs/.

## 2.6.5

- sFlow: traffic is scaled by the rate the switch declares, raised only by samples that were lost; some switches were counted about a fifth too high.

## 2.6.4

- Interfaces and data sources: clearer lists, fewer false warnings.
- Interface reconciliation shows total bandwidth on top.
- Header: version and registration on two lines.

## 2.6.3

- Top 66 and traffic details: new views for registered installations.
- Overview: simplified.

## 2.6.2

- Navigation and settings: layout improvements.
- Registration status is shown under the logo.

## 2.6.1

- Settings: layout improvements.

## 2.6.0

- Reverse proxy: default ports are ignored when matching the address, the standard `Forwarded` header is understood, and the new `-public-url` names the public address. A refused request says why instead of "wrong password".
- Byte counts: the link-layer header is taken from the sampled frame, so switch VLAN records, QinQ and MPLS are no longer over- or under-counted; sampled frames over 64 KB are accepted.
- After an unclean stop, summaries of the last hours are rebuilt from the flow detail at the next start.
- Flow records show the number of flows; ICMP is shown by name instead of "0/1".
- No false peak in the charts right after older data arrives.
- Dark themes: flow lines have five clearly different shades.
- Settings shows how many records were refused or had their time corrected.
- New `/metrics` endpoint for Prometheus (sign-in required).
- `traffic66 help <command>`; every command has `-h` with examples.
- A data directory written by a newer data format is refused with a clear message.
- TLS certificate errors are reported before anything else starts; the startup banner shows the address actually used.
- Clearer error messages in all languages; accessibility fixes in the web UI.
- Data cleanup can delete one device's stored data.
- Manual in all 15 languages: install, upgrade and roll back, reverse proxy (nginx, Caddy, Traefik), monitoring.
- Releases include `SHA256SUMS`, an SBOM and build provenance.

## 2.5.15

- Stricter checks on incoming samples; refused records are logged and counted.
- Works behind a reverse proxy that passes the host name on (see the manual).
- Account changes from `passwd` and the web UI at the same time are all kept.
- Smaller fixes to sign-in and user names.

## 2.5.14

- Build with Go 1.27.4.
- Robustness fixes for flow records with unusual timestamps.
- `-l2-overhead 0` is honoured; byte counts for VLAN-tagged samples corrected.
- `passwd` accepts a piped password; IPv6 /128 filters; per-direction interface report.
- Country/region wording in all languages; map line colours on dark themes; smaller fixes to messages and logs.

## 2.5.13

- Security and robustness fixes for incoming data and account management.
- Better contrast in all themes; text fixes.

## 2.5.12

- Users: resetting a user's password signs that user out everywhere; DELETE /api/users also takes the name in a JSON body.
- Startup: an option error now says that older versions ignored it, so an upgrade that stops at start is easy to explain.
- Text fixes.

## 2.5.11

- Startup: out-of-range options and a bad -listen entry are reported and stop the start instead of being ignored.
- New GET /healthz for probes and containers.
- Users: adding a name that already exists no longer changes that user's password; use Reset password instead.
- The password given at start (-password, TRAFFIC66_PASSWORD) is explained in the help, the log, the web UI and the manual.
- `passwd` says whether it added a user or changed a password; `simulate` reports failed sends.
- Docs: notes on IP fragments and time ranges in offline analysis.

## 2.5.10

- Single-binary sFlow, NetFlow v5/v9 and IPFIX collector with a web UI and a terminal UI; embedded database and country/ASN data, nothing to install.
- Overview, Top 66 (top 33 clients and 33 servers), traffic details, flow records, flow paths, interface check, findings, threat intel, and a geo & networks map; five themes and 15 languages.
- Offline analysis of up to 3 pcap/pcapng files, with a one-time login link and temporary data removed on exit; local capture (`-capture`), a demo mode and a built-in `simulate` sender.
- Demo: the first-start history is much smaller and quicker to generate, and its progress is logged every 10%; the web UI opens when it is done.
- Web UI: pages are served with a Content-Security-Policy (scripts only from the program itself, nothing loaded from other hosts; embed pages can still be framed).
- Web UI: the first-data hints give the real waits: templates and sampling rates are waited for up to 5 minutes by default (-sampling-wait).
- Startup: a bad or busy -addr is reported before the collectors start.
- HTTPS (-tls) works on every installation; its help text now says so.
- Docs: READMEs give the real `-data` default, brief system requirements, how long the first data takes to appear, a note not to expose the web UI directly to the internet, and the licence terms in three lines.
