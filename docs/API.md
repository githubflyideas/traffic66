# traffic66 HTTP API: what stays the same

This page is the promise behind the `API-Version` header. The routes
themselves are listed, with their parameters, in `GET /api/openapi.json`
on every installation; that file is held equal to the routes the server
registers by a test, so it is the reference and this page is the rule.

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
  reworded; read `code`.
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
and some carry more fields (for example `feature`). A wrong method on a
route is `405` with an `Allow` header.

## Signing in

A program uses a token of the scope it needs (`read` may only look, `write`
may do everything the account can), made by an administrator in the
settings or through `/api/tokens`, sent as `Authorization: Bearer …`. Only a
token's hash is kept. A browser session is not meant for programs.

## When something has to break

A change that breaks a rule above is a new API version, `2`, announced in
`CHANGELOG.md` in the release before it appears. Version 1 keeps answering
next to it for at least a year.

## Not part of the API

The pages of the web UI, the terminal UI, the files in the data directory and
the log lines. They change with the program. The files of monthly statements
(`statements/YYYY-MM/*.json`) are the exception to the last point: their
`format` field names their layout, and a new layout gets a new number.
