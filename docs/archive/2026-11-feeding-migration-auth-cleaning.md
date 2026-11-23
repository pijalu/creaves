# Feeding migration, login errors, and midnight cleaning — completed plans and evidence

**Closed:** 2026-11-23
**Original review HEAD:** `b4c6537e26bb1ce3f28676716777717fdc231549`
**Scope:** `creaves/` only
**Result:** all three reported defects are fixed, covered by regression tests, exercised through authenticated browser E2E, and committed separately.

| Defect | Fix commit | Status |
|---|---|---|
| Feeding migration destroyed animal-specific schedules | `f2ac4ec fix(migrations): preserve animal feeding schedules` | Closed |
| Unknown login rendered a Buffalo error page | `83d327e fix(auth): render localized errors for unknown logins` | Closed |
| Cleaning remained done after local midnight | `501f3d2 fix(landing): reset clean-cage status at local midnight` | Closed |

Supporting commits:

- `ddac529 test(outtakes): keep rule fixtures chronologically valid` repairs four pre-existing time-dependent test fixtures exposed by the full suite.
- `2923346 test(feeding): isolate migration regression cases` removes the newly introduced cognitive-complexity violation without changing test behavior.

No production, development, normal test, or site database was used for dump replay. The source gzip was not modified. Browser sessions and the isolated port-3003 server were closed after evidence capture.

---

## 1. Migration loses animal-specific feeding schedules

**Status:** Closed
**Severity:** Critical — irreversible loss of configured care data when no pre-migration backup exists.

### Observed behavior and root cause

The migration fix in `b4c6537e26bb1ce3f28676716777717fdc231549` caused active feeding animals to receive an incorrect `07:00–22:00` window. Production data had been manually repaired, but other sites could not migrate safely. Animals already using a 240-minute period consequently displayed four meals per day.

The original review established:

1. Legacy records contain live schedule times on invalid year-1 sentinel dates, for example `0001-01-01 12:00:00`. The date must be repaired without discarding the time.
2. `20261007140000_animal_feeding_zero_dates_null_205_item15.up.sql` set both boundaries to `NULL` when either was below year 1000, destroying both times and valid companion values.
3. The later `20261107090000_animal_feeding_year1_rebase_205.up.sql` could not recover values already changed to `NULL`.
4. `20261121175500_restore_null_animal_feeding_windows.up.sql` then invented `07:00` and `22:00` boundaries for rows with `feeding_period > 0`.
5. `FEEDING_SQL` excludes `NULL` windows, while animal-sheet display defaults can mask the loss. The old migration regression test incorrectly blessed defaulting rather than preservation.
6. Pop records applied migration versions, not migration checksums. Editing an already-applied migration therefore does not rerun it at repaired sites.

The pre-fix isolated replay of the supplied dump found:

- 10,529 animals, 130 in care, 6,767 year-1 starts, and 6,767 year-1 ends;
- 98 active feeders with 23 distinct start/end/period combinations;
- 59 active feeders with a 240-minute period and 39 with another period;
- all 98 active feeders changed to `07:00–22:00` after the old sequence;
- 6,760 changed start times and 6,610 changed end times (rows coincidentally equal to defaults are not included in those counts);
- zero feeding-text and zero feeding-period discrepancies.

### Executed implementation plan

1. Replaced the defaulting regression with `TestFeedingMigrationsPreserveAnimalSchedules` in `actions/feeding_query_test.go`. It runs the three real migrations in a rolled-back MySQL transaction.
2. Changed the original destructive migration to rebase each invalid boundary independently:

   ```sql
   UPDATE animals
   SET feeding_start = CONCAT('2000-01-01 ', TIME(feeding_start))
   WHERE feeding_start IS NOT NULL AND feeding_start < '1000-01-01';

   UPDATE animals
   SET feeding_end = CONCAT('2000-01-01 ', TIME(feeding_end))
   WHERE feeding_end IS NOT NULL AND feeding_end < '1000-01-01';
   ```

