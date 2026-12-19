# REST API contract

## API

JSON fields use camelCase. All date-only keys are `YYYY-MM-DD`; week starts must be Mondays. Timestamp fields use RFC3339/ISO8601. UUID comparisons for workout and exercise identities are case-insensitive.

| Method/path | Body / response |
|---|---|
| `GET /v1/config?platform=ios\|android` | Public `{issuer,clientID,scopes}`; omitted platform preserves iOS |
| `GET /v1/profile` | `{id,timezone}` from verified identity |
| `GET /v1/template` | `{revision,days,plannedMuscleVolume}` with seven weekday entries |
| `PUT /v1/template` | `{expectedRevision,requestID,days}` → template |
| `GET /v1/cycle` | `{revision,document:{version:1,plan:null\|{id,startWeek,timezone,repeats,weeks}}}` |
| `PUT /v1/cycle` | `{expectedRevision,requestID,document}` → cycle record |
| `GET /v1/saved-templates` | `{revision,document:{version:1,templates:[]}}` |
| `PUT /v1/saved-templates` | `{expectedRevision,requestID,document}` → saved templates record |
| `GET /v1/creatine/{date}` | `{revision,document:{version:1,date,takenAt:null\|timestamp}}` |
| `PUT /v1/creatine/{date}` | `{expectedRevision,requestID,document}` → creatine record |
| `GET /v1/home-weeks/{weekStart}?timezone=Europe/Moscow` | Independent home week, same read shape as a gym week, `schedule:read` |
| `GET /v1/weeks/{weekStart}?timezone=Europe/Moscow` | `{weekStart,timezone,revision,workouts,plannedMuscleVolume}` |
| `PUT /v1/weeks/{weekStart}` | `{expectedRevision,requestID,timezone,workouts}` → week |
| `POST /v1/weeks/{weekStart}/move` | `{expectedRevision,requestID,workoutID,plannedDate}` → week |
| `POST /v1/weeks/{weekStart}/rest` | `{expectedRevision,requestID,workoutID,exerciseID,restSeconds,restAfterExerciseSeconds}` → week |
| `GET /v1/active` | `{revision,state}`; absent state is `null` |
| `PUT /v1/active` | `{expectedRevision,requestID,state,removedSetIDs?}` → active record |
| `POST /v1/active/rest` | `{expectedRevision,requestID,sessionID,exerciseID,restSeconds,restAfterExerciseSeconds}` → active record |
| `POST /v1/active/skip` | `{expectedRevision,requestID,sessionID,exerciseID,isSkipped}` → active record |
| `GET /v1/history` | `{sessions:[]}` |
| `PUT /v1/history/{sessionID}` | `{requestID,session,removedSetIDs?}` → immutable finished session |
| `GET /v1/history/{sessionID}/recovery` | `{session,version}` for an existing finished workout |
| `PUT /v1/history/{sessionID}/recovery` | `{requestID,expectedVersion,session}` → `{session,version}` |
| `GET /v1/protein/{date}` | `{date,revision,morningTakenAt?,eveningTakenAt?}` |
| `PUT /v1/protein/{date}` | `{expectedRevision,requestID,morningTakenAt?,eveningTakenAt?}` → protein record |
| `GET /v1/nutrition/catalog` | Public versioned food and recipe catalog, without authentication |
| `GET /v1/nutrition/days/{date}?timezone=Europe/Moscow` | `{revision,document,totals}`; timezone initializes only an absent day |
| `PUT /v1/nutrition/days/{date}` | `{expectedRevision,requestID,document}` → day with server-computed totals |
| `GET/PUT /v1/nutrition/goals` | Versioned goal collection, record/write envelope below |
| `GET/PUT /v1/nutrition/recipes` | Versioned own-recipe collection, record/write envelope below |
| `GET/PUT /v1/nutrition/preferences` | Versioned favorite-ID lists, record/write envelope below |

