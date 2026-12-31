# Report disclosure map

Every line of a Far Horizons report comes from one typed fact in the recipient's report.
The one difference, listed at the end, is approved.

This map covers what each report section discloses, to whom, how precisely and when, and which world state stays hidden.

[Species knowledge](species-knowledge.md) explains how released facts become knowledge.

## Every fact has one recipient and a fixed form

A fact belongs to exactly one report: one game, one species, one released turn.
The schema enforces that ownership, and released rows never change.
Rules that hold for every kind:

- **Recipient.**
  Preparation reads only what the recipient may see: its own species, colonies and ships, plus what the locations pass shows it of others.
  The renderer receives that one fact set and its format and nothing else.
- **Subject.**
  `subject_key` is set only where fh lets the recipient track a subject by a name it sees, such as `planet:X Y Z #N`, `ship:Name` or `species:Name`.
  Anonymous facts (`alien.ship` for a distorted ship, `combat.witnessed`, events, messages) have no subject, so nothing links them across reports.
- **Precision and units.**
  Values are integers in the unit the report prints: hundredths for mining difficulty, gravity and percentages with two decimals, tenths for mining and manufacturing bases, whole percent for atmosphere shares, plain counts elsewhere.
  A fact never carries more precision than its line shows.
- **Unknown, absent and zero.**
  A value the report doesn't give is absent from the fact.
  A missing optional field leaves its part of the line out.
  Zero is stored as zero.
  A scan that finds no planets is a `system.scan` fact with value 0.
  A system that was never scanned has no fact.
- **Order and repetition.**
  `ordinal` is the report's display order.
  `eff_seq` orders successive measurements of one subject and kind within the turn, and an explicit `Seq` can set it when display order differs from observation order.
  Occurrence kinds (log, events, messages, combat, visits, sightings) keep every repetition, including identical ones.
- **Timing.**
  Stage disclosures are recorded at the moment they happen, with the values of that moment.
  End-of-turn sections are prepared from the reviewed world before turn state is cleared.

## Sections, in report order

| fh section | Kinds | Recipient and subject | Precision, omissions and redactions | Timing | Fixtures |
| ---------- | ----- | --------------------- | ----------------------------------- | ------ | -------- |
| Setup scan of the home system (turn 0) | `system.scan` with `home`, then per planet `planet.diameter`, `gravity`, `temperature`, `pressure`, `mining_difficulty`, `lsn`, `atmosphere` | The settling species; subjects are its home system and planets | Full scan row: gravity and mining difficulty in hundredths, atmosphere as fh prints it | Setup | `*/t0` |
| Event log | `log` (fh stage text, wrapped at 77 columns), `event`, `message.received`, `combat.loss`, `combat.kill`, `combat.witnessed`, `system.visit`, `system.scan` | Only the species the stage told. Combat has three views of one event: the attacker names the victim's ship, the victim names its lost ship and the attacker, and witnesses learn only that a ship died at a place | Messages keep their exact text and repeat once per transaction. A visit lists planets and temperature classes only; a partial scan omits mining difficulty, so it is not a fresh measurement | As each stage happens | combat in `combat-units/t5` and `orders-predeparture/t2–t3`, scans in `orders-predeparture/t2`, messages in `orders-postarrival/t1–t3`, movement refusals in `orders-jump/t2` |
| Species status | `species.name`, `government`, `government_type`, `tech_level` (with `knowledge`), `atmosphere`, `neutral_gas`, `poison_gas`, `fleet_cost`, `contact`, `ally`, `enemy`, `econ_units` | The species itself; techs and relations are subjects | Fleet cost percent in hundredths; knowledge shown only when it exceeds the level, as fh does | End of turn | every report |
| Producing planets | `colony.report`, `recovery`, `population`, `warning`, `production_penalty`, `planet.econ_efficiency`, `colony.mining_base`, `planet.mining_difficulty`, `raw_material_units`, `mining_income`, `manufacturing_base`, `production_capacity`, `resort_income`, `carried_rm`, `spending`, `shipyards`, `colony.item`, then the ships there as `ship.listed` and `ship.item` | Own colonies and ships only | Bases in tenths, mining difficulty in hundredths; siege, ambush and hiding warnings only when set | End of turn | `orders-production/t0–t5` |
| Other planets and ships | `colony.listed`, `ship.listed`, `ship.item` | Own planets and ships | A species always sees its own ships by name, even field-distorted ones | End of turn | every turn report |
| Aliens at each location | `alien.colony`, `alien.ship` | Other species where the last locations pass found the recipient. A named alien ship has a ship subject. A distorted ship has no subject and shows only its class, `???` and the distorted species number | `system_colony` is the recipient's own colony in that system, used for the heading; hidden colonies and economic bases appear only as fh shows them | Last locations pass | distorted ships in `combat-units/t3–t4`; named aliens in `orders-production/t2–t5` and `orders-postarrival/t2–t4` |
| Order section | `orders.section` (the whole template as text) | The species itself | Frozen as displayed; generating editable default orders stays in [#45](https://github.com/mdhender/sd/issues/45) | End of turn | every turn report |

The synthetic engine (`synthetic-2`) prepares the same kinds from its smaller world.
Its step 3 scan records mining difficulty before production changes it.
Its jumps record a visit and a partial scan.
Its combat writes the three views above.
Its diplomacy changes only the declaring species' view.
Its messages go only to a species the sender has met, and only that recipient reads them.
Refusals never name a species the orders gave only by number.
`TestEachRecipientLearnsOnlyItsOwnViewOfCombatDiplomacyAndMessages` checks those views.

## GM diagnostics and world state never reach a report

Step diagnostics, refused-order warnings, correction records and the run's random generator are for the GM.
A refusal reaches a player only as its own `event`.
World truth stays in the world tables, which only GMs and the engine read: actual planet values after production, other species' ship numbers, owners of distorted ships, hidden colonies' details and transactions.
Rendering takes no world access.
The tests render with the world tables renamed away.

## Visible names are fixed when facts are prepared

fh decides whether a ship is distorted while it renders each species' report, and carries a flag from one species' report into the next.
Far Horizons decides at preparation from the recipient's view: its own ships by name, a distorted alien ship as `???` with the distorted number.
Each fact is frozen with the label it was shown.
Renaming, moving or destroying a ship later doesn't change released facts, which are immutable, or reports, which re-render from them.
No reference report depends on the carried flag: all 291 match without it.
If a later fh scenario shows a report that depends on it, record it here as a difference instead of reproducing it.

## Coverage runs in both directions

Every line of the reference reports is produced by a fact.
The renderer fails if any fact is left unplaced, so no fact is invisible.
Every fact kind is listed above and is queryable through [knowledge](species-knowledge.md): measurements as last-known values, occurrences as events, and alien observations as sightings with their source turn.
Far Horizons writes no report content without a fact kind here.

## One difference is approved

| Report | fh prints | Sidereal prints | Reason |
| ------ | --------- | --------------- | ------ |
| `orders-production` turn 3, species 2 | `Jump TR2 Mule, PL Unused ; mishap chance = 100.00%` in the order template | No line | fh's template names a colony slot it has already freed (`Unused`, orbit 99) as the ship's unloading point. Far Horizons has no such colony, so it suggests no jump. |

The project owner approved this difference on 2026-12-31.
