# Gap worklist — documented approximations/omissions in expansion cards (phase 2/3 planning)

Evidence base: `docs/shared-mechanics.md` plus every card file listed below in `internal/core/`. A card is listed only where the in-code comment (file-top/global note, per-card docblock, in-effect comment, or named helper comment) or `docs/shared-mechanics.md` actually says a clause is approximated, omitted, not modelled, has no hook/engine support, is advisory/stand-in, or is a no-op. No gaps were inferred from Dominion card knowledge.

## How to read this (counting rules and assumptions)

- **Registration total** = count of `RegisterCard(&Card{ID: ...})` calls parsed from the file (Arcana = 0, it is a comment-only research file).
- **Kind — A (approx)**: a stand-in/heuristic rendering is present (timing, identity, counts, or local-only firing) but no clause is explicitly dropped.
- **Kind — O (omitted clause)**: at least one printed clause is explicitly omitted / not implemented / not tracked / no hook, with the rest exact.
- **Kind — B (approx + omitted)**: a stand-in covers part of the effect and at least one clause is still omitted.
- **Kind — C (choice-only)**: all clauses are implemented through existing bot machinery; the comment only labels a human choice (which card to trash/name/discard/keep, take-or-decline a 'may') as a heuristic/approximation. Counted in the flagged total, **not** in omitted-clause, and excluded from the mechanic index ranking (mechanic = bot choice, no wiring needed).
- **Kind — S (setup-only)**: no effect clause is missing; only setup/supply shape is approximated under an explicit file-top/section header (split piles, Castle/Loot grouped piles, Heirloom/Shelter starting decks, non-supply piles, Ruins/Knights piles). Counted in flagged total, not in omitted-clause.
- **Kind — N (no-op)**: comment says the effect intentionally does nothing / is omitted entirely, verified where applicable by an empty (`_ = owner`) effect body.
- **Faithful-by-default**: a registered card with no approximation/omission comment is counted faithful and is **not** listed individually (per-expansion faithful ID lists are given at the end of each expansion section). 'In-play count compensation' comments (e.g. '+1 for self, not yet appended to CardsInPlay' in Warrior, City Quarter, Leprechaun, Marquis, Pendant, Rice, Swamp Shacks) are treated as faithful where the comment says the compensation yields the printed count; they are not listed.
- **Global/header application**: where a file-top or section header names a group (Nocturne Night/Fate/Doom/Heirlooms/non-supply extras; Empires/Allies split piles and Castles; Dark Ages Ruins/Knights/Shelters; Plunder Loot treasures), every card in the named group is listed with that mechanic, citing the header. Missing `CardType` constants (Gathering/Castle/Command/Liaison/Augur/Clash/Fort/Odyssey/Townsfolk/Wizard/Omen/Loot) are noted in global notes and in affected rows' shorthand, but are not standalone rows unless the card is otherwise flagged.
- **Mechanic labels** are restricted to the phase-3 vocabulary in the task (on-trash/on-gain/on-buy/on-discard/discard-from-play-cleanup/duration/set-aside/night/reserve/shadow/reaction/attack-block/treasure-full/boon-hex-deck/landscape/setup-deck/kingdom-selection/overpay-choice/favor-spending/sun-omen/other-specify). Treasure-full signature = `PlayTreasure func(owner, quantity)` lacking Kingdom/opponent (the `PlayTreasureFull` foundation item).
- Token/counter state that exists as a plain counter in `docs/shared-mechanics.md` (Coffers, Villagers, Favors increment, JourneyFaceUp, Exile gain) is faithful unless a card comment says the related spending/token/phase step is missing.

## Summary table

| Expansion file | Registrations | Flagged (≥1 documented approx.) | With omitted clause(s) | Choice-only (subset) | Setup-only (subset) | No-op effects | Omitted-entirely mechanics (non-card content) |
|---|---:|---:|---:|---:|---:|---:|---|
| `cards_alchemy.go` | 13 | 6 | 5 | 1 | 0 | 0 | none listed |
| `cards_darkages.go` | 55 | 44 | 4 | 8 | 6 | 0 | Shelter replacement; shuffled Ruins/Knights piles (setup) |
| `cards_guilds.go` | 13 | 9 | 5 | 4 | 0 | 0 | Baker Setup; (2nd-ed. replacements excluded by design) |
| `cards_adventures.go` | 38 | 30 | 22 | 4 | 0 | 0 | 19 Events; token system (see §Adventures) |
| `cards_empires.go` | 36 | 32 | 20 | 1 | 7 | 0 | 34 named Events/Landmarks ('...' in file); split/Castle pile order |
| `cards_nocturne.go` | 48 | 47 | 26 | 5 | 5 | 0 | 5 State cards; Nocturne Wishing Well; Boon/Hex decks (no deck) |
| `cards_renaissance.go` | 25 | 20 | 13 | 4 | 0 | 0 | 20 Projects; 5 Artifacts |
| `cards_menagerie_expansion.go` | 31 | 29 | 18 | 7 | 0 | 0 | 20 named Events ('...'); 20 Ways |
| `cards_allies.go` | 49 | 43 | 20 | 13 | 2 | 1 | 23 Allies; split-pile rotation; favor spending route |
| `cards_plunder.go` | 55 | 50 | 33 | 2 | 1 | 3 | 15 Events; 15 Traits; Loot grouped pile |
| `cards_risingsun.go` | 25 | 18 | 8 | 3 | 0 | 1 | 15 Prophecies; 10 Events; Sun/Omen ticks |
| `cards_arcana.go` | 0 | 0 | 0 | 0 | 0 | 0 | all cards (0 registered, unverified; see §Arcana) |
| **Total** | **388** | **328** | **174** | **52** | **21** | **5** | — |

Faithful-by-default registrations (no row below): 60 of 388. Per-expansion faithful ID lists are given at the end of each section. Verified empty-effect no-ops: `risingsun:riverboat` (PlayAction body comment-only), `allies:sunken_treasure` (empty PlayTreasure), `plunder:abundance`, `plunder:silver_mine`, `plunder:tools` (empty PlayTreasure bodies `_ = owner`), plus the Buy-phase half of `plunder:spell_scroll` (empty PlayTreasure, PlayAction implemented).

## Alchemy — `cards_alchemy.go` (13 registrations; 6 flagged, 5 with omitted clauses)

*12 Kingdom cards + Potion basic Treasure. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header (lines 14-30): Alchemist/Herbalist triggers fire on discard-from-play at Clean-up; engine has no Clean-up/discard-from-play hook inside PlayAction, heuristic at play time instead.
- Possession: no extra turns, no decision control, no gain/trash redirection modelled.
- Attacks (Scrying Pool, Familiar): Moat/Reaction blocking ignored (existing precedent).
- Scrying Pool discard/put-back choice and Golem either-order choice use fixed heuristics.
- Potion-cost up-to-$X rule enforced for University (faithful, not a gap).

### Landscape / non-card content omitted entirely

- None listed in file.

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `herbalist` | approx + omitted | Approx: real trigger is discarding a Treasure from play in Clean-up; Treasures played later are not yet in play, so topdeck most valuable Treasure already in play if any | discard-from-play/cleanup hook | `cards_alchemy.go:herbalist` |
| `scrying_pool` | approx + omitted | Choice heuristic (discard Curse/Victory, put rest back); Moat blocking ignored | attack block; other-specify: bot choice — no new mechanic | `cards_alchemy.go:scrying_pool` |
| `alchemist` | approx + omitted | Approx: no Clean-up hook and PlayAction runs before played Alchemist moves hand-to-play, so cannot topdeck played copy; topdecks spare copy instead, usually will not trigger | discard-from-play/cleanup hook | `cards_alchemy.go:alchemist` |
| `familiar` | omitted clause | Moat blocking ignored, per existing precedent | attack block | `cards_alchemy.go:familiar` |
| `golem` | choice-only | 'Either order' heuristic: play the two Actions in revealed order | other-specify: bot choice — no new mechanic | `cards_alchemy.go:golem` |
| `possession` | approx + omitted | Approx (documented deviation): no extra turns / decision control / gain-trash redirection, cannot be played faithfully; stand-in is opponent discards hand and redraws 5 and owner banks +5 Cards/+1 Action/+1 Buy next turn, no ownership change | other-specify: extra-turn + decision control + gain/trash redirection | `cards_alchemy.go:possession` |

**Faithful-by-default (no approximation comment; not listed above):** `potion`, `transmute`, `vineyard`, `apothecary`, `university`, `philosophers_stone`, `apprentice`.

## Dark Ages — `cards_darkages.go` (55 registrations; 44 flagged, 4 with omitted clauses)

*55 registrations incl. Ruins, Shelters, Knights, non-supply. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header (lines 5-38): Shelters do NOT replace starting Estates (Player.Initialize unchanged, still 3 Estates).
- No when-you-trash / when-you-gain / Reaction / end-of-Buy-phase hooks. darkagesOnTrash implements on-trash triggers and is invoked only by Dark Ages trashing effects; cards trashed by other files/generic helpers will not fire them.
- Death Cart on-gain gain-2-Ruins NOT approximated in PlayAction, only documented. Beggar Attack reaction and Hovel on-gain-Victory reaction approximated only inside Dark Ages attack/Victory-gain effects.
- Spoils return-to-pile approximated as normal Treasure (stays owned, discarded at Cleanup).
- Self-trashing played cards (Pillage, Death Cart itself, Knight trashed by own attack, Madman returning): Cards/trash recorded but Hand left to caller, because PlayAction runs before hand-to-play move; engine cannot fully remove card from play.
- Hermit Madman exchange approximated on play (Hermit not removed; gained-nothing-in-Buy-phase condition has no hook). Urchin-to-Mercenary approximated by checking CardsInPlay when another Dark Ages Attack is played.
- Ruins and Knights are separate auto-supply piles per card (10 each) instead of shuffled mixed piles; darkagesGainRuins cycles five Ruins in fixed order.
- Player choices (Count, Catacombs, Storeroom discards, Scavenger topdeck, Sage/Rebuild naming, Mystic guess = most common) use documented heuristics.
- Helper darkagesOnTrash (lines 383-421): Fortress-to-hand, Rats +1 Card, Cultist +3 Cards, Overgrown Estate +1 Card, Feodum 3 Silvers, Catacombs gain cheaper, Hunting Grounds Duchy/3 Estates, Squire gain Attack, Sir Vander Gold, plus Market Square reaction-to-Gold approximated as always taken.
- darkagesKnightAttack helper (lines 448-451): victim choice approximated as preferring a Knight, otherwise highest cost; if a Knight is trashed this way, trash this Knight (via darkagesTrashPlayed).

### Landscape / non-card content omitted entirely

- No Events/Projects/Landmarks in Dark Ages.
- Setup omissions: Shelter starting-deck replacement (3 cards registered only), shuffled Ruins pile (5 Ruins as separate piles), shuffled Knights pile (10 Knights as separate piles).

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `fortress` | approx | On-trash-to-hand only via darkagesOnTrash, invoked only by Dark Ages trashing effects; other-file/generic trashes do not fire it | on-trash hook | `cards_darkages.go:fortress` |
| `rats` | approx | On-trash +1 Card only via darkagesOnTrash local invocation (see header) | on-trash hook | `cards_darkages.go:rats` |
| `cultist` | approx | On-trash +3 Cards only via darkagesOnTrash local invocation (see header) | on-trash hook | `cards_darkages.go:cultist` |
| `overgrown_estate` | approx | On-trash +1 Card only via darkagesOnTrash local invocation; plus Shelter does not replace starting Estate | on-trash hook; setup/deck (shelter starting deck) | `cards_darkages.go:overgrown_estate` |
| `feodum` | approx | On-trash 3 Silvers only via darkagesOnTrash local invocation (see header) | on-trash hook | `cards_darkages.go:feodum` |
| `catacombs` | approx | On-trash gain-cheaper only via darkagesOnTrash local invocation; plus choice heuristic discard-and-draw if weak card revealed | on-trash hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:catacombs` |
| `hunting_grounds` | approx | On-trash Duchy/3 Estates only via darkagesOnTrash local invocation (see header) | on-trash hook | `cards_darkages.go:hunting_grounds` |
| `squire` | approx | On-trash gain-Attack only via darkagesOnTrash local invocation; plus heuristic choice Actions/Buys/Silver | on-trash hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:squire` |
| `sir_vander` | approx | On-trash Gold only via darkagesOnTrash local invocation; plus Knights separate-pile setup and shared Knight-attack victim-choice approximation | on-trash hook; setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:sir_vander` |
| `market_square` | approx | Reaction-to-Gold in darkagesOnTrash approximated as always taken, and only when a Dark Ages effect trashes a card | on-trash hook; reaction window; other-specify: bot choice — no new mechanic | `cards_darkages.go:market_square` |
| `beggar` | approx | darkagesBeggarReaction approximates Attack reaction (discard Beggar to gain 2 Silvers), choice approximated as always taken; only invoked inside Dark Ages attack effects | reaction window; other-specify: bot choice — no new mechanic | `cards_darkages.go:beggar` |
| `hovel` | approx | On-gain-Victory reaction approximated only inside Dark Ages Victory-gain effects; plus Shelter does not replace starting Estate | on-gain hook; setup/deck (shelter starting deck) | `cards_darkages.go:hovel` |
| `death_cart` | approx + omitted | On-gain gain-2-Ruins is not approximated (PlayAction is not gaining, no on-gain hook), only documented; self-trash via darkagesTrashPlayed leaves Hand to caller; heuristic trash-another-Action choice | on-gain hook; discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:death_cart` |
| `hermit` | approx + omitted | Madman exchange approximation: gains Madman copy if hand holds no card besides Hermit; Hermit is not removed and gained-nothing-in-Buy-phase condition has no hook; first-step trash pick heuristic (junk first, cheapest) | on-buy hook; discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:hermit` |
| `urchin` | approx | Urchin-to-Mercenary approximated by checking CardsInPlay for Urchin when another Dark Ages Attack is played (darkagesUrchinMercenary) | other-specify: when-you-play-another-Attack trigger | `cards_darkages.go:urchin` |
| `spoils` | approx | Return-to-pile approximated as normal Treasure: stays owned and is discarded at Cleanup like any played Treasure | discard-from-play/cleanup hook | `cards_darkages.go:spoils` |
| `pillage` | approx | Self-trashing played card: Cards/trash recorded but Hand left to caller (PlayAction before hand-to-play move), see header list | discard-from-play/cleanup hook | `cards_darkages.go:pillage` |
| `madman` | approx | Madman returning self-trash: Cards/supply recorded but Hand left to caller, see header list | discard-from-play/cleanup hook | `cards_darkages.go:madman` |
| `dame_anna` | approx | Knights separate auto-supply pile instead of single shuffled Knights pile; shared darkagesKnightAttack victim choice approximated (prefer Knight, else highest cost); Knight trashed by own attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:dame_anna` |
| `dame_josephine` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing, as Dame Anna | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:dame_josephine` |
| `dame_molly` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:dame_molly` |
| `dame_natalie` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:dame_natalie` |
| `dame_sylvia` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:dame_sylvia` |
| `sir_bailey` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:sir_bailey` |
| `sir_destry` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:sir_destry` |
| `sir_martin` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:sir_martin` |
| `sir_michael` | approx | Knights separate-pile setup; shared Knight-attack victim-choice approximation and own-attack self-trash timing | setup/deck (knights pile); discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_darkages.go:sir_michael` |
| `necropolis` | setup-only | Shelter registered only: starting decks unchanged (still 3 Estates), does not replace a starting Estate | setup/deck (shelter starting deck) | `cards_darkages.go:necropolis` |
| `abandoned_mine` | setup-only | Ruins separate auto-supply pile (10 each) instead of shuffled Ruins pile; darkagesGainRuins cycles IDs in fixed order | setup/deck (ruins pile) | `cards_darkages.go:abandoned_mine` |
| `ruined_library` | setup-only | Ruins separate-pile setup, fixed-cycle Ruins gains | setup/deck (ruins pile) | `cards_darkages.go:ruined_library` |
| `ruined_market` | setup-only | Ruins separate-pile setup, fixed-cycle Ruins gains | setup/deck (ruins pile) | `cards_darkages.go:ruined_market` |
| `ruined_village` | setup-only | Ruins separate-pile setup, fixed-cycle Ruins gains | setup/deck (ruins pile) | `cards_darkages.go:ruined_village` |
| `survivors` | setup-only | Ruins separate-pile setup, fixed-cycle Ruins gains | setup/deck (ruins pile) | `cards_darkages.go:survivors` |
| `procession` | approx | Approximation: plays chosen Action twice while it remains in hand, then trashes it (real card leaves hand) | other-specify: replay-while-in-hand timing | `cards_darkages.go:procession` |
| `band_of_misfits` | approx + omitted | Approximation: plays most expensive cheaper Action in hand as copy (hand card not consumed) instead of non-Command Action from Supply leaving it there; Command type has no shared constant; fallback +1 Card/+1 Action documented | other-specify: Command-from-Supply play | `cards_darkages.go:band_of_misfits` |
| `counterfeit` | approx + omitted | Approximation: twice-played Treasure removed from play/Cards but cannot be recorded in kingdom.Trash or fire on-trash triggers (PlayTreasure has no Kingdom); Counterfeit excluded as twice-played target | treasure-full signature; on-trash hook | `cards_darkages.go:counterfeit` |
| `storeroom` | choice-only | Header + in-code: discard amounts are heuristic, junk (Curse/Victory/Ruins/Shelter) only | other-specify: bot choice — no new mechanic | `cards_darkages.go:storeroom` |
| `scavenger` | choice-only | Put-a-card-from-discard-on-top heuristic: most valuable (highest cost, latest copy) card | other-specify: bot choice — no new mechanic | `cards_darkages.go:scavenger` |
| `sage` | choice-only | Header lists Sage naming among documented heuristics; code digs until first card costing $3+ with no player naming | other-specify: bot choice — no new mechanic | `cards_darkages.go:sage` |
| `rebuild` | choice-only | Heuristic name: skip Estates while digging (named = estate) | other-specify: bot choice — no new mechanic | `cards_darkages.go:rebuild` |
| `mystic` | choice-only | Header: Mystic guess = most common card (code guess := mostCommonCard, no player naming) | other-specify: bot choice — no new mechanic | `cards_darkages.go:mystic` |
| `ironmonger` | choice-only | Heuristic for 'you may discard it': discard revealed Curse/Victory/Ruins/Shelter, otherwise put back on top | other-specify: bot choice — no new mechanic | `cards_darkages.go:ironmonger` |
| `graverobber` | choice-only | Heuristic mode choice: gain-from-trash ($3-$6 onto deck) if possible, otherwise trash Action and gain up to $3 more | other-specify: bot choice — no new mechanic | `cards_darkages.go:graverobber` |
| `count` | choice-only | First and second choice heuristics documented in code (discard junk/topdeck/Copper; trash hand if 5+, else Duchy if Province owned, else +$3) | other-specify: bot choice — no new mechanic | `cards_darkages.go:count` |