`GET /v1/exercises?query=&muscle=&equipment=&limit=20&offset=0` returns
`{catalogVersion,total,limit,offset,muscles,equipment,exercises}`. Limit is 1–100;
offset is nonnegative. Search matches Russian names (including ё/е), English aliases,
and resolved muscle/equipment labels. Filters combine with AND; a muscle may be primary
or secondary. `GET /v1/exercises/{uuid}` returns `{catalogVersion,entry}` or 404.
Both routes require `schedule:read`. MCP exposes the same data through read-only
`search_exercises` and `get_exercise`; their results wrap the catalog response in `result`.

The separate bundled catalog is embedded from `internal/service/exercise-catalog.json`;
it is the authoritative source for client exports. Clients pin its Git revision and SHA-256 in `catalog.lock.json`. It contains 58 Russian
entries, preserving the original 12 UUIDs, with 78 wger videos and 11 external author
references. Native videos stream from their licensed source URLs; external references
open the original author page. Each carries its own rights and source attribution.
Optional root `exerciseIDAliases` maps a saved UUID to one canonical exercise UUID. Alias
IDs are unique, cannot collide with canonical IDs and must target a canonical entry directly;
chains and cycles are rejected. Detail lookup and planned volume resolve aliases case-insensitively;
search still lists only canonical entries. This does not migrate or rewrite any saved UUID, cue or
personal exercise snapshot. Alias tables contain identities only, never private program text.

Video `playback:"external"` means an HTTPS author watch page, opened externally rather than passed
to a native media player. Missing playback preserves legacy native-video behavior; other values
are rejected. External references do not assert a Creative Commons redistribution license and
must not be downloaded or republished. All nonempty catalog web URLs use HTTPS without credentials.

Catalog metadata does not extend the persisted five-field `Exercise` snapshot. Active
sessions and history are never hydrated or rewritten from newer catalog entries.

All template/week read and write responses add `plannedMuscleVolume` without storing it
in PostgreSQL. The summary has `catalogVersion,totalSets,muscles,unmappedExerciseCount,
unmappedSets,unmappedExercises`. Each muscle has `id,name,directSets,indirectSets,weightedSets`:
weighted sets are direct sets plus 0.5 times indirect sets. Muscle membership is deduplicated
per exercise, with primary winning over secondary. Unknown/custom IDs remain explicitly
unmapped; names are never guessed. These are planned set estimates, not measured physiological
load or completed workout totals.

Schedule routes require `schedule:read` or `schedule:write`; active/history/protein/creatine routes require the corresponding `workout:*` scope. Empty template reads contain seven empty days; empty week/protein reads return revision zero without writing records.

Every mutable resource has a separate revision. Writes use an expected revision and UUID request ID. PostgreSQL serializes owner mutations transactionally and records idempotent results atomically with the update. A stale revision returns HTTP 409 with `{error:{code:"revision_conflict",message,currentRevision}}`; it never silently overwrites a newer state. Reusing a request ID for a different operation is rejected. One scheduled workout per day is supported; moves remain within the selected week and an occupied target returns 409.

Calendar edits do not rewrite active or completed workout snapshots. Skipping an active exercise preserves completed sets and incomplete drafts; skipping an already completed exercise is rejected. Unskipping selects that exercise again. Rest-setting changes preserve an already running timer. Appending history does not clear active state: clients upload history first, then explicitly clear active state with its own CAS. Finished sessions accept identical replays and reject changed content.

### Home workouts

`WorkoutSession.location` is optional. The value `"home"` identifies a standalone home workout. Gym sessions, including legacy sessions and workouts started directly from a template, omit this field. Clients must not infer location from a date, title, exercise or missing schedule link. A home workout omits `scheduledWorkoutID`, `plannedDate` and `context`. It can include supersets under the existing structure rules.

Each calendar allows one planned workout per date, so home and gym can share a date. A user can finish multiple distinct sessions on the same day, each with a fresh UUID. Only one session is active at a time. Location is preserved by rest and skip commands. Changing it for the same UUID in active state, when appending history against matching active state, or during explicit history recovery returns HTTP 409 `upgrade_required`. Immutable history and explicit discard rules remain unchanged.