3. Kept `20261107090000_animal_feeding_year1_rebase_205.up.sql` unchanged as defensive handling for residual year-1 values.
4. Replaced the final defaulting update in `20261121175500_restore_null_animal_feeding_windows.up.sql` with an intentional `SELECT 1;`. Migration names and versions were not changed; down migrations remain no-ops.
5. Left feeding queries, meal calculation, display methods, templates, and translations unchanged. Correctly preserved rows remain feeding-list eligible without consumer changes.
6. Added seven migration cases: both year-1 boundaries, independently valid companions, writable midnight, unchanged valid year-2000 sentinels, genuine `NULL` start/end, feeding-list eligibility, and unchanged diet/force-feed/period fields.
7. Refactored only the test structure into `feedingMigrationCase`, `checkFeedingMigrationCase`, and `feedingRowsContain` after `gocognit` reported the new test at 33. No application behavior changed during that refactor.

### RED/GREEN evidence

Before the SQL fix, the custom `09:10–18:45` schedule became `07:00–22:00`; valid companion values were overwritten and genuine `NULL`s acquired defaults. After the fix, all seven cases passed. The normal full MySQL suite also passed after the final test refactor.

A test expectation initially wrote the valid companion year as 2000 instead of its actual 2024 value. That fixture typo was corrected without weakening the assertions or changing application behavior.

### Isolated supplied-dump replay

Source and isolation:

- Source: `/Users/muaddib/dev/creaves.project/creaves-db-2026-11-21.gz`
- Source SHA-256: `246ceff2232cc79d8e8f242997d7c78a931819a02b133cd94bc4cfe48040d585`
- `gzip -t`: passed
- Fresh scratch database: `creaves_fix_feeding_20261123_0845`
- Pending migrations applied: 51
- Repeat migration command: `Migrations already up to date`
- Animals-table checksum after repeat: `1574275865`, unchanged

The comparison was performed immediately after migration, before the later browser write-path acceptance fixtures modified animal 8876.

| Null-safe before/after check | Discrepancies |
|---|---:|
| Animal IDs added or removed | 0 |
| Feeding text, force-feed flag, or period changed | 0 |
| Start time-of-day changed | 0 |
| End time-of-day changed | 0 |
| Nullness changed | 0 |
| Originally valid full datetimes changed | 0 |
| Rebased start not exactly `2000-01-01` plus original time | 0 |
| Rebased end not exactly `2000-01-01` plus original time | 0 |
| Invalid dates remaining | 0 |
| Non-original `07:00–22:00` window introduced | 0 |
| Feeding-query IDs added or removed | 0 |

Independent non-empty-result checks also matched the baseline: 10,529 animals, 6,767 rebased starts, 6,767 rebased ends, 98 active feeders, and 98 feeding-query IDs.

A separate fully migrated fixture on animal `1`, with `11:12–19:34` and period `377`, remained byte-identical when the now-current migration command was repeated. This proves that edited historical migrations do not overwrite subsequently repaired values at an already-migrated site.

Saved replay artifacts:

- `/tmp/creaves-feeding-baseline-20261123.sql`
- `/tmp/creaves-feeding-validate-20261123.sql`
- `/tmp/creaves-feeding-validation-20261123.out`
- `/tmp/creaves_fix_feeding_migrations_20261123_0845`
- `/tmp/creaves-fix-feeding-database.yml`

### Compatibility and recovery requirements

| Database state | Verified/required behavior |
|---|---|
| Fresh migration from the supplied legacy dump | Every compared feeding field and feeding-query ID set is preserved; invalid dates are rebased without changing time-of-day. |
| Already migrated through `20261121175500`, then repaired | Edited applied migrations do not rerun. The repeat command left the custom repaired fixture and table checksum unchanged. |
| Already migrated with destructive code and not repaired | Original times cannot be reconstructed from `NULL` or defaults. Recover feeding fields from a verified pre-migration backup using a separately reviewed recovery procedure; do not apply another blanket update. |
| Stopped between earlier destructive migrations and the final migration | Stop the upgrade and recover/replay from the pre-migration backup. A successful final no-op does not restore destroyed times. |
| Empty/new installation | Data updates affect zero rows; schema creation and startup remain unchanged. |

The corrected SQL is idempotent when manually rerun because rebased values no longer fall below year 1000. Binary rollback cannot restore data already destroyed by an old migration; database restoration is the only reliable data rollback. Take a verified backup before every site upgrade.

### Authenticated feeding-view E2E

Application: `http://127.0.0.1:3003`, connected only to `creaves_fix_feeding_20261123_0845`. Browser evidence used actual DOM text, URLs, network status, terminal output, and direct scratch-database reads, not screenshots alone.

