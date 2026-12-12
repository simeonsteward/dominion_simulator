# Default strategies (wiki-research application)

This document records every entry applied from the twelve wiki-research
agents' proposals to the `strategies/*.json` files and the engine flag
defaults in `cmd/engine/main.go`. Only SAFE, JSON-expressible entries were
applied, using the condition grammar in `internal/strategy/schema.go`:
each condition is either `True` (or a missing condition, treated as
`True` by the mode/amount loaders) or **one** binary comparison
(`EqualTo`, `NotEqualTo`, `GreaterThan`, `GreaterThanOrEqualTo`,
`LessThan`, `LessThanOrEqualTo`) between two values. Available values
include `Int`, `CountHand`, `CountInDeck`, `CountInSupply`,
`CountCoin` (deck total coin), `CountCoinsNow`, `CountActions`,
`CountBuysNow`, `CountEmptyPiles`, `CountOpponentHand`,
`CountTurnNumber`, `CountVp`, `CountOpponentVp`, `CountPotions`,
`CountDebt`, `CountCoffers`, `CountVillagers`, `CountFavors`,
`CountExile`, `CountTavern`, `CountGainedThisTurn`,
`CountBoughtThisTurn`, `CountCardsInPlay`, `CountCardInPlay`,
`CountDistinctInPlay`, `CountDistinctNamesInDeck`,
`CountDistinctTreasuresInTrash`, `CountCardsInTrash`,
`CountDistinctInTrash`, `CountTypeInDeck`, `CountAllCardsInDeck`,
`JourneyFaceUp`.

Semantics (`internal/core/choices.go`): for may-do choices the **first**
entry naming the card decides (`MayDo`); for mode/amount choices the
first entry whose condition is true wins (`ChooseMode`/`ChooseAmount`),
falling back to the engine heuristic default when no entry matches.

## Files changed

| File | Entries | Change |
| --- | ---: | --- |
| `strategies/action_play_priority.json` | 429 | rebuilt by role tiers (was 443 incl. 14 pure-Night) |
| `strategies/treasure_play_priority.json` | 77 | `cursed_gold`, `rice`, `fortune` moved to the end |
| `strategies/trash_benefit_priority.json` | 20 | synthesized ordered list (below) |
| `strategies/trash_mandatory_priority.json` | 3 | unchanged content, re-serialized (already curse-first) |
| `strategies/discard_benefit_priority.json` | 15 | synthesized ordered list |
| `strategies/discard_mandatory_priority.json` | 8 | current list + `tunnel` after `estate` |
| `strategies/project_buy_priority.json` | 17 | Renaissance research order + time/count gates |
| `strategies/default_may_priority.json` | 25 | **new** |
| `strategies/default_mode_priority.json` | 39 | **new** |
| `strategies/default_amount_priority.json` | 8 | **new** |
| `cmd/engine/main.go` | — | flag defaults wired (below) |

Untouched: `night_play_priority.json` (already exactly the 14 pure-Night
cards), `event_buy_priority.json` (77, all `True`),
`trash_priority.json`, and the buy-priority files
(`chapel_money`, `big_money_ultimate`, `smithy_money`,
`council_room_money`).

## Action play order rebuild (`action_play_priority.json`)

Rebuilt from card roles read out of `internal/core/cards_*.go` effects,
using the tier order T1 → T2 → T2b → T3 → T4 → T5. Within a tier the
previous file's relative order was kept (stable by old index), subject
to the explicit placements below. All conditions are `True`.

- **T1 villages / action sources (57)** — cards giving ≥2 Actions, villager
  sources, or other strong action sources. Empires `groundskeeper` is
  first (research: early-in-tier). Rising Sun `litter`, `root_cellar`,
  `tea_house`, `poet`, `gold_mine` are T1 (research). `squire` is T1
  because its `actions` mode is +2 Actions.
- **T2 cantrips / sifters (95)** — +1 Action cantrips and filtering cards
  (legacy move: `cellar` → T2). `city_quarter` is last in T2, i.e. after
  the draw cantrips (Empires research: "city_quarter after draw" read as
  after the draw cantrips, so it counts the actions drawn into hand).