**Faithful-by-default (no approximation comment; not listed above):** `poor_house`, `vagrant`, `forager`, `armory`, `marauder`, `wandering_minstrel`, `bandit_camp`, `junk_dealer`, `rogue`, `altar`, `mercenary`.

## Guilds — `cards_guilds.go` (13 registrations; 9 flagged, 5 with omitted clauses)

*13 Kingdom cards (2nd-edition replacements excluded to Cornucopia file). File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header (lines 12-28): 'Engine approximations (documented, effects themselves are exact)' except Overpay, Coffers handling by coordinator, choice heuristics, Baker Setup.
- Overpay: PurchasePhase spends ALL coins left after base cost; buyer cannot choose amount (including zero), can overspend. Per-$1 OverpayEffect still exact.
- Choices (named card, trash/discard picks, Coffers Butcher spends) use guilds* heuristics: priorities / most-common / weakest / spend ALL Coffers.
- Baker Setup (+1 Coffers per player at game start) needs game-selection/setup support and is NOT implemented engine-wide.
- Merchant Guild end-of-Buy-phase Coffers handled by coordinator in PurchasePhase, not in card file (not flagged).

### Landscape / non-card content omitted entirely

- Cornucopia and Guilds 2nd-edition replacements (Bag of Gold etc.) intentionally excluded here; header says they belong to another expansion file. No Events/Projects in Guilds file.

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `stonemason` | omitted clause | Overpay global: all leftover coins spent as overpaid amount, no buyer choice | overpay choice | `cards_guilds.go:stonemason` |
| `doctor` | approx + omitted | Overpay global (all leftover); plus heuristics: named card from trash priorities/most-common (guildsDoctorNamedCard), overpay trash weak / discard Victory / keep useful on top | overpay choice; other-specify: bot choice — no new mechanic | `cards_guilds.go:doctor` |
| `masterpiece` | omitted clause | Overpay global: all leftover coins spent as overpaid amount, no buyer choice | overpay choice | `cards_guilds.go:masterpiece` |
| `herald` | approx + omitted | Overpay global (all leftover); overpay pick heuristic: most recently discarded card first | overpay choice; other-specify: bot choice — no new mechanic | `cards_guilds.go:herald` |
| `baker` | omitted clause | Setup (+1 Coffers per player at game start) is not implemented engine-wide; still gives +1 Coffers when played | kingdom selection | `cards_guilds.go:baker` |
| `advisor` | choice-only | Heuristic: opponent (simulated) discards weakest revealed card (Curse, Victory, Copper, lowest cost) | other-specify: bot choice — no new mechanic | `cards_guilds.go:advisor` |
| `plaza` | choice-only | Heuristic: only discard a Treasure worth at most $1 for +1 Coffers; discarding Silver/Gold not simulated | other-specify: bot choice — no new mechanic | `cards_guilds.go:plaza` |
| `butcher` | choice-only | Heuristic: spend ALL Coffers (including 2 just gained); gain cap is trashed cost + Coffers spent | other-specify: bot choice — no new mechanic | `cards_guilds.go:butcher` |
| `journeyman` | choice-only | Heuristic name: card owned most copies of | other-specify: bot choice — no new mechanic | `cards_guilds.go:journeyman` |

**Faithful-by-default (no approximation comment; not listed above):** `candlestick_maker`, `taxman`, `merchant_guild`, `soothsayer`.

## Adventures — `cards_adventures.go` (38 registrations; 30 flagged, 22 with omitted clauses)

*30 Kingdom cards + 8 Traveller stages. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header OMITTED entirely (lines 5-15): 19 Events (no Event type / buy-event hook); landscape/token system (+1 Action/Card/Buy/Coin, -2 Cost, Trashing, Estate, Messenger tokens; Relic -1 Card token and Bridge Troll -1 Coin token) not implemented, no per-player token state. Journey token IS implemented as Player.JourneyFaceUp.
- Duration: on-play exact; start-of-next-turn folded into NextTurn* when expressible (Amulet choice, Dungeon discard-2, Gear set-aside return, Haunted Woods/Swamp Hag opponent triggers). Hireling persistent in reality, here NextTurnCards+1 once only.
- Reserve: on-play exact; call ability has no engine hook (no start-of-turn/on-gain/after-Action call window), omitted; TavernMat append in PlayAction is ADVISORY ONLY (card still moves hand-to-CardsInPlay-to-discard at Cleanup). Distant Lands relies on advisory append for VP.
- Traveller exchange handled by coordinator Cleanup; cards implement play effects only (not flagged).
- On-gain/on-buy triggers (Port, Lost City, Messenger) have no hook: Player.Gain does not call card effects, those parts omitted.
- TreasureEffect has no opponent/kingdom parameter, so Relic attack and Treasure Trove gain-Gold-and-Copper cannot be performed; only coin value given.

### Landscape / non-card content omitted entirely

- Events omitted entirely (19): Alms, Ball, Bonfire, Borrow, Expedition, Ferry, Inheritance, Lost Arts, Mission, Pathfinding, Pilgrimage, Plan, Quest, Raid, Save, Scouting Party, Seaway, Training, Travelling Fair.
- Tokens omitted: +1 Action/Card/Buy/Coin tokens, -2 Cost token, Trashing token, Estate token, Messenger token, -1 Card token (Relic), -1 Coin token (Bridge Troll). No per-player token state in shared API.

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `coin_of_the_realm` | omitted clause | Call (after playing an Action): +2 Actions omitted (no call hook); TavernMat append advisory only | reserve call | `cards_adventures.go:coin_of_the_realm` |
| `ratcatcher` | omitted clause | Call (start of turn): trash a card from hand omitted (no call hook); TavernMat append advisory only | reserve call | `cards_adventures.go:ratcatcher` |
| `raze` | approx + omitted | Trashing Raze itself approximated away: engine moves played card hand-to-in-play AFTER PlayAction, so self-trashing here would be undone/double-counted; heuristic trash Curse/Estate/Copper else highest-cost other | other-specify: self-trash timing (PlayAction-before-move); other-specify: bot choice — no new mechanic | `cards_adventures.go:raze` |
| `amulet` | approx + omitted | Next-turn repeat approximated as always +$1 (NextTurnCoins); next-turn trash/gain-Silver branches have no start-of-turn hook | duration persistence; other-specify: start-of-turn choice hook | `cards_adventures.go:amulet` |
| `caravan_guard` | omitted clause | Reaction (play when another player plays an Attack) omitted: engine has no reaction hook | reaction window | `cards_adventures.go:caravan_guard` |
| `dungeon` | approx + omitted | Next-turn discard has no hook and is approximated away (only NextTurnCards+2) | duration persistence; other-specify: start-of-turn hook | `cards_adventures.go:dungeon` |
| `gear` | approx | Engine cannot preserve chosen set-aside cards, so return approximated as NextTurnCards+2 | set-aside zone; duration persistence | `cards_adventures.go:gear` |
| `guide` | omitted clause | Call (start of turn): discard hand and draw 5 omitted (no call hook); TavernMat append advisory only | reserve call | `cards_adventures.go:guide` |
| `duplicate` | omitted clause | Call (when you gain a card costing up to $6): gain a copy omitted (no on-gain/call hook); TavernMat append advisory only | reserve call; on-gain hook | `cards_adventures.go:duplicate` |
| `messenger` | omitted clause | On-gain part (first card gained in Buy phase: gain up-to-$4 and each other player gains copy) omitted: no on-gain hook; exact up-to cost not modelled; deck-into-discard heuristic always take it | on-gain hook; other-specify: bot choice — no new mechanic | `cards_adventures.go:messenger` |
| `miser` | approx | Heuristic build Tavern mat while Coppers held; moving Copper to mat only decrements Hand and appends to advisory TavernMat, Cards unchanged | reserve call; other-specify: bot choice — no new mechanic | `cards_adventures.go:miser` |
| `port` | omitted clause | On-gain part (gain another Port) omitted: no on-gain hook | on-gain hook | `cards_adventures.go:port` |
| `transmogrify` | omitted clause | Call (start of turn): trash hand card and gain to-hand up to $1 more omitted (no call hook); TavernMat append advisory only | reserve call | `cards_adventures.go:transmogrify` |
| `artificer` | choice-only | Heuristic: discard up to 3 cards (chooseDiscardCard), then gain exact-cost card if pile exists | other-specify: bot choice — no new mechanic | `cards_adventures.go:artificer` |
| `bridge_troll` | omitted clause | Each other player -1 Coin token omitted (no token state); next-turn cost reduction cannot persist (CostReduction reset at Cleanup), only this turn applied | other-specify: token state (-1 Coin); duration persistence | `cards_adventures.go:bridge_troll` |
| `distant_lands` | approx | Points heuristic: 4 VP iff advisory TavernMat contains distant_lands else 0; engine still discards played card at Cleanup, mat entry is what scoring checks; no way to call it | reserve call | `cards_adventures.go:distant_lands` |
| `haunted_woods` | omitted clause | Until-next-turn opponent-buy trigger impossible (no buy hook in PurchasePhase), omitted | on-buy hook; duration persistence | `cards_adventures.go:haunted_woods` |
| `lost_city` | omitted clause | On-gain part (each other player draws when you gain this) omitted: no on-gain hook | on-gain hook | `cards_adventures.go:lost_city` |
| `relic` | omitted clause | Each other player -1 Card token omitted: TreasureEffect has no opponent/kingdom parameter and token system not implemented | treasure-full signature; other-specify: token state (-1 Card) | `cards_adventures.go:relic` |
| `royal_carriage` | omitted clause | Call (after you play an Action): replay that Action omitted (no call hook; no after-Action window); TavernMat append advisory only | reserve call; other-specify: after-Action window | `cards_adventures.go:royal_carriage` |
| `storyteller` | choice-only | Heuristic for which Treasures to play: highest Coin value first (ties by cost, then name) | other-specify: bot choice — no new mechanic | `cards_adventures.go:storyteller` |
| `swamp_hag` | omitted clause | Opponent-buy trigger (other player gains Curse when they buy) impossible here (no buy hook), omitted | on-buy hook; duration persistence | `cards_adventures.go:swamp_hag` |
| `treasure_trove` | omitted clause | Gain a Gold and a Copper omitted: TreasureEffect has no kingdom parameter, gains cannot be taken from Supply here; only $2 value | treasure-full signature | `cards_adventures.go:treasure_trove` |
| `wine_merchant` | omitted clause | End-of-Buy-phase discard from Tavern mat omitted (no end-of-buy hook); TavernMat append advisory only | reserve call; other-specify: end-of-buy-phase hook | `cards_adventures.go:wine_merchant` |
| `hireling` | approx + omitted | Persistent in reality (stays in play, +1 Card each turn forever); approximated as NextTurnCards+1 once only, NextTurn* cannot repeat every turn | duration persistence | `cards_adventures.go:hireling` |
| `treasure_hunter` | approx | Engine keeps no cross-turn gain history: GainedThisTurn reset in Cleanup, so count at play time is only gains since opponent Cleanup (e.g. Curses from your Attacks this turn), an honest approximation usually 0 | other-specify: cross-turn gain history | `cards_adventures.go:treasure_hunter` |
| `hero` | choice-only | Heuristic choice: Gold > Silver > Copper > highest-cost remaining Treasure by Supply | other-specify: bot choice — no new mechanic | `cards_adventures.go:hero` |
| `champion` | omitted clause | Both persistent parts approximated away (only on-play +1 Action): rest-of-game Attack immunity and +1 Action before each Action you play; no persistent in-play effect or attack-blocking hook | attack block; duration persistence | `cards_adventures.go:champion` |
| `disciple` | choice-only | Heuristic choice via ActionPlayPriority then highest-cost Action; targeting another Disciple skipped to avoid unbounded self-recursion | other-specify: bot choice — no new mechanic | `cards_adventures.go:disciple` |
| `teacher` | omitted clause | Call (start of turn): move +1 Card/+1 Action/+1 Buy/+$1 token to an Action Supply pile omitted entirely (token system not implemented, no call hook); TavernMat append advisory only | reserve call; other-specify: token system | `cards_adventures.go:teacher` |

**Faithful-by-default (no approximation comment; not listed above):** `page`, `peasant`, `magpie`, `ranger`, `giant`, `warrior`, `soldier`, `fugitive`.

## Empires — `cards_empires.go` (36 registrations; 32 flagged, 20 with omitted clauses)