Immediately after migration, animal sheets were checked in `fr`, `en-US`, `de`, and `nl`:

| Animal | Preserved window | Period | Meals |
|---|---|---:|---:|
| `8876` | `12:00–12:00` | `04:00` | 1 |
| `9742` | `09:00–18:00` | `07:00` | 2 |
| `9110` | `10:00–17:00` | `06:00` | 2 |

At browser time `2026-11-23 08:58`, `/feeding` showed `9742` at `09:00` and `9110` at `10:00`. Animal `8876` was correctly absent at that moment because its single `12:00` meal was outside the two-hour next-feeding horizon; it remained in the feeding-query ID set.

Final write-path acceptance used animal `8876` only after the preservation evidence above had been captured:

1. Opened `/animals/8876/edit/`, selected the Care tab, and used the real time-picker controls to set both boundaries to `00:00`.
2. Saved the animal. URL: `/animals/8876/#nav-care`.
3. Browser output contained `Animal was successfully updated.` and `Feeding from 00:00 - 00:00, every 04:00h (1 meal(s))`.
4. Scratch MySQL then contained `2000-01-01 00:00:00` for both boundaries, with period 240, feeding text, and force-feed unchanged.
5. Opened `/outtakes/new?animal_year_number=567/26`, selected `Relacher`, and submitted the actual outtake form.
6. Browser output contained `Outcome was successfully created.`; the resulting animal URL was `/animals/8876/#nav-outtake` and the document response was HTTP 200.
7. Scratch MySQL linked the animal to outtake `b25b3cd2-39e5-4156-9d23-424d4fce38bd`, dated `2026-11-23 09:31:00`, type `Relacher`, while retaining both midnight feeding values. No Error 1292 occurred.

Final smoke checks after those writes still returned:

- animal `9742`: `Feeding from 09:00 - 18:00, every 07:00h (2 meal(s))`;
- animal `9110`: `Feeding from 10:00 - 17:00, every 06:00h (2 meal(s))`;
- `/feeding`: HTTP 200 with `9742` visible at `09:00` in its zone;
- browser page-error collection: empty.

The midnight write-path fixture was intentional scratch-only E2E data, not part of the migration before/after comparison.

---

## 2. Unknown login can render a Buffalo error page

**Status:** Closed
**Severity:** Medium — authentication remained fail-closed, but error presentation was broken.

### Observed behavior and root cause

An unknown login produced HTTP 404 and Buffalo's default `Not Found` page instead of the localized login form. Pop v6.4.1 wraps a missing row as `fmt.Errorf("mysql select one: %w", err)`. `actions/auth.go` recognized only `errors.Cause(err) == sql.ErrNoRows`; `Cause` does not traverse the standard-library `%w` chain. The miss therefore reached Buffalo, whose own `errors.Is` handling mapped it to a 404 page.

Pre-fix isolated production-mode requests with valid CSRF tokens and sessions established:

- unknown login: HTTP 404, Buffalo error body, and `mysql select one: sql: no rows in result set` in the log;
- known login with wrong password: HTTP 401 and the normal localized form;
- unknown-login 404 reproduced with all four language cookies.

### Executed implementation plan

1. Added `actions/auth_test.go` against the real `App()` stack, using CSRF tokens, a cookie jar, and MySQL fixtures.
2. Changed only the missing-row predicate in `actions/auth.go`:

   ```go
   errors.Is(err, sql.ErrNoRows)
   ```

   replacing `errors.Cause(err) == sql.ErrNoRows`.
3. Preserved HTTP 401, the existing `bad()` closure, generic unknown-user/wrong-password wording, the specific unapproved-account message, and propagation of genuine database errors.
4. Did not change routes, CSRF middleware, templates, translations, sessions, or successful-login redirects.

### Regression and browser evidence

The unknown-login regression failed before the fix with 404/Buffalo output and passed afterward with 401/localized form output.

Full-stack tests cover:

- unknown user and wrong password: generic HTTP 401 response, retained login, no Buffalo error markers, no authenticated session;
- unapproved user: HTTP 401 with `users.not_approved`, no authenticated session;
- valid approved user: expected redirect and authenticated navigation;
- genuine database errors: still propagated rather than mislabeled as invalid credentials;
- anonymous session state and retained login behavior.