Deploy the backend before enabling the home calendar on iOS. Android may ignore location when displaying sessions and cannot safely edit a home session. No new scopes or SQL migrations are required.

### Home calendar

`GET /v1/home-weeks/{weekStart}` reads the authenticated owner’s independent `home-week/YYYY-MM-DD` document. An absent week returns revision 0 with an empty list without creating a record. The Monday through Sunday dates must be within 1900–9999. The first creation fixes the IANA timezone. Each date allows one home booking and one independent gym booking. Use the same workout, exercise, rest and superset validation as gym weeks, omitting `context`. Supersets set the sticky `structureVersion: 1` marker.

Writes use the [home MCP commands](../internal/mcp/README.md) with `schedule:write`, the home revision and a UUID request ID. Move and edit target an existing booking UUID. Moves stay within the week and cannot replace another home booking. The REST endpoint is read-only. Gym writes from iOS 1.7.20 and Android cannot overwrite the home document. A phone starts a separate editable home session snapshot. Moving or removing a booking never rewrites an active session or history.

### Explicit workout history recovery

Read the current finished workout and its opaque `version` with `workout:read` before offering a recovery choice. After explicit confirmation, send the replacement with the same session UUID, that version as `expectedVersion`, a new UUID `requestID`, and `workout:write`. The token subject identifies the owner. The operation requires a valid finished snapshot and preserves its structure version. It returns `404` when the owner's record is absent and `409 revision_conflict` when the reviewed copy changed. Retrying an unknown result uses the same request ID and body. A receipt from an earlier recovery does not change the current copy.

Recovery atomically saves the previous server JSON under `history-recovery/<sessionID>/<requestID>` in owner-scoped training resources and updates one row in workout history. The regular history upload stays append-only. Active workouts, schedules, other history rows and OAuth scopes are unaffected. Older clients keep their local copy on seeing a changed history entry and may report a conflict. Release the endpoint before using the iPhone recovery controls.

## Saved week templates and creatine

`/v1/saved-templates` uses `schedule:read/write` and the separate storage key
`saved-templates`. Its document is `{version:1,templates:[{id,name,days,structureVersion?}]}`.
Up to 20 snapshots are supported, with unique UUIDs, nonblank names of at most 80
Unicode scalar values, and exactly seven unique weekdays per snapshot. Days use
the same exercise, context and superset rules as `/v1/template`; cycle references
are forbidden. `structureVersion:1` is required for structure metadata. An empty
collection is `templates:[]`, not null. The existing `/v1/template` remains the
current editable base; applying a snapshot is an explicit client action updating
that resource. Saving, updating or deleting a snapshot does not change the current
base, cycle, materialized weeks, active session or history. Applying a snapshot
changes only the base; new weeks still follow an enabled cycle.

`/v1/creatine/{date}` uses `workout:read/write` and a separate `creatine/YYYY-MM-DD`
resource per owner and day. The document is `{version:1,date,takenAt}`; its date
must match the path. `takenAt` is one optional RFC3339 timestamp, with explicit null
for undo; no dose, meal, morning/evening counters or nutrition totals are implied.
An absent day returns revision zero with `takenAt:null` without creating storage.
The iPhone keys new marks by the training calendar timezone and refreshes today's
mark from the server. The daily local reminder has its own opt-in preference and
notification ID; enabling it does not enable protein reminders.

Both resources use the existing owner isolation, revision/CAS and idempotent
request receipts, without a SQL schema change. Clients persist the exact pending
requestID, expectedRevision and payload before sending, retry an unknown outcome
with that same request, and queue later edits after acknowledgment. Conflicting
local and server documents require explicit selection with backups of both sides.
Invalid or future stored document versions cannot be cleared by an older write.
The additions are independent of the existing template/protein endpoints, so
Android clients continue using those contracts without modification. Deploy the
compatible backend before distributing an iPhone build using these endpoints.

## Workout timing