*Kingdom cards incl. split piles and 8 Castles as separate cards. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header OMITTED ENTIRELY (lines 38-44): Empires Events and Landmarks (34 named in comment, list ends with '...'); no Event-buying or Landmark-scoring support.
- Split piles and Castles are separate cards with own supply piles. Paper setup order (cheaper on top, only top card buyable/gainable, emptying top half not counting as empty pile) is NOT modelled; e.g. Fortune buyable before Gladiator runs out, empty chariot/gladiator piles would count toward 3-empty-piles end via generic supply.
- CardTypeGathering (Farmers Market, Temple, Wild Hunt), CardTypeCastle (all Castles), CardTypeCommand (Overlord) do not exist in types.go, those types omitted; Castle-ness tracked by empiresCastleIDs. Attack/Duration types ARE used.
- No on-gain/on-buy/on-trash/on-discard-from-play hooks; PlayAction runs while played card still in Hand. Triggers needing those hooks omitted/approximated per card: Capital 6 Debt, Rocks gain side, Fortune Golds, Charm next-gain, Emporium/Villa/Forum on-gain, Gathering pile-VP accumulators, Enchantress opponent cantrip, Groundskeeper post-play gain, Engineer/Small Castle trash-self, Castles on-gain (Crumbling/Haunted/Grand/Sprawling). Where these cards themselves trash, empiresAfterTrash applies Rocks/Crumbling on-trash as closest hook.
- Durations use NextTurnCards (Archive, Enchantress); durations do not stay in play.
- Helper empiresAfterTrash (lines 600-607): applies Rocks (Silver to hand) and Crumbling Castle (+1VP, Silver) only when one of these cards trashes a card; gain-side triggers engine-wide remain omitted (no gain hook).

### Landscape / non-card content omitted entirely