Authenticated agent-browser E2E covered unknown-user and wrong-password submissions in `fr`, `en-US`, `de`, and `nl`. All eight credential-error POSTs returned HTTP 401, rendered the translated generic message, retained the entered login, and contained no Buffalo error page. Valid login/logout returned HTTP 302, authenticated navigation worked, and protected pages required authentication again after logout. A browser POST without a CSRF token returned HTTP 403.

A proposed Go assertion for CSRF 403 was removed rather than weakening application middleware or hard-coding a test-only bypass; the real browser request supplied the required 403 evidence instead.

Final smoke request at `2026-11-23 09:33:01 +01:00`:

- POST `/auth/` with `missing_final_20261123`: HTTP 401;
- URL remained `/auth/`;
- page contained `Invalid login/password` and the normal `Sign In!` form;
- entered login remained `missing_final_20261123`;
- server log recorded `status=401`, not a Pop/Buffalo 404;
- browser page-error collection was empty.

No template or translation changes were needed because all four locales already contained the required messages.

---

## 3. Cleaning status remains done after midnight without a current-day action

**Status:** Closed
**Severity:** High — staff could interpret a previous day's cleaning as current work.

### Observed behavior and root cause

The landing query used a rolling 24-hour window. At `00:05`, yesterday afternoon was therefore still marked done. The SQLite test explicitly pinned that rolling behavior, and equivalent MySQL boundary coverage was missing.

The original dump query at `2026-11-21 00:05` matched 110 in-care animals from 130 cleaning entries dated `2026-11-20`; the current-calendar-day predicate matched zero because no cleaning had occurred on `2026-11-21`.

The desired behavior is: a cage is done only when a `clean=1` action for that animal exists from local midnight through the actual current time. Previous-day and future-dated actions do not count. A real action at `00:28` today must count; reverting to a `CURDATE()+3h` heuristic would reintroduce the earlier night-shift defect.

### Executed implementation plan

1. Replaced rolling-window expectations with deterministic current-local-day tests in both SQLite and the normal MySQL suite.
2. Added `animalIDsCleanCageAt(tx, now)` in `actions/landing.go`; production calls it with `time.Now()`.
3. The helper computes local midnight with `time.Date(..., now.Location())` and applies both `c.date >= ?` and `c.date <= ?` while retaining `clean = 1` and per-animal mapping.
4. Bound both boundaries as formatted wall-clock strings:

   ```go
   dayStart.Format("2006-01-02 15:04:05")
   now.Format("2006-01-02 15:04:05")
   ```

   This detail was added after browser E2E exposed a second, real defect: care forms persist UTC-located values as unshifted wall-clock `DATETIME`s, while a bound non-UTC `time.Time` can be shifted by the MySQL driver and exclude a just-recorded cleaning.
5. Kept the four localized landing templates unchanged; they already render `table-success` only from the resulting animal-ID map.
6. Updated `actions/ACTIONS_DOCUMENTATION.md` and `docs/care-expert.md` to describe the current local calendar day rather than the last 24 hours.

### RED/GREEN and wall-clock debugging evidence

Before the fix:

- MySQL failed the yesterday-after-midnight, rolling-24-hour counterexample, future-date, and DST cases.
- SQLite failed when yesterday's `18:00` cleaning was evaluated at `00:05`.
- The first calendar-day predicate then made those initial cases pass.

During real UI care submission, a cleaning row existed in MySQL but the landing row was not green. A temporary reproduction returned bound count 0 while the equivalent `CURDATE()/NOW()` literal count was 1. The UI had stored `09:08 UTC` as wall-clock `09:08`, but a local `09:10 +01:00` bound value was shifted and excluded it. A UTC-form regression was added and observed failing before switching to wall-clock string bindings; both MySQL and SQLite then passed.

The deterministic suite now covers 11 MySQL cases and corresponding lightweight cases, including:

