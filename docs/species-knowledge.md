# Species knowledge is the report

Store each end-of-turn report as an ordered collection of **report facts** in SQLite.
The report is the readable presentation of those facts.
The position page, map, searches and historical views query the same facts.
There is no second knowledge database to synchronize and no need to parse rendered prose.

For a single turn, the facts disclose exactly what the species' report discloses.
Knowledge **as of** a turn is what can be learned from that species' released reports through that turn.
A search can organize those reports differently, but cannot add information from the world, another species or a later turn.

## Producing a report

1. When a rule discloses something, record the values as disclosed at that instant for the receiving species.
   A scan before production must retain the pre-production measurement.
   A visit flag alone does not imply a scan.
2. At the end of processing, add the report's status, holdings, sightings, messages, events, instructions and order template.
   Include setup disclosures on turn 0.
   Keep GM diagnostics and undisclosed engine state outside the report.
3. Assemble one ordered fact set per species.
   Freeze the visible labels, precision, redactions and text needed to reproduce it.
   A renderer receives only this set and its format version.
   Rendering cannot advance the game, draw random numbers or consult other reports.
4. Preview the candidate for the GM.
   Release the approved set atomically with the turn.
   A stored text copy may preserve the exact original bytes, but it is a derivative of that same set, never independently edited.

## Proposed SQLite representation

`turn_reports` identifies a report by `(game_id, species_id, eff_turn)` and records its format version.
`report_facts` holds one row per ordered disclosure within that report.
Candidate rows live with the working run until publication.
The following illustrates the released side; see [data model](data-model.md) for ownership.

| Field                               | Meaning |
| ----------------------------------- | ------- |
| `game_id`, `species_id`, `eff_turn` | Composite foreign key to the recipient's report. |
| `ordinal`                           | Stable order within the report, including repeated messages and sightings. Unique within that report. |
| `kind`                              | Typed disclosure such as `planet.mining_difficulty`, `ship.sighting` or `message.received`. |
| `subject_key`                       | Species-visible identity where the rules permit tracking a subject. Omit for anonymous or unlinked facts. |
| `eff_seq`                           | Zero-based disclosure sequence for a repeated measurement of the same subject and kind in this species' turn. |
| `value_int`, `value_text`           | The fact's main value, in the unit its format defines for the kind. |
| `detail`                            | The fact's other typed fields as a JSON object, such as a scan's coordinates or a message's sender. Null when the kind has none. |

`ordinal` controls presentation.
`eff_seq` resolves successive values of one fact, even if report sections display them in a different order.
Enforce uniqueness for measurements on `(game_id, species_id, subject_key, kind, eff_turn, eff_seq)`.
Preserve every event, even identical ones.
A correction replaces invalid candidate evidence; a superseded mistake must not survive as a disclosure.

Store only the information the report actually gives.
For example, if a ship is shown as `???`, do not include a hidden ship identifier that makes it trackable across reports.
A measurement displayed to two decimals does not carry extra precision.
Internal keys and ordering metadata are not player data.

## Example: mining difficulty

Species 7 receives a scan of Gamma IV on turn 8 reporting 2.33.
The world changes on turn 9.
A later atmospheric scan discloses no mining value.
Only a new report on turn 14 discloses 2.58.
Store the engine's integer hundredths, 233 and 258, in the two corresponding measurement rows.

| As of turn | Mining difficulty in that turn's report | Last reported value | Source report |
| ---------: | --------------------------------------- | ------------------- | ------------- |
|          7 | None | Unknown | None |
|          8 | 2.33 | 2.33 | Turn 8 |
|         12 | None | 2.33 | Turn 8 |
|         14 | 2.58 | 2.58 | Turn 14 |

On turn 12 show **2.33, last observed on turn 8**.
Never say whether the value is still correct.
Opening the original turn 12 report must not insert the old measurement into it.
Rereading turn 8 after turn 14 must still yield 2.33.

For a released report, select its rows by exact game, species and turn, ordered by `ordinal`.
For last-known mining difficulty, use the following read over released facts after checking assignment and the requested turn bound:

```sql
SELECT eff_turn, value_int
FROM report_facts
WHERE game_id = :game_id AND species_id = :species_id
  AND subject_key = :planet_key AND kind = 'planet.mining_difficulty'
  AND eff_turn <= :as_of_turn_no
ORDER BY eff_turn DESC, eff_seq DESC
LIMIT 1;
```

No row means unknown.
An unrelated atmospheric measurement cannot erase the mining value.
A ship sighting is evidence for that turn, not proof of continued presence.
Distinguish a reported empty scan from no scan.
Show historical sightings with their source turn.

## Security and repeatability checks

- Resolve the game and species through the effective account's assignment.
  Reject unreleased turns and other assignments on every route, including search, exports and direct report links.
  Scope caches the same way.
- Render a report with world access unavailable.
  Repeat after changing the world and rendering other species in a different order.
  The same format version and facts must yield identical bytes.
- Check both directions against a known report: every disclosure is queryable, and every player-facing game fact is traceable to released report content.
  Exercise anonymous sightings, partial scans and duplicate events.
- Rewind a stage that revealed a planet.
  Its discarded scan must not survive in the preview, final report, search or history.

`fh`'s renderer consults the world and carries a field-distortion flag from one species' report into the next.
Far Horizons resolves visible names while it prepares each species' facts and never gives the renderer another species' data.
The [disclosure map](disclosure-map.md) lists every kind, how each report section is prepared, and the one approved difference from `fh`'s reports.

## Formats

A report records its format, and the format fixes its kinds and their rendering.
`synthetic-1` reports, released before Phase 7, keep their facts and bytes and still feed knowledge.
`fh-1`, written by the `synthetic-2` engine and later by the Far Horizons engine, renders fh's report layout.
Knowledge reads both: last-known values by kind and subject, sightings with their source turn, and events, combat and messages in report order, newest turn first.
