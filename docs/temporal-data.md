# Temporal data

An **effective turn** and **turn number** are often used interchangeably.
`eff_turn` is the turn number a fact became true.

`eff_seq` allows us to make corrections to rows without updating historical data.

An **as-of turn number** is the inclusive upper bound for a historical lookup within one game.
A stable identity persists across turns.
Write a new effective row only when a world fact changes.
Do not update earlier rows to close an interval.

| Record type                 | Example key | Read rule |
| --------------------------- | ----------- | --------- |
| Identity                    | `game_id, ship_id` | Exact identity |
| Effective turn              | `game_id, ship_id, eff_turn` | Greatest eligible turn |
| Effective turn and sequence | `game_id, ship_id, eff_turn, eff_seq` | Greatest eligible turn, then greatest sequence in it |
| Occurrence                  | `game_id, species_id, eff_turn, ordinal` | Exact turn in presentation order |

`eff_seq` is a nonnegative integer, default 0.
Increment it only for the same logical key **and turn**.
Another ship or another turn starts at 0.
Allocate in the write transaction and enforce a composite unique key.
Never take the maximum sequence independently across turns.

```sql
SELECT *
FROM ship_states
WHERE game_id = :game_id AND ship_id = :ship_id
  AND eff_turn <= :as_of_turn_no
ORDER BY eff_turn DESC, eff_seq DESC
LIMIT 1;
```

For all ships, rank eligible rows independently per identity.
Apply removal and other mutable-state filters **after** ranking:

```sql
WITH ranked AS (
    SELECT s.*, row_number() OVER (
        PARTITION BY game_id, ship_id
        ORDER BY eff_turn DESC, eff_seq DESC
    ) AS rn
    FROM ship_states AS s
    WHERE game_id = :game_id AND eff_turn <= :as_of_turn_no
)
SELECT ship_id, eff_turn, eff_seq, status
FROM ranked
WHERE rn = 1 AND status <> 'destroyed';
```

For ship 42 with rows `(5,0)`, `(5,1)`, `(8,0)` and a destruction row `(9,0)`, turn 4 has no ship, turn 7 uses `(5,1)`, turn 8 uses `(8,0)` and turn 9 has no active ship.
Filtering destruction first would resurrect the turn 8 ship.

The world tables in the [inventory](world-inventory.md) follow these rules: `worlds.Load` is the bulk read and `worlds.LoadShip` the single read.

Keep candidate checkpoints separate from released history.
An unpublished correction may replace a working value.
Never backdate a write into a released turn.
World queries serve GMs and the engine only.
[Report facts](species-knowledge.md) use the same ordering conventions for last-known values, but only over disclosed measurements, never world rows.