- **T2b doublers (2)** — `throne_room`, `kings_court` (legacy move).
- **T3 draw engines / terminal draw (52)** — terminal draw plus a
  late-T3 block of "play another action" copiers
  (`band_of_misfits`, `disciple`, `elder`, `first_mate`, `necromancer`,
  `overlord`, `royal_carriage`, `royal_galley`, `specialist`) so they copy
  cards drawn by earlier tiers. `daimyo` is second-last in T3 (Rising Sun
  research: late T3, just before the terminals it replays) and `kiln`
  is last in T3 (Menagerie research: just before terminals).
  `courtyard` → T3 and `minion` → T3 (draw/attack hybrid placed with the
  draw engines; its mode cascade is in the mode file).
- **T4 terminals (160)** — attacks, gainers, and money-payload terminals.
  Compromise: **every Attack-type card is T4**, including cantrip attacks
  (`spy`, `familiar`, `urchin`, `scrying_pool`, `skirmisher`), so the
  rule stays mechanical and auditable. `crown` heads T4 (Empires
  research: crown-action early-in-tier, so it doubles a terminal still in
  hand). Menagerie "rider" cards `camel_train`, `cavalry`, `galleria`,
  `livery`, `paddock`, `sleigh` follow immediately (research:
  livery/galleria-style riders early-in-tier; extended to all
  gain-horse-on-gain riders for consistency). `samurai` sits at the
  median of T4 (Rising Sun research: mid T4). `bridge` → T4 and
  `militia` → T4 (legacy moves). `conspirator` is last in T4
  (legacy: T4-late).
- **T5 trashers / specials (63)** — hand-trashers, trash-gain cards and
  reserve/duration specials. `chapel` heads T5 (legacy);
  `steward` and `masquerade` are in T5 (legacy). The tail is exactly
  `tactician`, `treasure_map`, `chancellor`, `lurker`, `mastermind`,
  `artist`: the legacy report puts the first four last, Menagerie
  research puts `mastermind` last, and Rising Sun research puts
  `artist` last overall — artist is therefore the final entry, with
  mastermind second-final.

Coverage: the registry (`registry_dump.json`, cross-checked against a
fresh parse of `cards_*.go`, 723 cards) contains **429 Action-type
cards** — the brief's "330ish" estimate is stale. The rebuilt list
contains each of the 429 exactly once. The 14 pure-Night cards
(`bat`, `changeling`, `cobbler`, `crypt`, `den_of_sin`,
`devils_workshop`, `exorcist`, `ghost`, `ghost_town`, `guardian`,
`monastery`, `night_watchman`, `raider`, `vampire`) were removed from
the action list; they remain only in `night_play_priority.json`.
`werewolf` (Action/Attack/Doom/Night hybrid) stays in the action list
only, per the brief. Note on role-reading: a few cards were placed by
their dominant sim effect, e.g. `margrave` (Action-only type, draw 3)
in T3, `goatherd`/`junk_dealer` (cantrip + minor trash) in T2 while
pure trash-and-gain cards are T5, and `golem` in T4 as a terminal
action-player.

Tier rosters (in final file order):

- T1 (57): groundskeeper, village, festival, fishing_village, bazaar,
  workers_village, city, shanty_town, mining_village, nobles,
  farming_village, crossroads, inn, border_village, acting_troupe,
  aristocrat, bandit_camp, blacksmith, blessed_village, bustling_village,
  candlestick_maker, capital_city, champion, cursed_village, encampment,
  fortress, gold_mine, harbor_village, hideout, hostelry, hunting_lodge,
  landing_party, lich, litter, longship, lost_city, madman,
  merchant_camp, mountain_village, necropolis, patron, plaza, poet,
  port, root_cellar, ruined_village, rustic_village, snowy_village,
  squire, swamp_shacks, tea_house, town, university, villa,
  village_green, wandering_minstrel, wealthy_village.