| Check time | Care record | Expected done |
|---|---|---|
| `2026-11-21 00:05` | `2026-11-20 18:00`, clean | false — exact rollover report |
| `2026-11-21 00:29` | `2026-11-21 00:28`, clean | true — valid night-shift action |
| `2026-11-21 00:05` | `2026-11-21 00:00`, clean | true — inclusive midnight |
| `2026-11-21 12:00` | `2026-11-20 12:01`, clean | false despite being inside rolling 24h |
| Current day | clean false or `NULL` | false |
| Current day | future-dated clean | false |
| Brussels `09:10` | UTC-located form value persisted as wall-clock `09:08` | true |
| Current day | another animal's clean | false for current animal |
| DST calendar day | current-day boundary records | calendar-day semantics, not rolling 24h |
| Exact now | clean timestamp equal to upper bound | true |

Targeted final lightweight check:

```text
CGO_ENABLED=1 GO_ENV=test go test -tags sqlite -count=1 ./actions -run 'TestAnimalIDsCleanCageCurrentLocalDay|TestListAnimalWithCleanCage_MapsIDsToTrue' -v
=== RUN   TestAnimalIDsCleanCageCurrentLocalDay
--- PASS: TestAnimalIDsCleanCageCurrentLocalDay (0.00s)
=== RUN   TestListAnimalWithCleanCage_MapsIDsToTrue
--- PASS: TestListAnimalWithCleanCage_MapsIDsToTrue (0.00s)
PASS
ok      creaves/actions  0.577s
```

The MySQL-only test is intentionally skipped under the SQLite tag and runs in the normal suite.

### Authenticated cleaning E2E

Using `/` on the isolated application without changing the host clock:

1. Animal `9110` had only a yesterday cleaning still inside the old rolling window. SQL confirmed old rolling count 1 and fixed current-day count 0; its landing row had no `table-success` class.
2. A real clean-care form created animal `8876`'s current-day record with note `E2E-CLEAN-TODAY-20261123`.
3. In all four locales, animal `8876` had exactly one green `table-success` row and control `9110` had none.
4. Final English three-way DOM check: today-clean `8876` green, yesterday-only `9110` not green, no-care `9742` not green.
5. At the original reproduction timestamp, the old rolling predicate returned 110 while the fixed current-day predicate returned 0.

Exact fixed-clock midnight and `00:28` behavior remains covered by deterministic MySQL/SQLite tests, as planned; the host clock was not changed.

---

## Integrated quality gates and final closure

Commands were run separately on final application/test HEAD `2923346` (the full race suite also includes all final test changes):

| Command | Result |
|---|---|
| `GO_ENV=test go test -count=1 -race -cover ./...` | **PASS**, 168.69s; `creaves/actions` PASS 165.307s, coverage 40.5%; all packages passed and no races were reported |
| `go vet ./...` | **PASS** |
| `staticcheck ./...` | **PASS** |
| `gocognit -over 15 .` | **Repository-wide pre-existing findings remain**; no function in the files changed by these fixes is reported after the migration-test refactor |
| `gocyclo -over 12 .` | **Repository-wide pre-existing findings remain**; no new changed-file hotspot was introduced |

The first full race run exposed four pre-existing time-dependent outtake tests returning 422 instead of 303. Their hard-coded January dates had become earlier than fixture intakes based on `time.Now().Add(-300*24*time.Hour)`. Commit `ddac529` changed only those fixtures to a relative valid date; targeted tests and the subsequent full suite passed.

The two repository-wide complexity commands exit 1 on existing unrelated hotspots, for example:

- `buildEventPayloadInto` (`actions/event_producer.go`): cognitive 109, cyclomatic 54;
- `syncStartupTable` (`grifts/startup_seed.go`): cognitive 105;
- `(AnimalsResource).Update` (`actions/animals.go`): cognitive 88, cyclomatic 55;
- numerous existing test and maintenance functions.

These are residual repository quality findings, not passing gates and not newly introduced regressions. They were not hidden, downgraded, or mass-refactored as part of three tightly scoped bug fixes. The new migration test's own cognitive 33 finding was fixed before closure.

### Final audit requirements

- Keep the generated `migrations/schema.sql` working-tree diff uncommitted and do not treat it as another bug, per `AGENTS.md` and the explicit session instruction.
- Do not deploy to a site without a verified backup. Already-damaged unrepaired feeding times require controlled restoration from a pre-migration backup.
- No UI template or translation change was necessary; all four supported locales were exercised for the affected views and workflows.
- Browser sessions `creaves-fix`, `creaves-auth`, and `creaves-clean` were closed; the isolated port-3003 process was stopped after final evidence capture.