- Events and Landmarks omitted entirely (34 named in file comment, ending '...'): Advance, Annex, Aqueduct, Arena, Bandit Fort, Banquet, Basilica, Baths, Battlefield, Colonnade, Conquest, Defiled Shrine, Delve, Dominate, Donate, Fountain, Keep, Labyrinth, Mountain Pass, Museum, Obelisk, Orchard, Palace, Ritual, Salt the Earth, Tax, Tomb, Tower, Triumph, Triumphal Arch, Wall, Wedding, Windfall, Wolf Den.
- Split-pile setup order and single Castle pile not modelled (see setup rows).

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `archive` | approx | Approx: first card to hand now; rest go back on top of deck and NextTurnCards draws them at start of next turn (both-in-one-turn blend, vs one per turn for two turns) | set-aside zone; duration persistence | `cards_empires.go:archive` |
| `capital` | omitted clause | When discarded from play take 6 Debt omitted (no discard-from-play hook; Cleanup discards CardsInPlay generically) | discard-from-play/cleanup hook | `cards_empires.go:capital` |
| `catapult` | setup-only | Split pile: own supply pile, paper cheaper-on-top / only-top-buyable order NOT modelled (header) | setup/deck (split pile) | `cards_empires.go:catapult` |
| `rocks` | approx + omitted | Gain-side (gain Silver to deck in Buy phase else hand) omitted (no hook); trash-side approximated in empiresAfterTrash (Silver to hand); split-pile setup | on-gain hook; on-trash hook; setup/deck (split pile) | `cards_empires.go:rocks` |
| `charm` | omitted clause | Approx always first mode (+1 Buy and +$2); next-gain mode (gain differently named same-cost card) omitted (no gain hook) | on-gain hook | `cards_empires.go:charm` |
| `crown` | approx + omitted | Treasure replay invokes twice (TreasureEffect has no opponent/kingdom, safe here); Crown excluded as Treasure target documented simplification, nested-Crown treasure lines omitted | treasure-full signature; other-specify: nested replay | `cards_empires.go:crown` |
| `encampment` | omitted clause | Set-aside-and-return-to-pile at start of Clean-up omitted (no hook, discarded normally); split-pile setup | set-aside zone; discard-from-play/cleanup hook; setup/deck (split pile) | `cards_empires.go:encampment` |
| `plunder` | setup-only | Split pile (Encampment/Plunder): own pile, top-only buyable order NOT modelled | setup/deck (split pile) | `cards_empires.go:plunder` |
| `engineer` | omitted clause | Trash-self for second up-to-$4 gain omitted: PlayAction runs while Engineer still in Hand and PlayActionFromHand moves it to play, trashing here would resurrect it at Clean-up | other-specify: self-trash timing (PlayAction-before-move) | `cards_empires.go:engineer` |
| `enchantress` | approx + omitted | Only +2 Cards next turn (NextTurnCards) implemented; making opponents first Actions cantrips omitted (no per-play hook in ActionPhase); durations do not stay in play | other-specify: per-play ActionPhase hook (opponent Actions); duration persistence | `cards_empires.go:enchantress` |
| `farmers_market` | approx + omitted | Gathering type omitted; shared pile counter not tracked across turns (no engine state): coins = 1 + Farmers Markets already in play this turn, with 4+ already in play take 4VP instead (trash-self omitted, see Engineer) | other-specify: shared Gathering pile-VP state; other-specify: self-trash timing (PlayAction-before-move) | `cards_empires.go:farmers_market` |
| `forum` | omitted clause | When you gain this +1 Buy omitted (no gain hook). Core effect exact | on-gain hook | `cards_empires.go:forum` |
| `gladiator` | approx | Reveal heuristic picks hand card opponent lacks (cheapest first); on failure $1 exact and one Gladiator removed supply-to-trash, uncovering Fortune implicit because Fortune is separate pile (header) | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_empires.go:gladiator` |
| `fortune` | omitted clause | When gained gain Gold per Gladiator in play omitted (no gain hook); split-pile setup (buyable before Gladiator empties) | on-gain hook; setup/deck (split pile) | `cards_empires.go:fortune` |
| `groundskeeper` | approx | Approx: VP tokens equal Victory cards in GainedThisTurn so far; gains after playing Groundskeeper not hooked, counts earlier same-turn Victory gains instead | on-gain hook | `cards_empires.go:groundskeeper` |
| `legionary` | choice-only | (Exact; heuristic always reveals Gold when held) | other-specify: bot choice — no new mechanic | `cards_empires.go:legionary` |
| `overlord` | approx + omitted | Command type omitted; Approx invokes chosen supply Action PlayAction in place (card stays in supply, no hand/in-play movement, move/trash effects diverge); choice heuristic buy-priority then alphabetical; fallback +1 Card/+1 Action documented | other-specify: Command-from-Supply play; other-specify: bot choice — no new mechanic | `cards_empires.go:overlord` |
| `patrician` | setup-only | Split pile (Patrician/Emporium): own pile, top-only order NOT modelled | setup/deck (split pile) | `cards_empires.go:patrician` |
| `emporium` | omitted clause | When you gain this, if 5+ Actions in play +2VP omitted (no gain hook); split-pile setup | on-gain hook; setup/deck (split pile) | `cards_empires.go:emporium` |
| `settlers` | setup-only | Split pile (Settlers/Bustling Village): own pile, top-only order NOT modelled (played effect exact heuristic take Copper when available) | setup/deck (split pile) | `cards_empires.go:settlers` |
| `bustling_village` | setup-only | Split pile: own pile, top-only order NOT modelled | setup/deck (split pile) | `cards_empires.go:bustling_village` |
| `temple` | omitted clause | Gathering type omitted; pile accumulation omitted (no shared pile state / gain hook): when you gain Temple take pile VP not implemented. Trash up to 3 distinct names exact | other-specify: shared Gathering pile-VP state; on-gain hook | `cards_empires.go:temple` |
| `villa` | omitted clause | When you gain this put into hand/+1 Action/Buy-phase return to Action phase: gain/phase-return omitted (no hooks). Top line exact | on-gain hook; other-specify: phase return (Buy to Action) | `cards_empires.go:villa` |
| `wild_hunt` | omitted clause | Gathering type omitted; Approx always choose +3 Cards; pile VP (both modes) omitted | other-specify: shared Gathering pile-VP state; on-gain hook; other-specify: bot choice — no new mechanic | `cards_empires.go:wild_hunt` |
| `humble_castle` | setup-only | Castle pile: separate card/pile instead of single Castle pile (only top Castle gainable in paper); Castle type omitted, tracked by empiresCastleIDs (section header lines 456, 528-529) | setup/deck (castle pile) | `cards_empires.go:humble_castle` |
| `crumbling_castle` | approx + omitted | When gain or trash +1VP and gain Silver omitted except on-trash via own trashing cards (empiresAfterTrash local hook); castle-pile setup | on-gain hook; on-trash hook; setup/deck (castle pile) | `cards_empires.go:crumbling_castle` |
| `small_castle` | approx + omitted | Approx trashes another Castle from hand (including itself would resurrect via PlayActionFromHand, self-trash omitted), then gains cheapest Castle in supply (paper: only top Castle gainable); castle-pile setup | other-specify: self-trash timing (PlayAction-before-move); setup/deck (castle pile) | `cards_empires.go:small_castle` |
| `haunted_castle` | omitted clause | When gained during your turn gain Gold and each other player with 5+ cards puts 2 on deck omitted (no gain hook); castle-pile setup | on-gain hook; setup/deck (castle pile) | `cards_empires.go:haunted_castle` |
| `opulent_castle` | approx | Approx discard all Victory cards in hand except Opulent itself (discarding played copy from hand would resurrect it); castle-pile setup | other-specify: self-discard-from-hand timing; setup/deck (castle pile) | `cards_empires.go:opulent_castle` |
| `sprawling_castle` | omitted clause | When gained gain Duchy or 3 Estates omitted (no gain hook); castle-pile setup | on-gain hook; setup/deck (castle pile) | `cards_empires.go:sprawling_castle` |
| `grand_castle` | omitted clause | When gained reveal hand +1VP per Victory in hand/play omitted (no gain hook); castle-pile setup | on-gain hook; setup/deck (castle pile) | `cards_empires.go:grand_castle` |
| `kings_castle` | setup-only | Castle pile: separate pile instead of single Castle pile; Castle type omitted (section header) | setup/deck (castle pile) | `cards_empires.go:kings_castle` |

**Faithful-by-default (no approximation comment; not listed above):** `chariot_race`, `city_quarter`, `royal_blacksmith`, `sacrifice`.

## Nocturne — `cards_nocturne.go` (48 registrations; 47 flagged, 26 with omitted clauses)

*Kingdom incl. Fate/Doom, Night, Heirlooms, Spirits/Zombies/Wish/Bat. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header (lines 5-20): Night cards also carry Action type so engine can play them (PlayActionFromHand requires Action); played during Action phase instead of separate Night phase. Duration deferrals use NextTurn* where possible.
- Fate/Doom: no Boon/Hex deck. nocturneBoon/nocturneHex pick a beneficial wiki Boon/Hex effect heuristically for current state and apply that text (helpers lines 22-56: Boon = gain up-to-$4 if priorities name one, else draw2/discard2 Wind, else +1 Action/+$1 Field keep-until-cleanup ignored; Hex = Locusts/Fear/Poverty/Plague by state, same-Hex-to-all details not modelled).
- State cards (Deluded, Envious, Miserable, Twice Miserable, Lost in the Woods) omitted entirely: no registration, no faked VP.
- Heirlooms do not replace a starting Copper (starting deck unchanged); registered as ordinary Treasures, auto-supply gives them piles (documented simplification). Section header lines 647-648 repeats starting-Copper replacement omitted.
- Nocturne Wishing Well NOT registered: ID wishing_well is Intrigue existing card, skipped to avoid registry collision.
- Section headers: Fate section 'Boon approximated inline by nocturneBoon' (line 178), Doom section 'Hex approximated inline by nocturneHex' (line 252), non-supply extras header (lines 716-718) auto-supply gives each Spirit/Zombie/Wish/Bat a pile (documented simplification), * costs not buyable in real game.
- Night-type IDs in file: vampire, werewolf, changeling, cobbler, crypt, den_of_sin, devils_workshop, exorcist, ghost_town, guardian, monastery, night_watchman, raider, bat, ghost (15). Fate IDs (8): bard, blessed_village, druid, fool, pixie, sacred_grove, tracker, idol. Doom IDs (6): cursed_village, leprechaun, skulk, tormentor, vampire, werewolf.

### Landscape / non-card content omitted entirely

- State cards omitted entirely (5): Deluded, Envious, Miserable, Twice Miserable, Lost in the Woods (no registration, no faked VP).
- Nocturne Wishing Well skipped (1 card): same name/ID as Intrigue wishing_well, registry collision avoided.
- Boon deck and Hex deck have no engine deck/draw; effects approximated inline by nocturneBoon/nocturneHex helpers (see global).
- Heirloom starting-Copper replacement omitted for 7 Heirlooms: cursed_gold, goat, haunted_mirror, lucky_coin, magic_lamp, pasture, pouch.

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `bard` | approx | Fate: receive Boon approximated inline by nocturneBoon (no Boon deck draw), per section header and helper | boon/hex deck | `cards_nocturne.go:bard` |
| `blessed_village` | approx + omitted | Approx on-play Boon immediately (no Boon deck); on-gain trigger and now-or-next-turn deferral choice omitted (no gain hook) | boon/hex deck; on-gain hook | `cards_nocturne.go:blessed_village` |
| `druid` | approx + omitted | Receive one of 3 set-aside Boons: setup omitted, boon-deck draw approximated by nocturneBoon | boon/hex deck; setup/deck (fate setup (3 set-aside Boons)) | `cards_nocturne.go:druid` |
| `fool` | approx + omitted | Approx always 3 Boons via nocturneBoon; Lost in the Woods state omitted (no state tracking) | boon/hex deck; other-specify: state-card tracking (Lost in the Woods) | `cards_nocturne.go:fool` |
| `pixie` | approx | Discard top Boon approximated by nocturneBoon (no Boon deck to discard); heuristic trash self for second Boon only with large hand | boon/hex deck; other-specify: bot choice — no new mechanic | `cards_nocturne.go:pixie` |
| `sacred_grove` | approx + omitted | Boon via nocturneBoon; sharing clause (each other player may receive it if no +$1) omitted (no shared boon concept) | boon/hex deck | `cards_nocturne.go:sacred_grove` |
| `tracker` | approx + omitted | Boon only via nocturneBoon; while-in-play gained-cards-may-go-on-top gain hook omitted (no gain hook) | boon/hex deck; on-gain hook | `cards_nocturne.go:tracker` |
| `idol` | approx + omitted | Approx: TreasureEffect has no kingdom/opponent, Boon is lite Draw+Coins and even-Curse clause omitted (documented) | treasure-full signature; boon/hex deck | `cards_nocturne.go:idol` |
| `cursed_village` | approx + omitted | Approx Hex applied on play to self via nocturneHex; on-gain receive-Hex trigger omitted (no gain hook in docblock) | boon/hex deck; on-gain hook | `cards_nocturne.go:cursed_village` |
| `leprechaun` | approx | Doom Hex approximated inline by nocturneHex (no Hex deck); self counted as in play (+1) because PlayAction runs before append | boon/hex deck | `cards_nocturne.go:leprechaun` |
| `skulk` | approx + omitted | Hex via nocturneHex (no Hex deck); on-gain Gold omitted (no gain hook) | boon/hex deck; on-gain hook | `cards_nocturne.go:skulk` |
| `tormentor` | approx | Doom Hex approximated inline by nocturneHex (no Hex deck), per Doom section header | boon/hex deck | `cards_nocturne.go:tormentor` |
| `vampire` | approx + omitted | DEVIATION: Bat exchange approximated as gaining Werewolf to discard and decrementing Vampire, inside PlayAction instead of discard-from-play timing; Night played in Action phase; Doom Hex via nocturneHex | boon/hex deck; night phase; discard-from-play/cleanup hook | `cards_nocturne.go:vampire` |
| `werewolf` | approx + omitted | Approx Action-phase mode only (+3 Cards); Night-mode Hex omitted (no phase context); Doom Hex via nocturneHex | night phase; boon/hex deck | `cards_nocturne.go:werewolf` |
| `changeling` | approx + omitted | On-gain exchange (gain $3+ may exchange) omitted (no gain hook); Approx only trashes self if copy target in play exists; Night card played in Action phase per header | night phase; on-gain hook | `cards_nocturne.go:changeling` |
| `cobbler` | approx | Approx gain-to-hand happens immediately (Duration deferral approximated); Night in Action phase | night phase; duration persistence | `cards_nocturne.go:cobbler` |
| `crypt` | approx | Approx all Treasures in play return to hand immediately (set-aside and per-turn return timing approximated; no set-aside storage on Player used); Night in Action phase | night phase; set-aside zone; duration persistence | `cards_nocturne.go:crypt` |
| `den_of_sin` | approx + omitted | NextTurnCards+=2 timing exact but gained-to-hand instruction omitted; Night in Action phase | night phase; duration persistence; other-specify: gained-to-hand destination | `cards_nocturne.go:den_of_sin` |
| `devils_workshop` | approx | Amounts/destinations exact per docblock, but Night card played in Action phase instead of Night phase (header) | night phase | `cards_nocturne.go:devils_workshop` |
| `exorcist` | approx | Approx highest-cost cheaper Spirit with supply gained to discard; Night in Action phase; Spirit piles are auto-supply piles (non-supply extras header) | night phase; setup/deck (spirit piles) | `cards_nocturne.go:exorcist` |
| `ghost_town` | approx + omitted | NextTurnCards/Actions exact amounts/timing, gained-to-hand omitted; Night-Duration in Action phase | night phase; duration persistence; other-specify: gained-to-hand destination | `cards_nocturne.go:ghost_town` |
| `guardian` | approx + omitted | Approx NextTurnCoins only: attack-block has no engine hook/field and is ignored (documented), gained-to-hand omitted; Night in Action phase | night phase; attack block; duration persistence; other-specify: gained-to-hand destination | `cards_nocturne.go:guardian` |
| `monastery` | approx + omitted | Approx trashes from hand only (chooseTrashFromHand heuristic); in-play Copper alternative omitted; Night in Action phase | night phase; other-specify: trash-from-play alternative | `cards_nocturne.go:monastery` |
| `night_watchman` | approx + omitted | Approx discards only Curses/Estates (oracle-style heuristic), rest back original order; gained-to-hand omitted; Night in Action phase | night phase; other-specify: gained-to-hand destination; other-specify: bot choice — no new mechanic | `cards_nocturne.go:night_watchman` |
| `raider` | approx + omitted | Approx first matching in-play card discarded; reveal-if-you-can't clause omitted; NextTurnCoins exact +$3; Night in Action phase | night phase; duration persistence | `cards_nocturne.go:raider` |
| `cemetery` | omitted clause | On gain trash up to 4 from hand omitted (no gain hook); 2 VP exact | on-gain hook | `cards_nocturne.go:cemetery` |
| `faithful_hound` | omitted clause | DEVIATION (documented): no discard hook, so set-aside reaction (discard from hand other than Clean-up, return at end of turn) is not implemented; PlayAction simply draws 2 | on-discard hook; set-aside zone | `cards_nocturne.go:faithful_hound` |
| `necromancer` | approx + omitted | Setup puts 3 Zombies in trash (no setup hook); Approx: Zombie in trash if any, else any non-Duration Action in trash, else Zombie Spy stand-in played; played card stays in trash | setup/deck (zombies in trash); other-specify: stand-in if trash empty | `cards_nocturne.go:necromancer` |
| `pooka` | choice-only | Approx: trashes lowest-cost such Treasure in hand if any | other-specify: bot choice — no new mechanic | `cards_nocturne.go:pooka` |
| `secret_cave` | choice-only | Approx: if holding 3+ cards discard 3 (mandatory-discard heuristic) and grant NextTurnCoins+=3 (exact amount/timing) | other-specify: bot choice — no new mechanic | `cards_nocturne.go:secret_cave` |
| `shepherd` | choice-only | Approx choice: discards all Victory cards in hand (+2 Cards per card discarded) | other-specify: bot choice — no new mechanic | `cards_nocturne.go:shepherd` |
| `tragic_hero` | choice-only | Approx: gains buy-priority Treasure, else Gold/Silver/Copper in that order | other-specify: bot choice — no new mechanic | `cards_nocturne.go:tragic_hero` |
| `cursed_gold` | approx + omitted | Approx: phantom Curse added to discard (TreasureEffect has no kingdom, supply pile not decremented); Heirloom starting-Copper replacement omitted (header) | treasure-full signature; setup/deck (heirloom starting deck) | `cards_nocturne.go:cursed_gold` |
| `goat` | approx | Approx: trashes Curse/Estate/Copper from hand if held; kingdom trash counter not incremented (no kingdom in TreasureEffect); Heirloom setup omitted | treasure-full signature; setup/deck (heirloom starting deck) | `cards_nocturne.go:goat` |
| `haunted_mirror` | approx + omitted | Approx: on-trash Ghost clause omitted (no trash hook), $1 exact; Heirloom setup omitted | on-trash hook; setup/deck (heirloom starting deck) | `cards_nocturne.go:haunted_mirror` |
| `lucky_coin` | approx + omitted | Approx: phantom Silver to discard (no kingdom in TreasureEffect, supply not decremented); Heirloom setup omitted | treasure-full signature; setup/deck (heirloom starting deck) | `cards_nocturne.go:lucky_coin` |
| `magic_lamp` | approx + omitted | Approx: trash-for-3-Wishes clause omitted (TreasureEffect has no kingdom to trash/gain through), $1 exact; Heirloom setup omitted | treasure-full signature; setup/deck (heirloom starting deck) | `cards_nocturne.go:magic_lamp` |
| `pasture` | setup-only | Heirloom registered as ordinary Treasure with auto-supply pile; starting-Copper replacement omitted (header), no per-card Approx on effect | setup/deck (heirloom starting deck) | `cards_nocturne.go:pasture` |
| `pouch` | setup-only | Heirloom starting-Copper replacement omitted (header), no per-card Approx on effect | setup/deck (heirloom starting deck) | `cards_nocturne.go:pouch` |
| `bat` | approx + omitted | Approx: replaces exchange with gaining Vampire to discard (self return-to-pile omitted); Night played in Action phase; non-supply pile auto-supply simplification | night phase; other-specify: exchange/return-to-pile; setup/deck (non-supply pile) | `cards_nocturne.go:bat` |
| `ghost` | approx | Approx: found Action played twice immediately (Duration set-aside and deferral approximated); Night in Action phase; Spirit auto-supply pile simplification | night phase; set-aside zone; duration persistence; setup/deck (spirit piles) | `cards_nocturne.go:ghost` |
| `imp` | setup-only | Spirit non-supply extra: auto-supply gives it a pile (documented simplification, * cost not buyable in real game); played effect has no per-card Approx | setup/deck (spirit piles) | `cards_nocturne.go:imp` |
| `wish` | omitted clause | Approx return-to-pile omitted (PlayActionFromHand would double-decrement hand); gain-to-hand up to $6 exact bound; non-supply pile simplification | other-specify: return-to-pile timing; setup/deck (non-supply pile) | `cards_nocturne.go:wish` |
| `will_o_wisp` | approx | Approx: revealed card costing more than $2 is discarded (put-back ordering approximated); Spirit auto-supply pile simplification | other-specify: reveal put-back ordering; setup/deck (spirit piles); other-specify: bot choice — no new mechanic | `cards_nocturne.go:will_o_wisp` |
| `zombie_apprentice` | setup-only | Zombie non-supply extra: auto-supply pile simplification (non-supply extras header); no per-card Approx on effect | setup/deck (non-supply pile) | `cards_nocturne.go:zombie_apprentice` |
| `zombie_mason` | setup-only | Zombie non-supply extra: auto-supply pile simplification; no per-card Approx on effect | setup/deck (non-supply pile) | `cards_nocturne.go:zombie_mason` |
| `zombie_spy` | choice-only | Approx choice: discard Curses/Victory, put others back on top; plus Zombie non-supply auto-supply pile simplification | setup/deck (non-supply pile); other-specify: bot choice — no new mechanic | `cards_nocturne.go:zombie_spy` |

**Faithful-by-default (no approximation comment; not listed above):** `conclave`.

## Renaissance — `cards_renaissance.go` (25 registrations; 20 flagged, 13 with omitted clauses)

*25 Kingdom cards. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header OMITTED entirely (lines 22-34): all 20 Projects; all 5 Artifacts (local one-time approximations on Flag Bearer/Border Guard/Swashbuckler/Treasurer, no artifact-holding state); Scepter Command type (no CardType constant, registered Treasure-only).
- Engine limitations (lines 36-47): no gain hook, no trash hook, no general reveal hook, no Cleanup hook, no set-aside mat; on-gain/on-trash triggers cannot fire from other cards, none faked in PlayAction/PlayTreasure. PlayActionFromHand appends played card to CardsInPlay AFTER PlayAction returns, so played card cannot cleanly remove itself in all paths.

### Landscape / non-card content omitted entirely

- Projects omitted entirely (20): Academy, Barracks, Canal, Capitalism, Cathedral, Citadel, City Gate, Crop Rotation, Exploration, Fair, Fleet, Guildhall, Innovation, Pageant, Piazza, Road Network, Sewers, Silos, Sinister Plot, Star Chart.
- Artifacts omitted (5): Flag, Horn, Key, Lantern, Treasure Chest (no artifact-holding state; one-time payoff approximations on Swashbuckler and Treasurer-Key omission noted per card).

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `acting_troupe` | approx | Approx: self-trash uses TrashCardFromHand on copy still in hand (treasure_map/pixie precedent); via PlayActionFromHand caller re-appends it to CardsInPlay, so trash exact for direct PlayAction calls, approximate in full turns. Villager count exact | other-specify: self-trash timing (PlayAction-before-move) | `cards_renaissance.go:acting_troupe` |
| `border_guard` | approx + omitted | Approx keep/discard choice is heuristic (Action, then Treasure, then highest cost); Lantern/Horn artifact payoff omitted (Artifacts not implemented) | other-specify: artifact state (Lantern/Horn); other-specify: bot choice — no new mechanic | `cards_renaissance.go:border_guard` |
| `cargo_ship` | approx + omitted | Approx: no gain hook and no set-aside mat, specific gained card cannot be set aside; NextTurnCards+1 unconditional (overstates when nothing gained, card comes from deck not Supply) | on-gain hook; set-aside zone; duration persistence | `cards_renaissance.go:cargo_ship` |
| `ducat` | omitted clause | Approx: on-gain Copper-trash omitted (no gain hook, NOT faked in PlayTreasure) | on-gain hook | `cards_renaissance.go:ducat` |
| `experiment` | omitted clause | Only +2 Cards/+1 Action modelled. Return-to-pile omitted (Horse/Wish precedent, cannot cleanly self-remove mid-effect) and on-gain second Experiment omitted (no gain hook) | other-specify: return-to-pile timing; on-gain hook | `cards_renaissance.go:experiment` |
| `flag_bearer` | omitted clause | +$2 exact. Flag artifact (draw +1 Card when drawing hand in Clean-up) omitted: Artifacts not implemented, no on-gain/on-trash hook, Cleanup draws fixed 5, no benefit faked | other-specify: artifact state (Flag); on-gain hook; on-trash hook; discard-from-play/cleanup hook | `cards_renaissance.go:flag_bearer` |
| `improve` | approx | Approx: Clean-up trash/gain approximated at play time (no Cleanup hook): trashes most valuable eligible Action already in play, falling back to Improve itself; Actions played after Improve not eligible, unlike real card | discard-from-play/cleanup hook | `cards_renaissance.go:improve` |
| `lackeys` | omitted clause | Approx: +2 Cards exact; on-gain +2 Villagers omitted (no gain hook, not faked in PlayAction) | on-gain hook | `cards_renaissance.go:lackeys` |
| `mountain_village` | choice-only | Exact structure; which discard-pile card is taken is heuristic choice in renaissanceDiscardCardToHand | other-specify: bot choice — no new mechanic | `cards_renaissance.go:mountain_village` |
| `inventor` | choice-only | Exact amounts; gain target uses buy-priority heuristics (renaissanceChooseGainUpTo) | other-specify: bot choice — no new mechanic | `cards_renaissance.go:inventor` |
| `patron` | approx + omitted | Approx: no general reveal hook, Reaction approximated locally only when own Border Guard/Seer reveals Patron (renaissancePatronCoffers); reveals by other cards/effects do not trigger it | reaction window | `cards_renaissance.go:patron` |
| `priest` | omitted clause | Approx: +$2 and mandatory trash exact; rest-of-turn +$2-per-trash clause omitted (trashing inside other cards via TrashCardFromHand with no trash hook, subsequent trashes cannot pay it) | on-trash hook | `cards_renaissance.go:priest` |
| `research` | approx | Approx: set-aside count exact (trashed cost) but set-aside itself is NextTurnCards drawn next turn from then-current deck, not removed now and handed over next turn | set-aside zone; duration persistence | `cards_renaissance.go:research` |
| `scepter` | omitted clause | Approx always +$2 choice; replay clause omitted: TreasureEffect func(owner,quantity) no opponent/kingdom, replaying Action with nil params unsafe; Command type omitted (no constant) | treasure-full signature | `cards_renaissance.go:scepter` |
| `sculptor` | choice-only | Exact (gain to hand up to $4, Treasure check); target uses buy-priority heuristics | other-specify: bot choice — no new mechanic | `cards_renaissance.go:sculptor` |
| `silk_merchant` | omitted clause | Approx: +2 Cards/+1 Buy exact; on-gain/on-trash tokens omitted (no gain/trash hooks, not faked in PlayAction) | on-gain hook; on-trash hook | `cards_renaissance.go:silk_merchant` |
| `spices` | omitted clause | Approx: $2/+1 Buy per copy exact; on-gain +2 Coffers omitted (no gain hook) | on-gain hook | `cards_renaissance.go:spices` |
| `swashbuckler` | approx + omitted | Treasure Chest artifact omitted; one-time approximation: meeting 4+ Coffers condition immediately gains one Gold here, does not recur later turns (no artifact state) | other-specify: artifact state (Treasure Chest) | `cards_renaissance.go:swashbuckler` |
| `treasurer` | approx + omitted | +$3 exact; choice heuristic gain-from-trash else trash-from-hand else nothing; Key artifact option omitted (Artifacts not implemented) | other-specify: artifact state (Key); other-specify: bot choice — no new mechanic | `cards_renaissance.go:treasurer` |
| `villain` | choice-only | Exact structure; which qualifying ($2+) card opponent discards is a heuristic (renaissanceVillainDiscardChoice) | other-specify: bot choice — no new mechanic | `cards_renaissance.go:villain` |

**Faithful-by-default (no approximation comment; not listed above):** `hideout`, `old_witch`, `recruiter`, `scholar`, `seer`.

## Menagerie (expansion file) — `cards_menagerie_expansion.go` (31 registrations; 29 flagged, 18 with omitted clauses)

*30 Kingdom cards + Horse. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header OMITTED entirely (lines 11-15): Events (20 named, list ends '...') and Ways (20 Ways listed as 'Way of the Butterfly ... Way of the Worm'); no engine support for buying Events or Ways.
- No on-gain/on-buy/reaction trigger hooks, so when-you-gain and reaction texts cannot fire at right time.
- No variable-cost support: Destrier, Fisherman, Wayfarer and alternate payment of Animal Fair keep static printed cost.
- TreasureEffect receives no Kingdom, so Stockpile/Supplies cannot touch Supply from PlayTreasure.

### Landscape / non-card content omitted entirely

- Events omitted (20 named in file, ending '...'): Alliance, Banish, Bargain, Commerce, Delay, Demand, Desperation, Enclave, Enhance, Gamble, Invest, March, Populate, Pursue, Reap, Ride, Seize the Day, Stampede, Toil, Transport.
- Ways omitted (20, not individually enumerated in file beyond 'Way of the Butterfly ... Way of the Worm').

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `horse` | omitted clause | Approximation: return-to-pile (card trashing itself as played) cannot happen because PlayActionFromHand appends played card to CardsInPlay after PlayAction; only +2 Cards/+1 Action modelled | other-specify: return-to-pile timing | `cards_menagerie_expansion.go:horse` |
| `animal_fair` | omitted clause | Approximation: alternate payment (trash Action from hand instead of paying cost) happens at buy time, which PurchasePhase cannot do; played effect exact | on-buy hook; other-specify: alternate buy-time payment | `cards_menagerie_expansion.go:animal_fair` |
| `barge` | approx | Approximation: either-now-or-next-turn choice collapsed to now (Duration effect taken immediately) | duration persistence | `cards_menagerie_expansion.go:barge` |
| `black_cat` | approx + omitted | Approximation: no turn tracking in PlayAction and no reaction trigger, off-turn Curse collapsed into PlayAction (opponent gains Curse); on own turn real card just draws 2; gain-Victory reaction has no trigger hook | reaction window; on-gain hook; other-specify: turn tracking | `cards_menagerie_expansion.go:black_cat` |
| `bounty_hunter` | choice-only | Faithful including sole-copy Exile condition; heuristic: exiled card is usual discard choice | other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:bounty_hunter` |
| `camel_train` | omitted clause | Played effect faithful; on-gain Gold exile approximated away (no on-gain hook) | on-gain hook | `cards_menagerie_expansion.go:camel_train` |
| `cardinal` | choice-only | Faithful; heuristic exiles most expensive card in $3-$6 range | other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:cardinal` |
| `cavalry` | omitted clause | Played effect exact; on-gain effect approximated away (no on-gain hook, engine has no phase-return) | on-gain hook; other-specify: phase return (Buy to Action) | `cards_menagerie_expansion.go:cavalry` |
| `destrier` | omitted clause | Approximation: variable cost (costs $1 less per card gained this turn) not modelled, static $6; played effect exact | other-specify: variable cost | `cards_menagerie_expansion.go:destrier` |
| `displace` | choice-only | Faithful; heuristic picks usual discard choice to exile | other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:displace` |
| `falconer` | omitted clause | Approximation: reaction half (other player gains 2+-type card, may play from hand) has no trigger hook; played as Action gains card costing at most $4 to hand (buy-priority heuristic) | reaction window; on-gain hook; other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:falconer` |
| `fisherman` | omitted clause | Approximation: variable cost (costs $3 less if discard empty) not modelled, static $5; played effect exact | other-specify: variable cost | `cards_menagerie_expansion.go:fisherman` |
| `gatekeeper` | omitted clause | Approximation: +$3 next turn exact (NextTurnCoins); until-then exile-on-gain attack has no trigger hook and is omitted | on-gain hook; duration persistence | `cards_menagerie_expansion.go:gatekeeper` |
| `goatherd` | approx + omitted | Approximation: opponent last-turn trash count not tracked, so +Cards is 0; optional trash uses usual trash heuristic | other-specify: cross-turn trash history; other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:goatherd` |
| `groom` | choice-only | Faithful structure/type branch exact; heuristic chooses via buy priorities | other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:groom` |
| `hostelry` | omitted clause | Approximation: on-gain discard-Treasures-for-Horses effect has no hook and is omitted; played effect exact | on-gain hook | `cards_menagerie_expansion.go:hostelry` |
| `hunting_lodge` | choice-only | Approximation: 'may discard hand for +5 Cards' is heuristic, discard whole hand only when nearly empty (at most 2 cards) | other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:hunting_lodge` |
| `kiln` | approx | Approximation: no next-card-play hook, so copy gained is Action player would play next (first action-priority card still in hand); if none, only +$2 | other-specify: next-play hook | `cards_menagerie_expansion.go:kiln` |
| `livery` | omitted clause | Approximation: this-turn on-gain Horse (gain $4+) has no trigger hook, only +$3 modelled | on-gain hook | `cards_menagerie_expansion.go:livery` |
| `mastermind` | approx + omitted | Approximation: no next-turn replay hook, immediately replays most recent Action in play twice more (three plays total) and Duration stay-in-play tracking omitted | duration persistence; other-specify: next-turn replay hook | `cards_menagerie_expansion.go:mastermind` |
| `sanctuary` | choice-only | Faithful; heuristic exiles usual discard choice | other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:sanctuary` |
| `scrap` | choice-only | Faithful structure; heuristic chooses options in printed order one per $1 of trashed cost (capped at six distinct), usual trash choice | other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:scrap` |
| `sheepdog` | omitted clause | Approximation: on-gain reaction (may play from hand when you gain) has no trigger hook; played effect exact | on-gain hook; reaction window | `cards_menagerie_expansion.go:sheepdog` |
| `sleigh` | omitted clause | Approximation: discard-to-put-gained-card-hand/deck reaction has no trigger hook; played effect exact | reaction window; on-gain hook | `cards_menagerie_expansion.go:sleigh` |
| `snowy_village` | omitted clause | Approximation: ignore-further-Actions rider not tracked (engine has no per-turn action cap); rest exact | other-specify: per-turn action cap | `cards_menagerie_expansion.go:snowy_village` |
| `stockpile` | approx | Approximation: PlayTreasure runs before engine moves played copy hand-to-CardsInPlay-to-discard, so exile recorded on mat but engine also discards played copy in Clean-up | discard-from-play/cleanup hook; set-aside zone | `cards_menagerie_expansion.go:stockpile` |
| `supplies` | approx | Approximation: TreasureEffect gets no Kingdom, Horse pile not decremented; Horse put on deck and counted in Cards directly | treasure-full signature | `cards_menagerie_expansion.go:supplies` |
| `village_green` | approx + omitted | Approximation: now-or-next-turn choice collapsed to now; discard-and-reveal reaction (discard other than Clean-up) has no trigger hook and is omitted | duration persistence; reaction window; on-discard hook | `cards_menagerie_expansion.go:village_green` |
| `wayfarer` | omitted clause | Approximation: variable cost (same cost as last other card gained this turn) not modelled, static $6; played effect exact, 'may gain Silver' taken heuristically (always when available) | other-specify: variable cost; other-specify: bot choice — no new mechanic | `cards_menagerie_expansion.go:wayfarer` |