- T2 (95): hamlet, merchant, harbinger, poacher, laboratory, market,
  lighthouse, pearl_diver, lookout, warehouse, caravan, diplomat, pawn,
  wishing_well, sentry, hunting_party, mill, secret_passage, haven,
  grand_market, peddler, menagerie, oasis, scheme, spice_merchant,
  cartographer, highway, stables, advisor, alchemist, alley, apothecary,
  archive, artificer, baker, battle_plan, border_guard, bounty_hunter,
  cabin_boy, caravan_guard, cellar, chariot_race, destrier,
  distant_shore, doctor, dungeon, emporium, experiment, fisherman,
  forum, fugitive, goatherd, grotto, guide, herald, herbalist, horse,
  hunter, innkeeper, ironmonger, junk_dealer, magpie, mapmaker,
  market_square, miller, mining_road, mystic, old_map, page, patrician,
  pixie, ratcatcher, riverboat, sage, sanctuary, secret_cave, seer,
  sentinel, settlers, shaman, shepherd, sibyl, storeroom, swap,
  sycophant, taskmaster, town_crier, treasure_hunter, underling,
  vagrant, voyage, will_o_wisp, wish, zombie_spy, city_quarter.
- T2b (2): throne_room, kings_court.
- T3 (52): patrol, council_room, smithy, moat, library, adventurer,
  minion, wharf, watchtower, oracle, jack_of_all_trades, embassy,
  margrave, barge, catacombs, courtyard, crew, emissary, faithful_hound,
  gear, hireling, hunting_grounds, imp, imperial_envoy, journeyman,
  lackeys, marquis, pilgrim, ranger, recruiter, ronin, royal_blacksmith,
  ruined_library, scholar, sheepdog, silk_merchant, stowaway,
  swashbuckler, tragic_hero, wayfarer, wild_hunt, band_of_misfits,
  disciple, elder, first_mate, necromancer, overlord, royal_carriage,
  royal_galley, specialist, daimyo, kiln.
- T4 (160): crown, camel_train, cavalry, galleria, livery, paddock,
  sleigh, bridge, bandit, spy, thief, witch, artisan, vassal, workshop,
  bureaucrat, feast, woodcutter, baron, ironworks, courtier, torturer,
  ambassador, smugglers, cutpurse, sea_hag, explorer, merchant_ship,
  navigator, pirate_ship, ghost_ship, monument, counting_house, mint,
  mountebank, rabble, vault, goons, fortune_teller, horse_traders,
  tournament, young_witch, harvest, jester, duchess, noble_brigand,
  nomad_camp, haggler, mandarin, abandoned_mine, amulet, animal_fair,
  archer, armory, barbarian, bard, beggar, black_cat, bridge_troll,
  cardinal, cargo_ship, catapult, conclave, conjurer, count, courier,
  coven, craftsman, cultist, cutthroat, dame_anna, dame_josephine,
  dame_molly, dame_natalie, dame_sylvia, death_cart, druid, enchantress,
  engineer, enlarge, falconer, familiar, samurai, farmers_market,
  fishmonger, flag_bearer, flagship, fool, fortune_hunter, frigate,
  garrison, gatekeeper, giant, gladiator, golem, groom, guildmaster,
  haunted_woods, herb_gatherer, hero, highwayman, hill_fort, importer,
  improve, inventor, kitsune, legionary, leprechaun, marauder,
  merchant_guild, messenger, militia, miser, mountain_shrine, ninja,
  old_witch, opulent_castle, peasant, pillage, poor_house,
  quartermaster, rogue, ruined_market, sacred_grove, scavenger,
  scrying_pool, sculptor, search, secluded_shrine, sir_bailey,
  sir_destry, sir_martin, sir_michael, sir_vander, siren, skirmisher,
  skulk, snake_witch, soldier, soothsayer, sorcerer, sorceress,
  spell_scroll, storyteller, stronghold, survivors, swamp_hag,
  swindler, tent, tormentor, tracker, treasurer, trickster, urchin,
  villain, warlord, warrior, werewolf, wine_merchant, conspirator.
