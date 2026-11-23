# Care Expert integration validation — feeding, authentication, and clean-cage fixes

Date: 2026-11-23
Target: `feature/next-creaves` at `14108d6`, merging `feature/depupdate` at `12ea5d3`

This is target-branch evidence, separate from the earlier `feature/depupdate` run in
`2026-11-feeding-migration-auth-cleaning.md`. The old `/feeding` list and editable legacy
feeding form do not exist on this branch. Here, `/feeding` redirects to Care Expert and
preserved legacy columns are consumed by `legacyFeedingSchedule`.

## Semantic merge decisions

- Kept the target's existing `1970-01-01` invalid-date sentinel and independent per-column
  `CASE` repair. Both boundaries retain their own time-of-day; valid companions and genuine
  `NULL`s remain unchanged. The date component is not feeding data.
- Kept the final `20261121175500_restore_null_animal_feeding_windows` migration as an
  intentional `SELECT 1` no-op. It cannot invent a `07:00–22:00` window.
- Adapted the migration regression test to the real Care Expert consumer. Seven cases assert
  both stored values and exact converted slots; the retired `FEEDING_SQL` was not restored.
- Kept legacy feeding fields frozen and protocol plans authoritative. No Care Expert
  ownership, marker, conversion, or plan-editing behavior was replaced by the older branch.
- Applied the standard-error-chain login fix and the current-local-day clean-cage query
  directly; both defects existed unchanged on the target.
- Left the generated `migrations/schema.sql` replay diff unstaged and out of the merge.

## Isolated supplied-dump replay

Source: `/Users/muaddib/dev/creaves.project/creaves-db-2026-11-21.gz`
SHA-256: `246ceff2232cc79d8e8f242997d7c78a931819a02b133cd94bc4cfe48040d585`
`gzip -t`: passed.

The successful replay used only the new scratch database
`creaves_next_merge_20261123_1013`, created with the MySQL server's native default
collation. No production, development, normal test, or site database was used.

An earlier new scratch, `creaves_next_merge_20261123_1015`, was created with an explicit
`utf8mb4_unicode_ci` collation. That non-default setup caused an unrelated collation error
in `20260912120000_add_outtaketype_code`; it was abandoned, not patched or reused. A fresh
database and the unchanged migrations were then used for the successful replay.

- Applied 70 migrations successfully.
- Repeated migration command: `Migrations already up to date, nothing to apply`.
- Animals checksum before and after that repeat: `61034242`, unchanged.
- All 11 null-safe comparisons reported **0 discrepancies**:
  animal IDs; diet/force-feed/period; start time; end time; nullness; originally valid full
  datetimes; exact 1970 start rebasing; exact 1970 end rebasing; remaining invalid dates;
  non-original default windows; and legacy-eligible feeding IDs.
- Independent counts: 10,529 animals, 6,767 rebased starts, 6,767 rebased ends,
  98 active feeders, and 98 legacy-eligible feeding IDs.
- Examples after replay: animal 8876 retained `12:00–12:00`, animal 9110 retained
  `10:00–17:00`, and animal 9742 retained `09:00–18:00`, all on `1970-01-01`, with diet,
  period, and force-feed unchanged.

Artifacts:

- `/tmp/creaves-next-merge-replay-migrate-1013.out`
- `/tmp/creaves-next-merge-replay-repeat.out`
- `/tmp/creaves-next-feeding-validation-1970-20261123.out`

The comparison ran before browser fixtures added cleaning rows to animal 10460. No animal
feeding field was edited during browser validation.

## Care Expert read-only validators

Immediately after schema migration, before startup conversion, the validators accurately
reported missing converted plans. The isolated application was then booted normally; its
startup log reported 129 feeding plans and 29 treatment plans created, with zero uncovered
feeding animals and zero repairs required.

Fresh read-only runs after boot:

```text
feeding validation — animals considered 129: OK 129, repaired 0, created 0, retired-stale 0, zombies retired 0, missing 0, human-only 0
VALIDATION: PASS

treatment validation — series 30, plans 29: OK 29, missing 0, inactive 0, orphans 0
VALIDATION: PASS
```

Artifacts: `/tmp/creaves-next-validate-feeding-after-boot.out` and
`/tmp/creaves-next-validate-treatments-after-boot.out`.