**Faithful-by-default (no approximation comment; not listed above):** `coven`, `paddock`.

## Allies — `cards_allies.go` (49 registrations; 43 flagged, 20 with omitted clauses)

*25 normal piles + 6 split piles (24 cards). File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header (lines 5-13): 31 Kingdom piles = 25 normal + 6 split piles. Split piles registered as separate cards with own supply piles (documented simplification: paper cheaper-on-top only-top-buyable and rotation to bottom neither modelled). Split section header lines 865-867 repeats own-pile simplification, rotation clauses omitted per card where printed.
- Ally landscape cards (23 Allies named in header lines 44-50) NOT registered: engine has no favor-spending phase, Ally abilities cannot be folded into Kingdom effects. Favor gains on Kingdom cards increment Player.Favors exactly; favor spending omitted (documented, not invented).
- CardType constants for Liaison, Augur, Clash, Fort, Odyssey, Townsfolk, Wizard do not exist, secondary types omitted from Types sets (Attack/Duration ARE used). Liaison grants Favors solely via each card printed text, modelled.
- No on-gain/on-trash/on-discard-from-play/start-of-next-turn hooks for arbitrary card text; PlayAction runs while played card still in Hand. Triggers needing those hooks omitted/folded per card (Galleria, Guildmaster, Garrison, Skirmisher, Highwayman, Warlord, Lich, Voyage, Conjurer, Royal Galley, Contract, Territory, Sycophant, Merchant Camp, Tent, Student, Importer).
- Split-pile rotation (rotate Augurs etc. and Battle Plan rotate any Supply pile) cannot be expressed: each split card own pile, rotate clauses omitted.
- Duration next-turn effects use NextTurnCards without Duration card staying in play.
- TreasureEffect has no Kingdom parameter, so Sunken Treasure gain-an-Action on-play effect cannot reach Supply and is omitted.

### Landscape / non-card content omitted entirely