- T5 (63): chapel, upgrade, steward, masquerade, moneylender, remodel,
  mine, replace, trading_post, salvager, island, trade_route, bishop,
  expand, forge, remake, develop, trader, acolyte, altar, apprentice,
  broker, butcher, carpenter, change, displace, distant_lands,
  duplicate, forager, graverobber, hermit, maroon, mercenary, modify,
  pooka, possession, priest, procession, rats, raze, rebuild, research,
  rice_broker, river_shrine, sacrifice, scrap, small_castle, stonemason,
  student, tanuki, taxman, teacher, temple, transmogrify, transmute,
  zombie_apprentice, zombie_mason, tactician, treasure_map, chancellor,
  lurker, mastermind, artist.

## Treasure play order (`treasure_play_priority.json`, 77 entries)

All `True`, previous relative order kept, except the last three:
`cursed_gold` (Nocturne research: late placement rather than a
condition — a card is played at the first matching entry, so a late
position is the expressible equivalent of the curse-pile gate), then
`rice` (Rising Sun research: near end), then `fortune` final (Empires
research: doubles coins, so it must be played after the other treasures
it doubles).

## Trash and discard lists (Dark Ages / legacy trash research)

### `trash_benefit_priority.json` (20 entries, in order)

1. `silver` if `CountDistinctTreasuresInTrash > 1` — Forager payload
   gate; must be first for `TrashPickIsExplicit`. Accepted side effect
   (documented in the research): any other beneficial trash also takes
   silver first while the gate holds.
2. `curse` (True)
3. `estate` (True)
4. shelters/ruins, all True, in this order: `hovel`, `necropolis`,
   `overgrown_estate`, `abandoned_mine`, `ruined_library`,
   `ruined_market`, `ruined_village`, `survivors`.
5. `copper` (True) — `tunnel` is deliberately absent: it is a
   discard-benefit card only.
6. `fortress` (True)
7. `squire` if `CountEmptyPiles < 3`
8. `rats` if `CountInDeck("rats") > 2`
9. `feodum` if `CountInDeck("silver") >= 9`
10. `hunting_grounds` if `CountEmptyPiles > 0`
11. `sir_vander` if `CountEmptyPiles > 0`
12. `duchy` (True)
13. `province` (True)

### `trash_mandatory_priority.json` (3 entries)

Kept as-is: `curse`, `estate`, `copper` (all True). The brief asked to
prepend curse/estate to the existing entries; the existing file already
starts with exactly that curse-first order, so the merge is a no-op
(file re-serialized, entries unchanged).

### `discard_benefit_priority.json` (15 entries, all True, in order)

`curse`, `estate`, `tunnel`, then the shelters/ruins block above
(`hovel`, `necropolis`, `overgrown_estate`, `abandoned_mine`,
`ruined_library`, `ruined_market`, `ruined_village`, `survivors`), then
`copper`, `beggar`, `duchy`, `province`. Compromise vs. the previous
file (`curse, estate, duchy, province, copper, hamlet, village`):
`tunnel` and the shelters/ruins were added per the synthesis, `copper`
moved ahead of `duchy`/`province`, `beggar` added, and `hamlet`/`village`
dropped (they were filler action discards, not discard-benefit cards).

### `discard_mandatory_priority.json` (8 entries, all True)

Previous list kept (`curse`, `estate`, `duchy`, `province`, `copper`,
`silver`, `gold`) with `tunnel` inserted after `estate`.

## Project buys (`project_buy_priority.json`, 17 entries)

Renaissance research order and gates, applied verbatim in this order:
`star_chart` (True); `cathedral` if `CountTurnNumber <= 2`; `sewers`
if `CountTurnNumber <= 3`; `city_gate` if `CountTurnNumber >= 2`;
`pageant` (True); `exploration` if `CountBoughtThisTurn == 0`;
`academy` if `CountTypeInDeck("Action") >= 8`; `silos` if
`CountTurnNumber <= 4`; `crop_rotation` if `CountTurnNumber <= 6`;
`guildhall` if `CountCoin >= 12` (deck coin total); `innovation` if
`CountTypeInDeck("Action") >= 8`; `piazza` (True); `fair` (True);
`barracks` (True); `canal` (True); `road_network` if
`CountOpponentVp >= 6`; `sinister_plot` (True). `capitalism`,
`citadel` and `fleet` were removed entirely (deferred no-op projects in
the sim). Previous file was 20 entries, all True, alphabetical.