`WorkoutSession.timing` is optional. Missing timing in legacy active workouts and history remains unknown; the server does not reconstruct exercise or rest durations from configured rest settings. New timing has `{version:1,trackedFrom,intervals:[...]}`. Each interval contains a UUID `id`, `kind` (`exercise`, `rest`, `other`), `startedAt`, optional `endedAt`, and a session-owned `exerciseID` for exercise/rest. Rest intervals additionally require `restKind` (`betweenSets` or `betweenExercises`) and their captured `restDeadline`.

The active phone (iOS or Android) is the measurement authority. MCP skip/unskip/rest commands preserve timing fields unchanged, even if the phone is offline or an open rest deadline has expired. A cloud command remains `pending_sync`; the phone settles its own old context before applying that command. The server must not fabricate exercise transitions using its receipt time.

The validator accepts gaps, explicit empty interval arrays and zero-length closed intervals. Intervals must be ordered, unique, nonoverlapping, no earlier than `trackedFrom`, and within the session's bounds. Only the final interval of an active session may remain open. Finished history requires all intervals closed. Recorded rest cannot extend past its captured deadline; the deadline itself may extend past a manually finished session. There are no persisted duration counters to double-count. Legacy clients cannot remove already recorded timing from the same active session: such a write returns HTTP 409 `upgrade_required`. Clearing active state and immutable-history behavior remain unchanged.


## Repetitions in reserve

Each `LoggedSet` optionally includes integer `repsInReserve`: `0` means failure, `1`–`4` are remaining repetitions, `5` means five or more, and `-1` explicitly removes an assessment. An absent field or JSON null means a legacy or never-assessed set; it must not be interpreted as zero. Values outside `-1...5` are rejected for completed sets and drafts. Effort does not change volume, repetition validation or timing.

For the same active session, omitting a previously present effort field returns HTTP 409 `upgrade_required`. Removing its entire set without an explicit removal intent has the same protection. A supporting client clears an assessment with `-1`. MCP rest/skip commands preserve the field. History append checks the matching active session under the same owner transaction lock and rejects legacy omission before inserting a finished snapshot. Existing completed history remains immutable, and identical retries remain idempotent. Explicitly clearing active state is still allowed for discard and after a successful history upload.

Android has no effort UI in this release. Legacy clients can read the optional field but cannot replace an assessed active session or finish it after discarding the field; use an updated iOS client for that session.

## Explicit unfinished-set removal

Active and history writes optionally carry `removedSetIDs`: at most 600 distinct UUIDs, case-insensitive, absent from the submitted session. A nonempty list requires a non-null active state. The list records the user's explicit removal of unfinished sets; it does not clear assessments on retained sets. The server compares the matching previous active session under its owner lock. A listed set that was unfinished may be absent even if it had an assessment; a listed set already completed on the server returns HTTP 409 `set_removal_conflict`. The write is rejected as a whole. CAS, owner isolation, request-ID replay and history immutability still apply.

IDs unknown to the current server snapshot are accepted because creation and deletion may both happen offline, or the deletion may already have reached active state before history upload. Clients must persist intents atomically with local removals and include them when finishing offline, even after an earlier active upload succeeded. Clear finished-session intents only after confirming the same history snapshot on the server. Do not infer consent from missing sets in older archives. This metadata belongs to write envelopes; active/history responses and stored session snapshots have no new fields. Deploy the supporting backend before releasing the new client. Clients that omit the list retain the existing protection.

## Training cycle and superset structure

`GET/PUT /v1/cycle` use `schedule:read/write` respectively and the existing owner/CAS/request-ID protocol. An absent cycle returns revision 0 and `{version:1,plan:null}`. A plan has UUID `id`, Monday `startWeek`, explicit IANA `timezone`, boolean `repeats` and 2–12 weeks `{id,days}` with seven weekdays each. Dates, including the last week, stay within 1900–9999. PUT `{version:1,plan:null}` explicitly removes it without resetting revision. Cycle edits never change template, calendar weeks, active state or immutable history. The resource uses existing JSON storage; no SQL change.