- Allies (landscape) omitted entirely (23): Architects' Guild, Band of Nomads, Cave Dwellers, Circle of Witches, City-state, Coastal Haven, Crafters' Guild, Desert Guides, Family of Inventors, Fellowship of Scribes, Forest Dwellers, Gang of Pickpockets, Island Folk, League of Bankers, League of Shopkeepers, Market Towns, Mountain Folk, Order of Astrologers, Order of Masons, Peaceful Cult, Plateau Shepherds, Trappers' Lodge, Woodworkers' Guild. No favor-spending phase.
- Split piles (6 groups, 24 cards as separate piles): Augurs (Herb Gatherer, Acolyte, Sorceress, Sibyl), Clashes (Battle Plan, Archer, Warlord, Territory), Forts (Tent, Garrison, Hill Fort, Stronghold), Odysseys (Old Map, Voyage, Sunken Treasure, Distant Shore), Townsfolk (Town Crier, Blacksmith, Miller, Elder), Wizards (Student, Conjurer, Sorcerer, Lich). Rotation clauses omitted where printed (see rows).

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `sycophant` | omitted clause | Below-line when-you-gain-or-trash-this +2 Favors omitted: engine has no on-gain or on-trash hook for this card own events | on-gain hook; on-trash hook | `cards_allies.go:sycophant` |
| `bauble` | approx + omitted | Approx engine picks +1 Buy and +1 Coin (two different options); on-gain topdeck option (when you gain, may put onto deck) needs on-gain hook | on-gain hook; other-specify: bot choice — no new mechanic | `cards_allies.go:bauble` |
| `merchant_camp` | omitted clause | Below-line when-discard-from-play may-put-onto-deck omitted: engine has no discard-from-play hook | discard-from-play/cleanup hook | `cards_allies.go:merchant_camp` |
| `sentinel` | choice-only | Approx: trash revealed Curses/Estates/Coppers (up to 2), keep rest on top in original order | other-specify: bot choice — no new mechanic | `cards_allies.go:sentinel` |
| `importer` | approx + omitted | Setup each player +4 Favors omitted (setup ability, engine has no setup hook); Approx gain up-to-$5 immediately (Duration deferral folded) | kingdom selection; duration persistence | `cards_allies.go:importer` |
| `broker` | approx + omitted | Approx engine chooses +1 Card per $1 (fallback Coins) since Favors cannot be spent in this engine (favor option never chosen) | favor spending; other-specify: bot choice — no new mechanic | `cards_allies.go:broker` |
| `courier` | choice-only | Approx choice: Actions before Treasures, by play priority | other-specify: bot choice — no new mechanic | `cards_allies.go:courier` |
| `innkeeper` | choice-only | Approx engine picks mode by deck/hand size | other-specify: bot choice — no new mechanic | `cards_allies.go:innkeeper` |
| `royal_galley` | approx | Approx chosen Action played twice now (once now, once as folded next-turn replay); engine has no set-aside queue. Duration Actions excluded as printed | set-aside zone; duration persistence | `cards_allies.go:royal_galley` |
| `town` | choice-only | Approx cantrip mode while Actions remain, else money mode | other-specify: bot choice — no new mechanic | `cards_allies.go:town` |
| `barbarian` | approx | Shared-type gain checks use engine available CardTypes (Liaison and split-group types not modelled as types) | other-specify: missing card types (shared-type gain) | `cards_allies.go:barbarian` |
| `contract` | approx | Approx set-aside Action put on top of deck (survives Cleanup) and +1 Action queued next turn; engine has no set-aside-to-next-turn play queue | set-aside zone; duration persistence | `cards_allies.go:contract` |
| `galleria` | approx | Approx on-gain trigger needs hook engine does not have, so +1 Buy granted immediately (folded, assumes $3/$4 gain this turn) | on-gain hook | `cards_allies.go:galleria` |
| `guildmaster` | approx | Approx per-gain trigger folded to single immediate +1 Favor (assumes at least one gain this turn) | on-gain hook | `cards_allies.go:guildmaster` |
| `highwayman` | approx + omitted | NextTurnCards+=3 exact; Treasure-suppression (first Treasure each other player plays does nothing until then) needs hook in PlayTreasureFromHand and is omitted | attack block; duration persistence | `cards_allies.go:highwayman` |
| `modify` | choice-only | Approx gain mode when trashed $2+ has gainable candidate, else cantrip mode | other-specify: bot choice — no new mechanic | `cards_allies.go:modify` |
| `skirmisher` | omitted clause | Approx on-gain trigger (gain Attack, others discard to 3) needs hook engine does not have and is omitted | on-gain hook | `cards_allies.go:skirmisher` |
| `specialist` | choice-only | Approx Actions preferred and replayed; Treasures played then copy gained | other-specify: bot choice — no new mechanic | `cards_allies.go:specialist` |
| `swap` | approx | Approx cheapest other Action in hand returned when different gainable Action exists; paper restriction against gaining from split pile just returned to not modelled (own piles) | setup/deck (split pile restriction); other-specify: bot choice — no new mechanic | `cards_allies.go:swap` |
| `herb_gatherer` | omitted clause | You may rotate Augurs omitted: own piles (split-pile header) | setup/deck (split pile rotation) | `cards_allies.go:herb_gatherer` |
| `acolyte` | approx | Trash-this-to-gain-Augur: top Augur in paper, approx buy-priority Augur else cheapest available Augur pile; split own piles | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:acolyte` |
| `sorceress` | choice-only | Approx names owner most common card; split-pile own-pile simplification (split header) | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:sorceress` |
| `sibyl` | setup-only | Split-pile own-pile simplification only (split header lines 865-867); no per-card Approx on effect | setup/deck (split pile) | `cards_allies.go:sibyl` |
| `battle_plan` | omitted clause | You may rotate any Supply pile omitted: own piles, no rotation | setup/deck (split pile rotation) | `cards_allies.go:battle_plan` |
| `archer` | choice-only | Approx opponent keeps top action/treasure priority card (else most expensive), you discard their most expensive other card; split own piles | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:archer` |
| `warlord` | approx + omitted | NextTurnCards+=2; play restriction (others cannot play Action they have 2+ copies of in play until then) needs hook in ActionPhase and is omitted; split own piles | other-specify: ActionPhase play restriction; duration persistence; setup/deck (split pile) | `cards_allies.go:warlord` |
| `territory` | omitted clause | Below-line when-gain-this gain Gold per empty Supply pile omitted: no on-gain hook; split own piles | on-gain hook; setup/deck (split pile) | `cards_allies.go:territory` |
| `tent` | omitted clause | Rotate Forts omitted (own piles); below-line discard-from-play may-put-onto-deck omitted: no discard-from-play hook | discard-from-play/cleanup hook; setup/deck (split pile rotation) | `cards_allies.go:tent` |
| `garrison` | approx | Approx per-gain tokens folded to +1 Card next turn (assumes at least one gain this turn); split own piles | on-gain hook; duration persistence; setup/deck (split pile) | `cards_allies.go:garrison` |
| `hill_fort` | choice-only | Approx Actions go to hand (playable now), other gains stay discard with +1 Card/+1 Action; split own piles | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:hill_fort` |
| `stronghold` | choice-only | Approx +3 Coin with big hand (6+) else next-turn cards; split own piles (Duration next-turn branch via NextTurnCards) | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:stronghold` |
| `old_map` | omitted clause | You may rotate Odysseys omitted: own piles | setup/deck (split pile rotation) | `cards_allies.go:old_map` |
| `voyage` | omitted clause | Approx +1 Action only now; extra turn (not 3rd in row) and only-3-cards-played limit need turn-loop hooks engine does not expose | other-specify: extra-turn queue; setup/deck (split pile) | `cards_allies.go:voyage` |
| `sunken_treasure` | no-op (effect omitted) | Approx/omitted: TreasureEffect receives no Kingdom, gain-an-Action cannot be performed from PlayTreasure, effect omitted (documented, not invented); verified empty PlayTreasure body; split own piles | treasure-full signature; setup/deck (split pile) | `cards_allies.go:sunken_treasure` |
| `distant_shore` | setup-only | Split-pile own-pile simplification only (split header); no per-card Approx on effect | setup/deck (split pile) | `cards_allies.go:distant_shore` |
| `town_crier` | approx + omitted | Rotate Townsfolk omitted (own piles); Approx cantrip mode while Action remains, else +2 Coin | setup/deck (split pile rotation); other-specify: bot choice — no new mechanic | `cards_allies.go:town_crier` |
| `blacksmith` | choice-only | Approx draw-to-6 with hand of 4 or fewer (effective hand excl. Blacksmith), else +1 Card/+1 Action; split own piles | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:blacksmith` |
| `miller` | choice-only | Approx pick: best Action by play priority, else best Treasure, else most expensive revealed; split own piles | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:miller` |
| `elder` | omitted clause | Free play modelled; extra-choice rider (choose extra different option this turn) omitted: engine choices are folded heuristics with no choice-resolution hook; split own piles | other-specify: choice-resolution hook; setup/deck (split pile) | `cards_allies.go:elder` |
| `student` | approx + omitted | Rotate Wizards omitted (own piles); favor granted, but putting Student itself onto deck omitted: PlayAction runs before PlayActionFromHand removes/moves played card, self-topdeck cannot be expressed cleanly | setup/deck (split pile rotation); other-specify: self-topdeck timing | `cards_allies.go:student` |
| `conjurer` | omitted clause | Gain modelled; return-to-hand at start of next turn omitted (no start-of-turn hook for specific in-play card, discarded in Cleanup); split own piles | duration persistence; setup/deck (split pile) | `cards_allies.go:conjurer` |
| `sorcerer` | choice-only | Approx each player names most common card; split own piles | setup/deck (split pile); other-specify: bot choice — no new mechanic | `cards_allies.go:sorcerer` |
| `lich` | omitted clause | Below-line when-trash-this discard-and-gain-cheaper-from-trash omitted: no on-trash hook. Skipping a turn needs turn-loop hook and is omitted; split own piles | on-trash hook; other-specify: turn-loop (skip turn); setup/deck (split pile) | `cards_allies.go:lich` |

**Faithful-by-default (no approximation comment; not listed above):** `underling`, `carpenter`, `capital_city`, `emissary`, `hunter`, `marquis`.

## Plunder — `cards_plunder.go` (55 registrations; 50 flagged, 33 with omitted clauses)

*40 Kingdom cards + 15 Loot treasures. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header OMITTED (lines 11-19): 15 Events (no Event support); 15 Traits (no landscape/pile-modifier support, no trait applied anywhere).
- No CardTypeLoot or CardTypeCommand constant: Loot tracked by plunderLootIDs, Flagship Command type omitted from Types. Other wiki types recorded.
- TreasureEffect func(owner,quantity) no Kingdom/opponent: Treasure effects that must gain from Supply (Hammer, Sack of Loot, Silver Mine, Tools, Pickaxe Loot), play Action (Staff), or affect opponent (Sword) cannot be done from PlayTreasure, omitted/flagged per card. Owner-only parts done exactly.
- No gain/buy/start-of-turn/cleanup hooks; Cleanup discards everything in play, so next-time/when-gain/when-trash (except plunderTrashFromHand), start-of-each-turn repeat, multi-turn Duration persistence cannot be tracked. Fixed next-turn amounts use NextTurn* exactly; conditional/repeating clauses omitted per card.
- Gaining Loot supply approximation: auto-supply gives each Loot own pile of 10; real Loot is one grouped pile of 2 copies of each of 15. plunderGainLoot picks random available Loot and undoes empty-pile/game-end accounting when a Loot pile empties.
- Reactions (Mapmaker, Stowaway, Shield) passive: engine never invokes reactions (Moat precedent). Attacks ignore Moat/Shield. Helpers: plunderGainLoot when-gain Doubloons Gold is the one gain hook this file has (lines 72-75); plunderTrashFromHand Jewelled Egg clause only for this file Action trashes (lines 120-122).

### Landscape / non-card content omitted entirely

- Events omitted (15): Avoid, Bury, Deliver, Foray, Invasion, Journey, Launch, Looting, Maelstrom, Mirror, Peril, Prepare, Prosper, Rush, Scrounge.
- Traits omitted (15): Cheap, Cursed, Fated, Fawning, Friendly, Hasty, Inherited, Inspiring, Nearby, Patient, Pious, Reckless, Rich, Shy, Tireless.
- Loot grouped pile simplification affects all 15 Loot treasures: amphora, doubloons, endless_chalice, figurehead, hammer, insignia, jewels, orb, prize_goat, puzzle_box, sextant, shield, spell_scroll, staff, sword (own pile of 10 each vs grouped pile of 2 each; see setup secondary on Loot rows).

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `cabin_boy` | approx + omitted | Approximation: $2 branch always taken (NextTurnCoins); alternative trash-this-to-gain-Duration branch not modelled | duration persistence | `cards_plunder.go:cabin_boy` |
| `crew` | approx | Approximation: topdecking at start of next turn not modelled (Cleanup discards it this turn) | duration persistence | `cards_plunder.go:crew` |
| `cutthroat` | omitted clause | Next-time-anyone-gains-$5+-Treasure clause (gain Loot) has no gain hook and is not tracked | on-gain hook; duration persistence | `cards_plunder.go:cutthroat` |
| `enlarge` | approx + omitted | Approximation: only now iteration done; next-turn repeat has no NextTurn equivalent and is omitted | duration persistence | `cards_plunder.go:enlarge` |
| `first_mate` | approx | Approximation: name is most common Action in hand (ties by ID, excl. First Mate to avoid recursion); Actions drawn while playing them are not played | other-specify: bot choice (same-name pick) | `cards_plunder.go:first_mate` |
| `flagship` | omitted clause | Approximation: next-time-you-play-non-Command-Action replay clause has no play hook and is not tracked; Command type omitted (header) | other-specify: next-Action replay hook | `cards_plunder.go:flagship` |
| `frigate` | omitted clause | Approximation: ongoing attack (each time another player plays Action, discard to 4) has no play hook and is not tracked | other-specify: per-play attack hook; duration persistence | `cards_plunder.go:frigate` |
| `grotto` | approx | Approximation: cards discarded now instead of set aside, drawn again next turn (NextTurnCards), same net count different discard timing | set-aside zone; duration persistence | `cards_plunder.go:grotto` |
| `harbor_village` | omitted clause | Approximation: conditional +$1 if next Action this turn gave +$ depends on next Action played, has no hook, omitted | other-specify: next-Action hook | `cards_plunder.go:harbor_village` |
| `landing_party` | approx | Approximation: putting-onto-deck clause not tracked (Cleanup discards it) | duration persistence | `cards_plunder.go:landing_party` |
| `mapmaker` | omitted clause | Reaction (when any player gains Victory, may play from hand) passive: no gain hook invokes it. Keep-choice is highest plunderCardScore | reaction window; on-gain hook; other-specify: bot choice — no new mechanic | `cards_plunder.go:mapmaker` |
| `maroon` | approx | Type count uses engine Types as registered; cards whose real text types are not registered by other files may undercount | other-specify: missing card types (type count) | `cards_plunder.go:maroon` |
| `mining_road` | omitted clause | Approximation: once-this-turn when-you-gain-Treasure-may-play-it clause has no hook and is not tracked | on-gain hook | `cards_plunder.go:mining_road` |
| `quartermaster` | approx + omitted | Approximation: one immediate gain up to $4 to hand plus one delayed card next turn (NextTurnCards); every-turn repeat and set-aside storage not modelled | duration persistence; set-aside zone | `cards_plunder.go:quartermaster` |
| `search` | omitted clause | Approximation: next-time-Supply-pile-empties trash-this-gain-Loot clause, no pile-emptying hook exists, not tracked | other-specify: pile-emptying hook | `cards_plunder.go:search` |
| `secluded_shrine` | omitted clause | Approximation: next-time-you-gain-Treasure clause omitted, no gain hook and no cross-turn Duration persistence | on-gain hook; duration persistence | `cards_plunder.go:secluded_shrine` |
| `shaman` | approx + omitted | Approximation: trashes only Curse/Estate if held (other optional trashes skipped); game-level start-of-turn gain-from-trash up-to-$6 clause (while Shaman in game) has no start-of-turn hook and is not modelled | other-specify: start-of-turn (in-game) hook; other-specify: bot choice — no new mechanic | `cards_plunder.go:shaman` |
| `siren` | approx + omitted | Approximation: NextTurnCards+=3 assumes standard draw-5 at Cleanup so 5+3=8; when-you-gain-this clause has no gain hook and is not tracked | on-gain hook; duration persistence | `cards_plunder.go:siren` |
| `stowaway` | omitted clause | Reaction (when anyone gains Duration, may play from hand) passive: no gain hook invokes it | reaction window; on-gain hook | `cards_plunder.go:stowaway` |
| `taskmaster` | omitted clause | Approximation: conditional repeat at start of next turn (if you gain exactly-$5 card this turn) omitted, no gain/turn-start hook (GainedThisTurn at play time cannot know future Buy gains) | on-gain hook; duration persistence | `cards_plunder.go:taskmaster` |
| `trickster` | omitted clause | Approximation: once-this-turn discard-Treasure-from-play set-aside-and-return-at-end clause has no hook (Cleanup discards from play) and is not tracked | discard-from-play/cleanup hook | `cards_plunder.go:trickster` |
| `wealthy_village` | omitted clause | Approximation: when-gain-this gain-Loot clause not tracked, no gain hook (in play at gain time is Buy phase) | on-gain hook | `cards_plunder.go:wealthy_village` |
| `abundance` | no-op (effect omitted) | Approximation: trigger (next time you gain Action, +1 Buy/+$3) has no hook and no cross-turn persistence, omitted, so Abundance gives nothing when played here; verified empty PlayTreasure body | on-gain hook; duration persistence | `cards_plunder.go:abundance` |
| `buried_treasure` | omitted clause | When-you-gain-this play-it clause has no hook and is not tracked (next-turn +1 Buy/+$3 exact) | on-gain hook | `cards_plunder.go:buried_treasure` |
| `cage` | approx + omitted | Approximation: up to 4 discarded now (set-aside stand-in) returned next turn via NextTurnCards; gain-a-Victory trigger and even-card trashing of Cage not tracked | set-aside zone; on-gain hook; duration persistence | `cards_plunder.go:cage` |
| `crucible` | approx + omitted | Choice approximation trash highest-cost card in hand; trash is manual (no Trash-pile entry) and Jewelled Egg Loot clause cannot fire here (PlayTreasure no Kingdom, priorities unavailable) | treasure-full signature; on-trash hook; other-specify: bot choice — no new mechanic | `cards_plunder.go:crucible` |
| `figurine` | choice-only | Choice approximation: discard only duplicate Action (2+ copies in hand) for +1 Buy/+$1, otherwise keep drawn cards | other-specify: bot choice — no new mechanic | `cards_plunder.go:figurine` |
| `gondola` | approx + omitted | Approximation: now branch always taken; when-gain-this may-play-Action clause has no hook and is not tracked | duration persistence; on-gain hook | `cards_plunder.go:gondola` |
| `jewelled_egg` | approx | When-trash gain-Loot implemented in plunderTrashFromHand (this file Action trashes only); trashes by other effects and manual PlayTreasure trashes do not trigger it | on-trash hook | `cards_plunder.go:jewelled_egg` |
| `kings_cache` | approx | Approximation: play highest-Coin Treasure in hand (excl. Kings Cache) with quantity up to 3 per copy, engine quantity stands in for replaying one Treasure three times | treasure-full signature | `cards_plunder.go:kings_cache` |
| `pickaxe` | approx + omitted | Approximation: trash manual (cheapest $3+), but gain-Loot-to-hand cannot be done from PlayTreasure (no Kingdom) and is omitted | treasure-full signature | `cards_plunder.go:pickaxe` |
| `rope` | approx | Approximation: NextTurnCards exact; optional trash done now instead of next turn (manual trash if Curse/Estate held) | duration persistence; treasure-full signature | `cards_plunder.go:rope` |
| `sack_of_loot` | omitted clause | Approximation: gain-Loot cannot be done from PlayTreasure (no Kingdom), only $1/+1 Buy happens | treasure-full signature | `cards_plunder.go:sack_of_loot` |
| `silver_mine` | no-op (effect omitted) | Approximation: omitted entirely, gaining requires Kingdom which PlayTreasure does not have; verified empty PlayTreasure body | treasure-full signature | `cards_plunder.go:silver_mine` |
| `tools` | no-op (effect omitted) | Approximation: omitted entirely, needs Kingdom supply and both players in-play cards, PlayTreasure has neither; verified empty PlayTreasure body | treasure-full signature | `cards_plunder.go:tools` |
| `amphora` | approx | Approximation: now-or-next-turn +1 Buy/+$3, now branch always taken; Loot grouped-pile simplification (header) | duration persistence; setup/deck (loot pile) | `cards_plunder.go:amphora` |
| `doubloons` | approx | When-gain Gold handled only in plunderGainLoot (the one gain hook this file has, header helper); Loot grouped-pile simplification | on-gain hook; setup/deck (loot pile) | `cards_plunder.go:doubloons` |
| `endless_chalice` | approx | Approximation: forever-repeat (now and start of each turn rest of game) modelled as single NextTurnCoins/NextTurnBuys application; Loot pile simplification | duration persistence; setup/deck (loot pile) | `cards_plunder.go:endless_chalice` |
| `figurehead` | setup-only | Loot grouped-pile simplification only (own pile of 10 vs grouped pile of 2 each, header); next-turn +2 Cards has no per-card Approx | setup/deck (loot pile) | `cards_plunder.go:figurehead` |
| `hammer` | omitted clause | Approximation: gain up-to-$4 cannot be done from PlayTreasure (no Kingdom) and is omitted; Loot pile simplification | treasure-full signature; setup/deck (loot pile) | `cards_plunder.go:hammer` |
| `insignia` | omitted clause | Approximation: this-turn when-you-gain-may-put-onto-deck clause has no hook and is not tracked; Loot pile simplification | on-gain hook; setup/deck (loot pile) | `cards_plunder.go:insignia` |
| `jewels` | approx | Approximation: bottom-of-deck return at start of next turn not modelled (engine discards via Cleanup, cycles similarly); Loot pile simplification | duration persistence; setup/deck (loot pile) | `cards_plunder.go:jewels` |
| `orb` | approx + omitted | Approximation: +1 Buy/+$3 branch always taken; playing from discard pile needs Kingdom/opponent PlayTreasure does not have (omitted); Loot pile simplification | treasure-full signature; setup/deck (loot pile); other-specify: bot choice — no new mechanic | `cards_plunder.go:orb` |
| `prize_goat` | approx | Approximation: trashes Curse/Estate if held (manual trash, no Trash-pile entry), otherwise declined; Loot pile simplification | treasure-full signature; setup/deck (loot pile); other-specify: bot choice — no new mechanic | `cards_plunder.go:prize_goat` |
| `puzzle_box` | approx | Approximation: discard one card now (set-aside stand-in) and return it next turn via NextTurnCards; Loot pile simplification | set-aside zone; duration persistence; setup/deck (loot pile) | `cards_plunder.go:puzzle_box` |
| `sextant` | choice-only | Choice approximation: discard only Curses and Victory-only cards, keep rest on top in reveal order; Loot pile simplification | setup/deck (loot pile); other-specify: bot choice — no new mechanic | `cards_plunder.go:sextant` |
| `shield` | omitted clause | Approximation: passive, engine never invokes reactions and Attacks ignore Shield/Moat (precedent); Loot pile simplification | reaction window; attack block; setup/deck (loot pile) | `cards_plunder.go:shield` |
| `spell_scroll` | approx + omitted | Buy-phase PlayTreasure path cannot gain cards and does nothing (verified empty PlayTreasure); PlayAction approximation gained card goes to hand instead of discard so it can be played immediately, self-removal Hand decrement left to PlayActionFromHand; Loot pile simplification | treasure-full signature; setup/deck (loot pile) | `cards_plunder.go:spell_scroll` |
| `staff` | omitted clause | Approximation: may-play-Action clause needs opponent/Kingdom PlayTreasure does not have and is omitted; Loot pile simplification | treasure-full signature; setup/deck (loot pile) | `cards_plunder.go:staff` |
| `sword` | omitted clause | Approximation: attack (others discard to 4) cannot be done from PlayTreasure (no opponent parameter) and is omitted; Loot pile simplification | treasure-full signature; setup/deck (loot pile) | `cards_plunder.go:sword` |

**Faithful-by-default (no approximation comment; not listed above):** `fortune_hunter`, `longship`, `pilgrim`, `swamp_shacks`, `pendant`.

## Rising Sun — `cards_risingsun.go` (25 registrations; 18 flagged, 8 with omitted clauses)

*25 Kingdom piles. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Header OMITTED (lines 16-29): 15 Prophecies (no Prophecy/Sun-token state, so +1 Sun Omen tick on Kitsune, Mountain Shrine, Poet, River Shrine, Rustic Village, Tea House likewise omitted, documented per card); 10 Events (no Event buy path); Omen and Daimyo Command types have no CardType constants, documented in comments but not set in Types.
- Shadow cards (5): Alley, Fishmonger, Ninja, Ronin, Tanuki. Real rule: put at bottom of deck when you shuffle, may play from deck as if in hand. Effects immediate when played so PlayAction faithful when played. NOT modelled: playing from deck (PlayActionFromHand only plays from hand) and bottom-on-shuffle ordering in Player.shuffle.
- Helpers: chooseBuyUpToCost skips potion/debt cards, so debt-cost cards cannot be gained via gain helpers (engine limitation, lines 80-81).

### Landscape / non-card content omitted entirely

- Prophecies omitted (15): Approaching Army, Biding Time, Bureaucracy, Divine Wind, Enlightenment, Flourishing Trade, Good Harvest, Great Leader, Growth, Harsh Winter, Kind Emperor, Panic, Progress, Rapid Expansion, Sickness.
- Events omitted (10): Amass, Asceticism, Continue, Credit, Foresight, Gather, Kintsugi, Practice, Receive Tribute, Sea Trade.
- Sun/Omen ticks omitted on 6 Omen cards (see rows); Omen and Command card types not set in Types.

### Flagged cards

| Card ID | Kind | Approximation/omission (in-code shorthand) | Mechanic needed | Evidence |
|---|---|---|---|---|
| `alley` | approx | Deviation: deck-play/bottom-on-shuffle not modelled (see header); when played all effects immediate and exact | shadow | `cards_risingsun.go:alley` |
| `change` | choice-only | Faithful; choice of cards approximated (trash via beneficial priorities, gain = most expensive costing more) | other-specify: bot choice — no new mechanic | `cards_risingsun.go:change` |
| `craftsman` | choice-only | Faithful (debt even if no gain); only choice among coin cards approximated, debt-cost cards skipped by engine helper (wiki up-to-$5 also excludes Debt costs) | other-specify: bot choice — no new mechanic | `cards_risingsun.go:craftsman` |
| `daimyo` | approx | Approximation: next-time-you-play-non-Command-Action replay rider has no engine hook, extra play applied immediately to priority-chosen next non-Command Action in hand instead of after it is played normally; Command type documented only | other-specify: next-Action replay hook | `cards_risingsun.go:daimyo` |
| `fishmonger` | approx | Immediate effects exact; deck-play not modelled (see header) Shadow | shadow | `cards_risingsun.go:fishmonger` |
| `gold_mine` | choice-only | Optional gain approximated as always taken when Gold available (Bot heuristic); 4 Debt only on successful gain (wiki FAQ) | other-specify: bot choice — no new mechanic | `cards_risingsun.go:gold_mine` |
| `kitsune` | approx + omitted | Deviations: +1 Sun omitted (no Prophecy state); choice approximated state-dependently (+2 Actions if another Action in hand else +2 Coin, plus Silver if available else Curse to opponent) | sun/omen tokens; other-specify: bot choice — no new mechanic | `cards_risingsun.go:kitsune` |
| `mountain_shrine` | approx + omitted | Deviations: +1 Sun omitted; optional trash approximated as always trashing beneficial-priority choice when card in hand. Trash check faithful | sun/omen tokens; other-specify: bot choice — no new mechanic | `cards_risingsun.go:mountain_shrine` |
| `ninja` | approx | Immediate effects exact; deck-play not modelled (see header) Shadow | shadow | `cards_risingsun.go:ninja` |
| `poet` | omitted clause | Deviations: +1 Sun omitted. Costs-$3-or-less excludes Debt/Potion per wiki Debt rules, otherwise faithful | sun/omen tokens | `cards_risingsun.go:poet` |
| `river_shrine` | approx + omitted | Deviations: +1 Sun omitted; up-to-2 approximated as always trashing up to 2 (beneficial priorities); Clean-up gain has no engine hook approximated at play time (checks GainedThisTurn so far instead of coming Buy phase gains engine cannot yet know) | sun/omen tokens; discard-from-play/cleanup hook; other-specify: bot choice — no new mechanic | `cards_risingsun.go:river_shrine` |
| `riverboat` | no-op (effect omitted) | Deviation: engine has no Setup set-aside card and no start-of-next-turn replay hook, effect registered for Supply/cost/types fidelity but PlayAction intentionally does nothing rather than faking benefit; in-code comment: No-op set-aside Setup card replay is not modelled | setup/deck (setup set-aside card); set-aside zone; duration persistence | `cards_risingsun.go:riverboat` |
| `ronin` | approx | Immediate effect exact; deck-play not modelled (see header) Shadow | shadow | `cards_risingsun.go:ronin` |
| `rustic_village` | approx + omitted | Deviations: +1 Sun omitted; optional discard-2-for-+1-Card approximated state-dependently (only with at least 2 Curse/Victory in hand) | sun/omen tokens; other-specify: bot choice — no new mechanic | `cards_risingsun.go:rustic_village` |
| `samurai` | approx | Approximation: immediate attack exact; recurring +1 Coin each turn rest of game approximated as NextTurnCoins+=1 (next turn only), no persistent Duration state (Cleanup discards it) | duration persistence | `cards_risingsun.go:samurai` |
| `snake_witch` | approx | Optional return-to-pile approximated as always taken when condition holds; returning removes copy and restores supply, engine append/decrement afterwards is known simplification shared by other self-removing cards | other-specify: self-return timing; other-specify: bot choice — no new mechanic | `cards_risingsun.go:snake_witch` |
| `tanuki` | approx + omitted | Immediate effects faithful, gain choice via buy priorities. Deviation: chooseBuyUpToCost skips debt-cost cards so wiki corner (trash $8 Debt, gain Debt card up to $2 more Coin) not modelled. Deck-play not modelled Shadow | shadow; other-specify: gain restriction (debt-cost gains); other-specify: bot choice — no new mechanic | `cards_risingsun.go:tanuki` |
| `tea_house` | omitted clause | Faithful except omitted +1 Sun tick | sun/omen tokens | `cards_risingsun.go:tea_house` |

**Faithful-by-default (no approximation comment; not listed above):** `aristocrat`, `artist`, `imperial_envoy`, `litter`, `rice`, `rice_broker`, `root_cellar`.

## Arcana — `cards_arcana.go` (0 registrations; 0 flagged, 0 with omitted clauses)

*comment-only, 0 registrations. File-top/global notes are paraphrased with line references to the file as read; per-card rows cite file + card ID.*

### Global / file-top approximation notes

- Comment-only file (64 lines), zero registrations. Research outcome as of 2026-12-11: announced/pre-preview, NOT released with public card list. Rio Grande lists Q4 2026, reportedly changed Nov 2026 to Q1 2027; previews reported (German forum 2026-12-11 citing Donald X.) to start 2026-12-21, after this research date.
- Verified only: 17th expansion, 500 cards, 37 new Kingdom piles incl. 5 Victory, Studies improve cards, Carts improve economy, Projects return; nothing further on costs/timing/setup/targets verified. No Potion and no Potion replacement (Donald X. Mar 2026 via Reddit).
- Wiki/rulebook check in file: Miraheze Arcana 404, English wiki bot-blocked/no card info Feb 2026, Japanese wiki placeholder '?' rows, no rulebook PDF found; no card has verified name+cost+types+text.
- DECISION in file: register nothing. Revisit after 2026-12-21 previews or official rulebook PDF; implement only from verified text, approximating Studies/Carts/Projects in comments only where engine lacks support.

### Landscape / non-card content omitted entirely

- Unverified/partly spoiled, deliberately NOT registered (file lines 37-53): BoardGameGeek component counts only (432 deck cards, 31 landscape, 37 randomizer, 12 tokens); dominion.games leak-attributed Studies-as-landscapes; German forum proposed translations (8 Studies + 23 Projects = 31 landscape in poster's count, 37 Kingdom incl. new type rendered 'Lernen', 3 non-Supply) with no costs/text except one fragment; forum guess Carts are 30-card non-Supply Action pile. None sufficient to implement any card.

### Flagged cards

*(none — zero registrations; see Arcana status below)*

**Faithful-by-default (no approximation comment; not listed above):** *(none)*.

## Consolidated mechanic → affected cards index (for sequencing plug-in work by mechanic)

Counts are per card-mechanic (a card with two mechanics appears in both). Bot-choice-only rows are counted separately at the end and need no engine wiring. Sorted by affected-card count.

| Mechanic needed | # cards | Affected cards (expansion: card ID) |
|---|---:|---|
| on-gain hook | 62 | Dark Ages: hovel, death_cart; Adventures: duplicate, messenger, port, lost_city; Empires: rocks, charm, forum, fortune, groundskeeper, emporium, temple, villa, wild_hunt, crumbling_castle, haunted_castle, sprawling_castle, grand_castle; Nocturne: blessed_village, tracker, cursed_village, skulk, changeling, cemetery; Renaissance: cargo_ship, ducat, experiment, flag_bearer, lackeys, silk_merchant, spices; Menagerie (expansion file): black_cat, camel_train, cavalry, falconer, gatekeeper, hostelry, livery, sheepdog, sleigh; Allies: sycophant, bauble, galleria, guildmaster, skirmisher, territory, garrison; Plunder: cutthroat, mapmaker, mining_road, secluded_shrine, siren, stowaway, taskmaster, wealthy_village, abundance, buried_treasure, cage, gondola, doubloons, insignia |
| duration persistence | 51 | Adventures: amulet, dungeon, gear, bridge_troll, haunted_woods, swamp_hag, hireling, champion; Empires: archive, enchantress; Nocturne: cobbler, crypt, den_of_sin, ghost_town, guardian, raider, ghost; Renaissance: cargo_ship, research; Menagerie (expansion file): barge, gatekeeper, mastermind, village_green; Allies: importer, royal_galley, contract, highwayman, warlord, garrison, conjurer; Plunder: cabin_boy, crew, cutthroat, enlarge, frigate, grotto, landing_party, quartermaster, secluded_shrine, siren, taskmaster, abundance, cage, gondola, rope, amphora, endless_chalice, jewels, puzzle_box; Rising Sun: riverboat, samurai |
| setup/deck (split pile) | 28 | Empires: catapult, rocks, encampment, plunder, gladiator, fortune, patrician, emporium, settlers, bustling_village; Allies: acolyte, sorceress, sibyl, archer, warlord, territory, garrison, hill_fort, stronghold, voyage, sunken_treasure, distant_shore, blacksmith, miller, elder, conjurer, sorcerer, lich |
| discard-from-play/cleanup hook | 27 | Alchemy: herbalist, alchemist; Dark Ages: sir_vander, death_cart, hermit, spoils, pillage, madman, dame_anna, dame_josephine, dame_molly, dame_natalie, dame_sylvia, sir_bailey, sir_destry, sir_martin, sir_michael; Empires: capital, encampment; Nocturne: vampire; Renaissance: flag_bearer, improve; Menagerie (expansion file): stockpile; Allies: merchant_camp, tent; Plunder: trickster; Rising Sun: river_shrine |
| treasure-full signature | 25 | Dark Ages: counterfeit; Adventures: relic, treasure_trove; Empires: crown; Nocturne: idol, cursed_gold, goat, lucky_coin, magic_lamp; Renaissance: scepter; Menagerie (expansion file): supplies; Allies: sunken_treasure; Plunder: crucible, kings_cache, pickaxe, rope, sack_of_loot, silver_mine, tools, hammer, orb, prize_goat, spell_scroll, staff, sword |
| on-trash hook | 21 | Dark Ages: fortress, rats, cultist, overgrown_estate, feodum, catacombs, hunting_grounds, squire, sir_vander, market_square, counterfeit; Empires: rocks, crumbling_castle; Nocturne: haunted_mirror; Renaissance: flag_bearer, priest, silk_merchant; Allies: sycophant, lich; Plunder: crucible, jewelled_egg |
| set-aside zone | 16 | Adventures: gear; Empires: archive, encampment; Nocturne: crypt, faithful_hound, ghost; Renaissance: cargo_ship, research; Menagerie (expansion file): stockpile; Allies: royal_galley, contract; Plunder: grotto, quartermaster, cage, puzzle_box; Rising Sun: riverboat |
| night phase | 15 | Nocturne: vampire, werewolf, changeling, cobbler, crypt, den_of_sin, devils_workshop, exorcist, ghost_town, guardian, monastery, night_watchman, raider, bat, ghost |
| setup/deck (loot pile) | 15 | Plunder: amphora, doubloons, endless_chalice, figurehead, hammer, insignia, jewels, orb, prize_goat, puzzle_box, sextant, shield, spell_scroll, staff, sword |
| boon/hex deck | 14 | Nocturne: bard, blessed_village, druid, fool, pixie, sacred_grove, tracker, idol, cursed_village, leprechaun, skulk, tormentor, vampire, werewolf |
| reaction window | 12 | Dark Ages: market_square, beggar; Adventures: caravan_guard; Renaissance: patron; Menagerie (expansion file): black_cat, falconer, sheepdog, sleigh, village_green; Plunder: mapmaker, stowaway, shield |
| reserve call | 10 | Adventures: coin_of_the_realm, ratcatcher, guide, duplicate, miser, transmogrify, distant_lands, royal_carriage, wine_merchant, teacher |
| setup/deck (knights pile) | 10 | Dark Ages: sir_vander, dame_anna, dame_josephine, dame_molly, dame_natalie, dame_sylvia, sir_bailey, sir_destry, sir_martin, sir_michael |
| setup/deck (castle pile) | 8 | Empires: humble_castle, crumbling_castle, small_castle, haunted_castle, opulent_castle, sprawling_castle, grand_castle, kings_castle |
| setup/deck (heirloom starting deck) | 7 | Nocturne: cursed_gold, goat, haunted_mirror, lucky_coin, magic_lamp, pasture, pouch |
| attack block | 6 | Alchemy: scrying_pool, familiar; Adventures: champion; Nocturne: guardian; Allies: highwayman; Plunder: shield |
| setup/deck (split pile rotation) | 6 | Allies: herb_gatherer, battle_plan, tent, old_map, town_crier, student |
| sun/omen tokens | 6 | Rising Sun: kitsune, mountain_shrine, poet, river_shrine, rustic_village, tea_house |
| other-specify: self-trash timing (PlayAction-before-move) | 5 | Adventures: raze; Empires: engineer, farmers_market, small_castle; Renaissance: acting_troupe |
| setup/deck (non-supply pile) | 5 | Nocturne: bat, wish, zombie_apprentice, zombie_mason, zombie_spy |
| setup/deck (ruins pile) | 5 | Dark Ages: abandoned_mine, ruined_library, ruined_market, ruined_village, survivors |
| shadow | 5 | Rising Sun: alley, fishmonger, ninja, ronin, tanuki |
| on-buy hook | 4 | Dark Ages: hermit; Adventures: haunted_woods, swamp_hag; Menagerie (expansion file): animal_fair |
| other-specify: gained-to-hand destination | 4 | Nocturne: den_of_sin, ghost_town, guardian, night_watchman |
| overpay choice | 4 | Guilds: stonemason, doctor, masterpiece, herald |
| setup/deck (spirit piles) | 4 | Nocturne: exorcist, ghost, imp, will_o_wisp |
| other-specify: return-to-pile timing | 3 | Nocturne: wish; Renaissance: experiment; Menagerie (expansion file): horse |
| other-specify: shared Gathering pile-VP state | 3 | Empires: farmers_market, temple, wild_hunt |
| other-specify: variable cost | 3 | Menagerie (expansion file): destrier, fisherman, wayfarer |
| setup/deck (shelter starting deck) | 3 | Dark Ages: overgrown_estate, hovel, necropolis |
| kingdom selection | 2 | Guilds: baker; Allies: importer |
| on-discard hook | 2 | Nocturne: faithful_hound; Menagerie (expansion file): village_green |
| other-specify: Command-from-Supply play | 2 | Dark Ages: band_of_misfits; Empires: overlord |
| other-specify: next-Action replay hook | 2 | Plunder: flagship; Rising Sun: daimyo |
| other-specify: phase return (Buy to Action) | 2 | Empires: villa; Menagerie (expansion file): cavalry |
| favor spending | 1 | Allies: broker |
| other-specify: ActionPhase play restriction | 1 | Allies: warlord |
| other-specify: after-Action window | 1 | Adventures: royal_carriage |
| other-specify: alternate buy-time payment | 1 | Menagerie (expansion file): animal_fair |
| other-specify: artifact state (Flag) | 1 | Renaissance: flag_bearer |
| other-specify: artifact state (Key) | 1 | Renaissance: treasurer |
| other-specify: artifact state (Lantern/Horn) | 1 | Renaissance: border_guard |
| other-specify: artifact state (Treasure Chest) | 1 | Renaissance: swashbuckler |
| other-specify: choice-resolution hook | 1 | Allies: elder |
| other-specify: cross-turn gain history | 1 | Adventures: treasure_hunter |
| other-specify: cross-turn trash history | 1 | Menagerie (expansion file): goatherd |
| other-specify: end-of-buy-phase hook | 1 | Adventures: wine_merchant |
| other-specify: exchange/return-to-pile | 1 | Nocturne: bat |
| other-specify: extra-turn + decision control + gain/trash redirection | 1 | Alchemy: possession |
| other-specify: extra-turn queue | 1 | Allies: voyage |
| other-specify: gain restriction (debt-cost gains) | 1 | Rising Sun: tanuki |
| other-specify: missing card types (shared-type gain) | 1 | Allies: barbarian |
| other-specify: missing card types (type count) | 1 | Plunder: maroon |
| other-specify: nested replay | 1 | Empires: crown |
| other-specify: next-Action hook | 1 | Plunder: harbor_village |
| other-specify: next-play hook | 1 | Menagerie (expansion file): kiln |
| other-specify: next-turn replay hook | 1 | Menagerie (expansion file): mastermind |
| other-specify: per-play ActionPhase hook (opponent Actions) | 1 | Empires: enchantress |
| other-specify: per-play attack hook | 1 | Plunder: frigate |
| other-specify: per-turn action cap | 1 | Menagerie (expansion file): snowy_village |
| other-specify: pile-emptying hook | 1 | Plunder: search |
| other-specify: replay-while-in-hand timing | 1 | Dark Ages: procession |
| other-specify: reveal put-back ordering | 1 | Nocturne: will_o_wisp |
| other-specify: self-discard-from-hand timing | 1 | Empires: opulent_castle |
| other-specify: self-return timing | 1 | Rising Sun: snake_witch |
| other-specify: self-topdeck timing | 1 | Allies: student |
| other-specify: stand-in if trash empty | 1 | Nocturne: necromancer |
| other-specify: start-of-turn (in-game) hook | 1 | Plunder: shaman |
| other-specify: start-of-turn choice hook | 1 | Adventures: amulet |
| other-specify: start-of-turn hook | 1 | Adventures: dungeon |
| other-specify: state-card tracking (Lost in the Woods) | 1 | Nocturne: fool |
| other-specify: token state (-1 Card) | 1 | Adventures: relic |
| other-specify: token state (-1 Coin) | 1 | Adventures: bridge_troll |
| other-specify: token system | 1 | Adventures: teacher |
| other-specify: trash-from-play alternative | 1 | Nocturne: monastery |
| other-specify: turn tracking | 1 | Menagerie (expansion file): black_cat |
| other-specify: turn-loop (skip turn) | 1 | Allies: lich |
| other-specify: when-you-play-another-Attack trigger | 1 | Dark Ages: urchin |
| setup/deck (fate setup (3 set-aside Boons)) | 1 | Nocturne: druid |
| setup/deck (setup set-aside card) | 1 | Rising Sun: riverboat |
| setup/deck (split pile restriction) | 1 | Allies: swap |
| setup/deck (zombies in trash) | 1 | Nocturne: necromancer |
| landscape supply (event/project/landmark/way/prophecy/allies) | 0 card rows | *(no registered card rows; 176 named landscape items omitted: Adventures 19 Events; Empires 34 named Events/Landmarks combined as listed in file, ending '...'; Menagerie 20 named Events ending '...' + 20 Ways; Renaissance 20 Projects; Plunder 15 Events (plus 15 Traits, pile modifiers, listed in §Plunder); Rising Sun 15 Prophecies + 10 Events; Allies 23 Allies. See per-expansion landscape lists for names.)* |

Other-specify bot choice (no new mechanic; existing priority machinery already resolves the pick) affects 101 card rows in whole or part — see Kind=choice-only rows and 'bot' secondaries in the per-expansion tables; excluded from the ranking above.

## Landscape / non-card omissions — consolidated list

### Alchemy (`cards_alchemy.go`)
- None listed in file.

### Dark Ages (`cards_darkages.go`)
- No Events/Projects/Landmarks in Dark Ages.
- Setup omissions: Shelter starting-deck replacement (3 cards registered only), shuffled Ruins pile (5 Ruins as separate piles), shuffled Knights pile (10 Knights as separate piles).

### Guilds (`cards_guilds.go`)
- Cornucopia and Guilds 2nd-edition replacements (Bag of Gold etc.) intentionally excluded here; header says they belong to another expansion file. No Events/Projects in Guilds file.

### Adventures (`cards_adventures.go`)
- Events omitted entirely (19): Alms, Ball, Bonfire, Borrow, Expedition, Ferry, Inheritance, Lost Arts, Mission, Pathfinding, Pilgrimage, Plan, Quest, Raid, Save, Scouting Party, Seaway, Training, Travelling Fair.
- Tokens omitted: +1 Action/Card/Buy/Coin tokens, -2 Cost token, Trashing token, Estate token, Messenger token, -1 Card token (Relic), -1 Coin token (Bridge Troll). No per-player token state in shared API.

### Empires (`cards_empires.go`)
- Events and Landmarks omitted entirely (34 named in file comment, ending '...'): Advance, Annex, Aqueduct, Arena, Bandit Fort, Banquet, Basilica, Baths, Battlefield, Colonnade, Conquest, Defiled Shrine, Delve, Dominate, Donate, Fountain, Keep, Labyrinth, Mountain Pass, Museum, Obelisk, Orchard, Palace, Ritual, Salt the Earth, Tax, Tomb, Tower, Triumph, Triumphal Arch, Wall, Wedding, Windfall, Wolf Den.
- Split-pile setup order and single Castle pile not modelled (see setup rows).

### Nocturne (`cards_nocturne.go`)
- State cards omitted entirely (5): Deluded, Envious, Miserable, Twice Miserable, Lost in the Woods (no registration, no faked VP).
- Nocturne Wishing Well skipped (1 card): same name/ID as Intrigue wishing_well, registry collision avoided.
- Boon deck and Hex deck have no engine deck/draw; effects approximated inline by nocturneBoon/nocturneHex helpers (see global).
- Heirloom starting-Copper replacement omitted for 7 Heirlooms: cursed_gold, goat, haunted_mirror, lucky_coin, magic_lamp, pasture, pouch.

### Renaissance (`cards_renaissance.go`)
- Projects omitted entirely (20): Academy, Barracks, Canal, Capitalism, Cathedral, Citadel, City Gate, Crop Rotation, Exploration, Fair, Fleet, Guildhall, Innovation, Pageant, Piazza, Road Network, Sewers, Silos, Sinister Plot, Star Chart.
- Artifacts omitted (5): Flag, Horn, Key, Lantern, Treasure Chest (no artifact-holding state; one-time payoff approximations on Swashbuckler and Treasurer-Key omission noted per card).

### Menagerie (expansion file) (`cards_menagerie_expansion.go`)
- Events omitted (20 named in file, ending '...'): Alliance, Banish, Bargain, Commerce, Delay, Demand, Desperation, Enclave, Enhance, Gamble, Invest, March, Populate, Pursue, Reap, Ride, Seize the Day, Stampede, Toil, Transport.
- Ways omitted (20, not individually enumerated in file beyond 'Way of the Butterfly ... Way of the Worm').

### Allies (`cards_allies.go`)
- Allies (landscape) omitted entirely (23): Architects' Guild, Band of Nomads, Cave Dwellers, Circle of Witches, City-state, Coastal Haven, Crafters' Guild, Desert Guides, Family of Inventors, Fellowship of Scribes, Forest Dwellers, Gang of Pickpockets, Island Folk, League of Bankers, League of Shopkeepers, Market Towns, Mountain Folk, Order of Astrologers, Order of Masons, Peaceful Cult, Plateau Shepherds, Trappers' Lodge, Woodworkers' Guild. No favor-spending phase.
- Split piles (6 groups, 24 cards as separate piles): Augurs (Herb Gatherer, Acolyte, Sorceress, Sibyl), Clashes (Battle Plan, Archer, Warlord, Territory), Forts (Tent, Garrison, Hill Fort, Stronghold), Odysseys (Old Map, Voyage, Sunken Treasure, Distant Shore), Townsfolk (Town Crier, Blacksmith, Miller, Elder), Wizards (Student, Conjurer, Sorcerer, Lich). Rotation clauses omitted where printed (see rows).

### Plunder (`cards_plunder.go`)
- Events omitted (15): Avoid, Bury, Deliver, Foray, Invasion, Journey, Launch, Looting, Maelstrom, Mirror, Peril, Prepare, Prosper, Rush, Scrounge.
- Traits omitted (15): Cheap, Cursed, Fated, Fawning, Friendly, Hasty, Inherited, Inspiring, Nearby, Patient, Pious, Reckless, Rich, Shy, Tireless.
- Loot grouped pile simplification affects all 15 Loot treasures: amphora, doubloons, endless_chalice, figurehead, hammer, insignia, jewels, orb, prize_goat, puzzle_box, sextant, shield, spell_scroll, staff, sword (own pile of 10 each vs grouped pile of 2 each; see setup secondary on Loot rows).

### Rising Sun (`cards_risingsun.go`)
- Prophecies omitted (15): Approaching Army, Biding Time, Bureaucracy, Divine Wind, Enlightenment, Flourishing Trade, Good Harvest, Great Leader, Growth, Harsh Winter, Kind Emperor, Panic, Progress, Rapid Expansion, Sickness.
- Events omitted (10): Amass, Asceticism, Continue, Credit, Foresight, Gather, Kintsugi, Practice, Receive Tribute, Sea Trade.
- Sun/Omen ticks omitted on 6 Omen cards (see rows); Omen and Command card types not set in Types.

### Arcana (`cards_arcana.go`)
- Unverified/partly spoiled, deliberately NOT registered (file lines 37-53): BoardGameGeek component counts only (432 deck cards, 31 landscape, 37 randomizer, 12 tokens); dominion.games leak-attributed Studies-as-landscapes; German forum proposed translations (8 Studies + 23 Projects = 31 landscape in poster's count, 37 Kingdom incl. new type rendered 'Lernen', 3 non-Supply) with no costs/text except one fragment; forum guess Carts are 30-card non-Supply Action pile. None sufficient to implement any card.

## Arcana status and recheck date

`cards_arcana.go` is a 64-line comment-only file with **zero registrations** (`cards_arcana.go` header, research outcome as of 2026-12-11). Release status per file: announced/pre-preview, not released with a public card list; Rio Grande listing moved in Nov 2026 reports from Q4 2026 toward Q1 2027. Previews are reported in the file (German forum, 2026-12-11, citing Donald X.) to **start 2026-12-21 — after the file's 2026-12-11 research date**, so at inventory time no verified card name/cost/types/text existed to implement. **Recheck note: revisit only after 2026-12-21 previews begin or an official rulebook PDF appears** (file decision line), and then only from verified text; Studies/Carts/Projects are theme names only in the file (with unverified BGG/forum-leak counts itemised in the landscape list above under Arcana). Until then there are no Arcana cards to wire to phase-3 mechanics.

## Notes on cross-file / shared-mechanics interactions

- `docs/shared-mechanics.md` (Approximated/not modelled) is the engine-wide backdrop for most rows: overpay-all-leftovers, no Events/Projects/Landmarks/Ways/Boons/Hexes/Loot traits/Prophecies, no Night phase in `Turn()`, no reserve-call step, Shadow type-only, no on-trash/on-buy/on-gain hooks, no duration mat, Favors counter-only, attacks ignore Moat/Lighthouse blocking. Rows above are only where a card file itself documents the effect on its cards.
- Local-only trigger implementations that phase-3 global hooks should replace/extend: Dark Ages `darkagesOnTrash` (only Dark Ages trashes fire), Empires `empiresAfterTrash` (Rocks/Crumbling only), Plunder `plunderTrashFromHand`/`plunderGainLoot` (Jewelled Egg/Doubloons only), Renaissance Patron local reveal Coffers (Border Guard/Seer only).
- `PlayTreasure` signature gaps (no Kingdom/opponent) are the single largest treasure-side blocker in Plunder/Menagerie/Nocturne/Renaissance; `PlayActionFromHand` hand-to-play timing gaps (self-trash/self-return/self-topdeck/unresolved in-play counts) recur in Adventures, Dark Ages, Empires, Allies, Renaissance, Rising Sun.
- Duration cards implemented via `NextTurn*` one-shot stand-ins (instead of persistent duration/set-aside state) recur across Adventures, Empires, Nocturne, Allies, Plunder and Rising Sun; each row cites the card comment that says so.