## May-do defaults (`default_may_priority.json`, 25 entries)

One entry per card; the first (only) entry decides, so a deny rule is a
never-true condition.

- Guilds: `plaza` True (explicit no-op documentation entry).
- Adventures: `guide` iff `CountHand < 5`; `ratcatcher` iff
  `CountInDeck("estate") >= 1`; `duplicate` iff `CountEmptyPiles >= 2`;
  `wine_merchant` True (explicit). No entries for `coin_of_the_realm`,
  `royal_carriage`, `transmogrify` (research recommended a flag over an
  entry for transmogrify).
- Nocturne: `pixie` iff `CountHand >= 5`; `faithful_hound` True
  (explicit documentation entry).
- Menagerie: `hunting_lodge` iff `CountHand <= 2` (matches the
  veto-only code path); `sanctuary` True (explicit); `sleigh` DENY via
  never-true `CountEmptyPiles < 0` (engine path harmful); `black_cat`
  True and `falconer` True (explicit). `sheepdog` and the other explicit
  True may-docs were skipped per the brief.
- Allies (post-charge semantics: the engine charges 1 favor before
  `FavorEffect` and refunds on deny via `alliesFavorMayDo`, so hand
  counts below are post-charge): `architects_guild` iff
  `CountGainedThisTurn >= 1`; `cave_dwellers` True; `desert_guides`
  True; `market_towns` iff `CountHand >= 1`; `mountain_folk` iff
  `CountFavors >= 4`; `peaceful_cult` iff `CountHand >= 1`;
  `trappers_lodge` iff `CountGainedThisTurn >= 1`;
  `woodworkers_guild` iff `CountHand >= 1`. Only these 8 MayDo-gated
  allies got entries.
