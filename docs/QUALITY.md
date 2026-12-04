# Quality self-assessment

A self-assessment of how traffic66 stands against ISO/IEC 25010:2023 (the nine
product-quality characteristics, safety included), measured in the manner of
ISO/IEC 25023, with the test process and records kept in the manner of
ISO/IEC/IEEE 29119. It is a statement by the maintainers, not a certification;
nothing here was bought or audited by a third party. Only what was measured is
reported, with the command that measured it. Figures are those of the commit
this file was written with (Go 1.27.4).

## Release gate

| Gate | How measured | Result |
|---|---|---|
| gofmt clean | `gofmt -l .` | no files listed |
| vet clean | `go vet ./...` | no findings |
| staticcheck clean | `staticcheck ./...` | no findings |
| Reachable vulnerabilities | `govulncheck ./...` (v1.10.0, source mode) | none found |
| `panic` in product code | `grep -rn "panic(" --include=*.go` minus tests | 0 (the one use, `snmp.MustOID`, now returns nil on a bad constant; a test checks every constant) |
| TODO / FIXME in code | `grep -rniE "todo\|fixme"` | 0 (the one hit is the word in `TestIPFIXMessage`) |
| Tests pass | `go test ./...` | all 25 packages pass |
| Race detector | `go test -race` on the packages changed in this work (detect, api, enrich, store, collector, decode/nf, snmp, web) | pass; the full `-race` run is the CI job `race` |
| Dependencies | `go.mod` | one direct dependency (DuckDB driver); nothing else is imported by product code |

A failing gate stops a release: the CI jobs `test`, `race`, `staticcheck`,
`govulncheck` and `gofmt` all have to be green before `release` runs.

## Measures (ISO/IEC 25023 style)

| Measure | Value |
|---|---|
| Statement coverage, mean over the 25 packages | 76.6 % (lowest: capture 56.4 %, store 68.8 %; highest: flow and web 100 %). A mean of package figures, not a whole-program figure |
| Test and fuzz functions | 449 |
| Product Go code | 30 903 lines; largest files 1 367, 1 329, 1 299, 1 257, 1 032 lines (older, still large; splitting them is open work) |
| Traffic-limits code added in this work | 8 files of 82 to 189 lines each (detect: 6, store: 1, api: 1) plus a 109-line `limits.js`; none above 189 |
| Languages | 16 UI dictionaries, held complete by `TestTranslationsComplete`; 15 manuals, held to the same headings by `docs_test` |

## The nine characteristics (ISO/IEC 25010:2023)

| Characteristic | Evidence in the repository | Known gap |
|---|---|---|
| Functional suitability | Feature behaviour is pinned by tests per package; billing, findings and limits are checked against fixtures with known answers | The alert numbers of a limit and the billing page are computed from the same function (`Store.Billing`), but no test yet compares the two on one window end to end |
| Performance efficiency | Rollup tables and sealed segments keep queries off raw rows; a trial run of a limit is limited to one at a time (`busy`) | No published throughput or latency benchmark |
| Compatibility | The HTTP API is versioned and held equal to `openapi.json` by a test (`docs/API.md`); exports use open formats | |
| Interaction capability | 16 languages held complete by a test; a Content-Security-Policy test over every script | No automated accessibility audit |
| Reliability | Findings are de-duplicated and closed by rule; nothing is judged while no flows arrive (tests in `internal/detect`) | Backups are the operator's job |
| Security | Admin-only writes are decided per route by `TestEveryWriteIsDecided`; licence-gated routes answer `403`; no secrets in the repository | The default listening address and the published demo password are open audit items |
| Maintainability | Standard-library-first, one direct dependency, gofmt/vet/staticcheck clean | Five product files above 1 000 lines |
| Flexibility | Single static binary; configuration by flags and a text inventory | |
| Safety | The program only reads and reports; it never changes a device or a route. Zero `panic` in product code | Safety in the 25010 sense (harm to people or property) is out of scope for a flow analyser beyond that |

## Test process and records (ISO/IEC/IEEE 29119 style)

- Test policy: a change does not merge unless the CI jobs above are green.
- Levels: unit tests per package; API tests against an in-process server;
  smoke and browser jobs against the built binary; fuzz jobs for the decoders.
- Test data: simulated exporters (`internal/sim`) and fixtures built in the
  test itself; no production data.
- Records: every CI run keeps its logs; failures are annotated on the run.
- Test documentation: this file (plan, gates, results), the test names (cases),
  and `CHANGELOG.md` (what changed with each release).

## Open items

- Splitting the five largest product files is deferred by decision.
- Add an end-to-end test that a limit's figures equal the billing page.
- Raise the lowest package coverage (capture, store).