## Authenticated browser validation

The merged application ran on `http://127.0.0.1:3004`, connected only to the successful
scratch database. The fixture-only admin reset task created `admin/admin` in that scratch.
Browser assertions used rendered text, DOM selectors, URLs, and HTTP statuses in the server
log. Page-error collection was empty.

### Authentication

Unknown-user and wrong-password submissions were each exercised in `en-US`, `fr`, `de`,
and `nl`. All eight POSTs returned HTTP 401, retained the entered login, rendered the normal
localized login form, and did not render Buffalo's error page.

| Locale | Rendered generic error |
|---|---|
| `en-US` | `Invalid login/password` |
| `fr` | `Login / mot de passe invalide` |
| `de` | `Ungültiger Benutzername/Passwort` |
| `nl` | `Ongeldige gebruikersnaam/wachtwoord` |

A valid Dutch login returned to `/` with authenticated navigation. Logout rendered
`Sie wurden abgemeldet!` after switching to German; a subsequent protected Care Expert URL
redirected to `/auth/new` and rendered the localized sign-in requirement.

### Care Expert feeding and frozen legacy fields

In every locale, `/feeding` redirected to `/care_plan?kind=feeding`. The feeding tab rendered
real protocol rows rather than the retired legacy list.

Animal 9742's edit form displayed its actual converted slots `09:00, 16:00` and original diet
in all locales:

| Locale | Summary title | Protocol management link |
|---|---|---|
| `en-US` | `Feeding protocol` | `Manage in the Protocol tab` |
| `fr` | `Protocole d'alimentation` | `Gérer dans l'onglet Protocole` |
| `de` | `Fütterungsprotokoll` | `Im Reiter „Protokoll“ verwalten` |
| `nl` | `Voederingsprotocol` | `Beheren in het tabblad Protocol` |

The same forms contained zero `AnimalFeedingStartTime`, `AnimalFeedingEndTime`, or
`AnimalFeedingPeriodHourMinute` inputs. Animal 9110 displayed `10:00, 16:00`; animal 8876
displayed the single `12:00` slot. The protocol tab links pointed to the corresponding
animal `#nav-plan` fragment. The separate crafted-parameter regression test also passed,
so the absence of form inputs is not the only write-path protection.

### Current-day cleaning

Scratch-only fixtures were added to animal 10460 (`2151/26`) after migration comparison:

1. A `clean=1` care dated the previous day at `23:59` did **not** give its landing row
   `table-success`; the row was present, but the green-row selector count was zero.
2. Adding a `clean=1` care on the current local date at `00:00:01` produced exactly one
   matching green row. This was checked in `nl`, `en-US`, `fr`, and `de`.

The MySQL boundary tests additionally cover midnight inclusion, previous-day exclusion,
future-row exclusion, actual-now exclusion, and DST/wall-clock boundaries.

## Automated checks

Passed on the merged target:

- Seven migration/Care Expert preservation cases.
- Unknown-login, wrong-password, and valid-login action tests.
- All current-local-day cleaning MySQL cases and SQLite cleaning tests.
- Care Expert converter round-trip, legacy repeat-form, crafted-parameter freeze, and
  four-locale frozen-form tests.
- `go vet ./...`.
- `git diff --check` and `git diff --cached --check`.
- All packages other than `creaves/actions` in both the normal full suite and
  `go test -count=1 -race -cover ./...`; no race was reported.

One unrelated target baseline remains red. `TestCarePlanPhase0bDOMEquivalence` first required
Webpack's fingerprinted assets. After `yarn install --frozen-lockfile && yarn build`, its only
remaining diff was the observation fixture's day badge: the baseline says `yesterday`, while
its `now - 2 hours` fixture was on the current day at the run time. The unmerged target
`14108d6` failed with the exact same diff. The baseline was not re-recorded or weakened.
Consequently, neither full-suite command is claimed green; this is a pre-existing,
wall-clock-dependent target test failure, not a regression from these fixes.

Outputs: `/tmp/creaves-next-full-built-20261123.out`,
`/tmp/creaves-next-race-cover-20261123.out`, and
`/tmp/creaves-next-baseline-phase0b.out`.

The browser session and isolated port-3004 server were closed after evidence capture. The
scratch databases were retained for audit; no site data was modified.