- Rising Sun: `gold_mine` iff `CountDebt == 0` (simplification: the
  research OR-formula is not expressible in one comparison — see
  compromises); `snake_witch` iff `CountInSupply("curse") >= 1`;
  `mountain_shrine` iff `CountCardsInTrash >= 1` (simplification: the
  research OR with a big hand is dropped, so the may is denied when the
  trash is empty even with a large hand). No entry for
  `rustic_village` (keeps the code's junk≥2 default).
- Legacy: `scheme` True (explicit); `mining_village` DENY via
  never-true `CountTurnNumber < 0` (sim-accuracy note in the research).

No entries: Alchemy (research: all defaults already match), Dark Ages
`beggar`/`market_square`/`ironmonger` (engine true kept), Renaissance
`pageant`/`sewers`/`improve` (defaults already true; explicit entries
omitted to keep the file lean), Empires/Charm-type cards, Plunder,
`sheepdog`, and the legacy `steward`/`vault`/`cellar`/`chapel`/
`watchtower` (code heuristics kept as superior).

## Mode defaults (`default_mode_priority.json`, 39 entries)

First true entry wins per card; a trailing True entry is the catch-all.

- Guilds `doctor` (named-card modes): `curse` if
  `CountInDeck("curse") >= 1`; `copper` if
  `CountInDeck("copper") > CountInDeck("estate")`; `estate` if
  `CountInDeck("estate") >= 1`. No catch-all.
- Guilds `journeyman` (named-card modes): `copper` if
  `CountInDeck("copper") >= 4`; `estate` if
  `CountInDeck("estate") >= 2`; `curse` if `CountInDeck("curse") >= 1`.
- Dark Ages `graverobber`: `trash_gain` if `CountCardsInTrash > 0`, then
  `gain_trash` True. Documented hazard: with `trash_gain` forced while
  no Action is in hand the play is a no-op; the wiki-leaning inversion
  was included per the brief (coordinator may revert this pair).
- Dark Ages `squire`: `actions` if `CountActions == 0`; `buys` if
  `CountBuysNow >= 1`; `silver` True.
- Dark Ages `count`: single entry `copper` if `CountHand == 5` (the
  documented exploit; Count makes two mode queries under one key, and
  `copper` is only in the first-choice vocabulary, so the second choice
  falls back to the engine heuristic — see the SAME-KEY CAVEAT in
  `cards_darkages.go`).
- Adventures `amulet` cascade: `trash` if `CountInDeck("estate") >= 1`;
  `trash` if `CountInDeck("curse") >= 1`; `silver` if
  `CountInDeck("silver") == 0`; `coins` True.
- Adventures `miser`: `coins` if `CountTavern >= 5`; `mat` if
  `CountInDeck("copper") >= 3`; `coins` True.
- Empires `crown`: single entry `coins` iff `CountHand <= 1` (otherwise
  the engine default `replay` applies).
- Empires `advance` (Event): single entry `pass` iff
  `CountTypeInDeck("Action") <= 1` (otherwise engine default).
  `CountTypeInDeck` is encoded exactly as the schema expects:
  `{"CountTypeInDeck": "Action"}` (a `CardType` string), verified in
  `valueFunc` in `schema.go` (it unmarshals into `core.CardType`) and
  against the existing parametrized condition examples in files such
  as `big_money_ultimate.json`.
- Nocturne `werewolf`: `hex` if `CountOpponentHand >= 5`; `draw` True.
- Renaissance `treasurer`: single entry `gain_from_trash` if
  `CountDistinctTreasuresInTrash >= 2`. The research's second entry was
  a no-op and was omitted.
- Menagerie `barge`: `defer` if `CountHand >= 6`; `now` True.
  `village_green`: `defer` if `CountHand <= 2`; `now` True.
- Rising Sun `kitsune` cascade (single-condition approximations; the
  research's AND conditions are not expressible — dropped conjuncts
  documented under compromises): `curse` if `CountTurnNumber >= 10`;
  `coin` if `CountCoinsNow >= 6`; `actions` if `CountHand >= 4`;
  `silver` True.
- Rising Sun `sickness` (Prophecy): `discard` if `CountHand >= 6`;
  `curse_topdeck` if `CountInSupply("curse") >= 1`; `discard` True.
- Legacy `minion` cascade: `discard_hand` if
  `CountInDeck("minion") >= 2`; `discard_hand` if `CountHand <= 2`;
  `coins` if `CountCoinsNow < 5`; `discard_hand` True.

No entries: Guilds `butcher` amount (spend-all default kept), Dark Ages
`catacombs`/`storeroom` (engine heuristics), Adventures
`coin_of_the_realm`/`royal_carriage`/`transmogrify`, Empires `charm`
(buy default; copy is a stub), `wild_hunt`, `temple` amount, Renaissance
`border_guard`, Rising Sun `rustic_village`, legacy
`steward`/`vault`/`cellar`/`chapel`/`watchtower`, Alchemy (none).

## Amount defaults (`default_amount_priority.json`, 8 entries)

- Menagerie `hostelry`: single entry `0` if
  `CountInSupply("horse") == 0` (fallthrough preserves the dynamic
  engine default otherwise).
- Plunder `cage`: `0` if `CountInSupply("province") <= 2`; `4` True.
- Plunder `grotto` cascade: `0` if `CountInSupply("province") <= 2`;
  `0` if `CountHand <= 2`; `4` if `CountHand >= 5`; `1` if
  `CountVp >= 15`; `2` True.

## Engine defaults (`cmd/engine/main.go`)

Flag defaults changed (help text unchanged):

- `-night`: `""` → `"night_play_priority"`
- `-event`: `""` → `"event_buy_priority"`
- `-project`: `""` → `"project_buy_priority"`
- `-may`: `""` → `"default_may_priority"`
- `-mode`: `""` → `"default_mode_priority"`
- `-amount`: `""` → `"default_amount_priority"`
- `-spend-favors`: kept `false` (favor spending stays opt-in; ungated
  spending would burn favors on ally abilities every buy phase).

`loadOpt`/`loadModeOrEmpty`/`loadAmountOrEmpty` already handle the
named files (missing file → empty list, invalid file → panic), and all
six default files now exist.

## Validation

- Every `strategies/*.json` parses as JSON; every card ID is
  `IsCard`-valid against the registry (checked for all 17 files).
- Action list: 429 entries, 429 unique, exactly the Action-type
  registry set — no missing, no extras, no pure-Night leakage;
  `werewolf` present. Treasure list: 77/77 unique, exactly the
  Treasure-type set, last three `cursed_gold`, `rice`, `fortune`.
  Night list unchanged and equal to the pure-Night set.
- May file: no duplicate cards. Mode/amount files contain intentional
  repeated `(card, mode)` / `(card, amount)` pairs with different
  conditions (amulet `trash` ×2, miser `coins` catch-all, sickness
  `discard` catch-all, minion `discard_hand` ×2, grotto `0` ×2) —
  first-true-wins cascade semantics, not errors.
  Mode strings were verified against the `ChooseMode` switches in
  `cards_*.go` (notably kitsune `coin`, not `coins`; sickness
  `curse_topdeck`; graverobber `trash_gain`/`gain_trash`; advance
  `pass`; treasurer `gain_from_trash`).
- `go vet ./...` passes.
- Smoke: `go run ./cmd/engine -trials 200 -bench` (all new defaults)
  completes: `chapel_money,big_money_ultimate,200,86,95,19`.
  `-bench` was used so the run does not rewrite
  `testdata/latest-summary.json`.

## Compromises and omitted FLAG items

1. **Single-comparison simplifications.** The grammar allows one binary
   comparison per entry, so research entries with AND/OR conjuncts were
   approximated: kitsune lost its AND conjuncts (replaced by
   turn/coin/hand gates, above); gold_mine's OR-formula became
   `CountDebt == 0`; mountain_shrine's OR-with-hand became
   trash-nonempty only (denies at empty trash even with a big hand).
2. **Trash list synthesis.** The trash-benefit order merges the
   agents' proposals as instructed; the silver-first Forager gate has
   the documented side effect of taking silver first for other
   beneficial trashes while `CountDistinctTreasuresInTrash > 1`.
   `tunnel` appears only in discard lists. `hamlet`/`village` were
   dropped from discard-benefit (filler, not discard-benefit cards).
3. **Attack-type rule.** All Attack-type cards are T4, including
   cantrip attacks; this is simpler and matches the brief's
   "T4 terminals (attacks, …)" wording at some engine-strength cost.
4. **`city_quarter` placement** reads "after draw" as after the T2 draw
   cantrips (end of T2), the interpretation that lets it count drawn
   actions.
5. **Same-key mode caveats** (documented in code, unavoidable in JSON):
   `count` (copper entry drives only the first choice), `kitsune` and
   `amulet` (one mode string returned for both queries per play).
6. **Omitted because not expressible / flagged by research:** values
   for hand composition (specific cards in hand), pile counters
   (e.g. farmers_market/wild_hunt counters), an AttackBlocked value,
   revealed-card values, per-card trash lists (one trash list serves
   all cards), and pair-mode keys (two-choice cards such as kitsune /
   count cannot take independent modes per choice). Anything the
   agents marked FLAG/unvalidated beyond the brief's inclusions was
   skipped (notably transmogrify handling, butcher amounts, temple
   amounts).
7. **Registry count**: the brief estimated ~330 Action cards; the
   current registry has 429 Action-type cards (723 total, verified by
   parsing `cards_*.go`). The rebuilt list uses the verified 429.
8. **`groundskeeper` spelling**: the brief's "groundkeeper" is the
   card `groundskeeper` in the registry.

## Notes on the working tree

Pre-existing/concurrent modifications outside this task's scope
(`internal/core/*`, `docs/mechanics-hooks.md`) were present in the
worktree and were not touched.