Template and week records/write envelopes, and each `WorkoutSession`, optionally contain `structureVersion:1`. Missing/0 preserves legacy serialization and request hashes. `TrainingDay`, `ScheduledWorkout` and `WorkoutSession` may contain `context:{variant,loadType,difficulty,cycle?}`. Variant is empty or `A/B/C`, load type `regular/heavy/light/deload`, difficulty `unspecified/easy/moderate/hard`. The optional cycle reference is `{cycleID,weekID,weekNumber}` (UUIDs, number 1–12) and is allowed only in materialized calendar workouts/sessions, not in template or cycle source days. References remain valid snapshots when the current cycle changes or is removed; they are not joined against the latest plan. Actual effort/timing is never inferred from these planned labels.

Planned days/workouts may have `supersets:[{id,exerciseIDs,restSeconds}]`: up to 25 groups of 2–4 ordered `PlannedExercise.id` members belonging to that day, each card in at most one group, equal member set counts and round rest 0–600 seconds. Existing exercise rest values remain available for standalone sets.

Sessions may have `supersets:[{id,exerciseIDs,restSeconds,isClosed,rounds}]`: up to 50 records of groups with 2–4 ordered `SessionExercise.id` members and rest 0–600. Rounds are `{id,ordinal,setIDs}`: 1–600 rounds per group, unique UUIDs, strictly increasing ordinals 1–600 and one nullable UUID slot per member. Non-null references must exist and be unique across all groups/rounds. A round uses distinct physical exercise cards. Unfinished sets must belong to the current member at their slot; completed links may refer to an earlier retained replacement source. Empty rounds are rejected. Cards cannot belong to multiple open groups. A closed group retains only completed links; underlying unfinished sets/drafts are preserved outside the group.

Once a record/session uses structure version 1 it cannot downgrade to 0, even after explicitly clearing metadata; old clients attempting a full replacement receive 409 `upgrade_required`. A future version receives the same error, invalid stored structure returns 500 `invalid_resource` and is not overwritten. Narrow rest/move/skip commands preserve structure. Skip closes a group if fewer than two unskipped members remain, retaining completed links and removing only pending links/empty rounds. Unskip does not reopen it. Completed links must retain physical source card/exercise, group, round UUID, ordinal and slot, otherwise 409 `superset_conflict`; the same guard runs when appending history against matching active state inside the owner transaction. Explicit active-state discard remains available. Legacy sessions without metadata still serialize without any new keys. Android code and OAuth configuration are unchanged. Deploy the backend before the new client.

Full model, replacement/closure rules and validation scope: [training cycle contract](TRAINING-CYCLES-CONTRACT.ru.md).

## Nutrition documents

The MCP adapter exposes owner-scoped reads for the catalog, own recipes, day and goals, and narrow `create_nutrition_recipe`, `update_nutrition_recipe`, `delete_nutrition_recipe`, `log_nutrition_entry` commands. They use the same nutrition resources, validation, CAS/requestID and `workout:read/write` scopes as REST. Recipe editing retains the recipe UUID and changes only the identified recipe. Editing and deletion preserve saved diary snapshots; logging appends one entry and preserves an existing day's goal/timezone. See [MCP contract](../internal/mcp/README.md#рецепты-и-дневник-питания). No new REST routes or SQL schema are needed.

The public catalog embeds `internal/service/nutrition-catalog.json` unchanged in meaning: `formatVersion`, `version`, `foods`, `recipes`, `recipeAttribution`. It contains no owner data. All private nutrition GETs require `workout:read`, PUTs require `workout:write`; using these existing scopes was explicitly chosen by the user. Owner comes only from the verified bearer subject. Android and OAuth configuration are unchanged. Private JSON responses use `Cache-Control: no-store`.

Each private resource returns `{revision,document}`; day responses also add `totals`. PUT takes `{expectedRevision,requestID,document}`. Initial revision is 0; every document has `version:1`. Future formats return 409 `upgrade_required`. Invalid stored documents return 500 `invalid_resource` and cannot be overwritten. Writes use the existing owner transaction lock, CAS, request-ID replay and audit. Unknown JSON fields, extra JSON objects and bodies above 2 MiB are rejected. Per-item limits do not override the total body limit.

Day example (all four numeric nutrient fields are mandatory; absent/null is not zero):

```json
{
  "expectedRevision": 0,
  "requestID": "00000000-0000-4000-8000-000000000010",
  "document": {
    "version": 1,
    "date": "2026-10-31",
    "timezone": "Europe/Moscow",
    "goal": null,
    "entries": [{
      "id": "00000000-0000-4000-8000-000000000001",
      "meal": "breakfast",
      "grams": 10,
      "food": {
        "name": "Оливковое масло",
        "per100Grams": {"energyKcal": 884, "proteinGrams": 0, "fatGrams": 100, "carbohydrateGrams": 0},
        "origin": {"kind": "catalogFood", "id": "usda-171413", "catalogVersion": "2026.10.31.2"}
      }
    }]
  }
}
```

The returned `totals` has `energyKcal:88.4`, `proteinGrams:0`, `fatGrams:10`, `carbohydrateGrams:0`. It is computed from snapshots, never accepted from the client or recomputed from a newer catalog. Source energy is not replaced with 4/9/4. `origin.kind` is `catalogFood`, `catalogRecipe`, `ownRecipe` or `manual`. Catalog origins require ID and catalog version; foods use canonical positive `usda-{fdcID}`. Own recipes require a UUID and empty catalog version. Manual origins have empty ID/version. Historical catalog IDs/versions are not resolved against current food values, preserving old snapshots.

Days have up to 100 entries and valid dates from 1900 through 9999. The date must match the route. Meals are `breakfast/lunch/dinner/snack`; entry IDs are unique UUIDs. Mass is `(0,100000]` grams of edible food. Per 100 g, energy is 0–1000 kcal and each macro 0–100 g, with macro sum at most 101 g to allow source rounding. All numbers must be finite. `entries:[]` explicitly removes food; null/missing arrays are rejected. A cleared day retains its revision, protecting it from stale restoration. Initial GET timezone defaults to UTC if omitted; querying an existing day never changes its timezone.

A day's optional `goal` is a snapshot `{id,effectiveFrom,timezone,target}`. Target uses the four nutrient field names above, with energy `(0,20000]` kcal and macros 0–3000 g; these are technical input limits, not recommended intakes. The effective date must not be later than the day. After the first write, a day keeps its goal snapshot (including null) and timezone: changes return 409 `nutrition_goal_immutable` or `nutrition_day_immutable`. Entries remain editable with CAS. Editing/removing recipes or global goals never rewrites saved days.

Other document bodies:

- Goals: `{version:1,goals:[]}`, up to 100 `{id,effectiveFrom,timezone,target}` items with unique UUIDs and effective dates.
- Recipes: `{version:1,recipes:[]}`, up to 100 items. Each has UUID `id`, `name` (1–200 characters), `category` (`breakfast/main/salad/snack`), `minutes` (1–1440), positive `servings` up to 1000, positive `preparedWeightGrams` up to 100000, 1–50 `ingredients` and 1–30 `steps`. An ingredient is `{id,grams,food}` with its own UUID and the snapshot shape above. Steps contain 1–2000 characters. Server validates total/serving/ready-weight calculations; source nutrients remain unchanged when water changes ready weight.
- Preferences: `{version:1,favoriteRecipeIDs:[],favoriteFoodIDs:[]}`. At most 500 combined IDs, each nonempty and at most 200 characters, without surrounding whitespace. Lists are unique within each kind. Unknown historical/future IDs are retained.

To delete a goal, own recipe or favorite, PUT the explicit new collection with current revision and a fresh request UUID. A retry keeps its exact request ID/body/revision. Replaying an older successful write after deletion returns the original receipt without changing current data; clients must not downgrade local state from that older receipt. Recipe ingredients and diary foods store snapshots; no write infers consumed nutrition from protein-reminder marks. Nutrition uses the existing `training_resources` namespace, requiring no SQL migration.
