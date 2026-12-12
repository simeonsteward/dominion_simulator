package core

// Dominion: Arcana (announced 17th expansion) — research outcome as of 2026-12-11.
//
// RELEASE STATUS: announced / pre-preview, NOT released with a public card list.
//   - Rio Grande Games lists Arcana as "New Release Q4 2026" (2-4 players,
//     <30 minutes, MSRP $49.95, stock RIO697, designer Donald X. Vaccarino);
//     in Nov 2026 that was reportedly changed to Q1 2027 to avoid
//     overpromising, though December was still considered possible.
//   - Steam DLC page: "Coming soon" / "not yet available".
//   - Previews are reported (German Dominion forum, 2026-12-11, citing
//     Donald X. on forum.dominionstrategy.com #msg929436 and the wiki) to
//     start 2026-12-21 — after this research date.
//
// VERIFIED from the Rio Grande product page (no card-level detail):
//   - 17th expansion; 500 cards; 37 new Kingdom card piles including
//     5 Victory cards; requires base cards + rulebook; combinable with
//     any other Dominion expansion.
//   - Central theme "leveling up": Studies improve your cards, Carts
//     improve your economy, and Projects return (Renaissance landscape
//     mechanic). Nothing further about costs/timing/setup/targets of
//     Studies or Carts, and no Arcana Project names/effects, is verified.
//   - Donald X. (Mar 2026, via Reddit): Arcana has no Potion and no
//     Potion replacement.
//
// WIKI / RULEBOOK CHECK:
//   - dominionstrategy.miraheze.org/wiki/Arcana: 404; Miraheze API reports
//     the page missing and 0 search hits for "Arcana".
//   - The English wiki page is wiki.dominionstrategy.com/index.php/Arcana
//     (bot-blocked to direct fetch; Feb 2026 commenters said it existed
//     but had no card information yet).
//   - Japanese wiki (wikiwiki.jp/dominiondeck/Arcana, fetched): placeholder
//     only — Kingdom/Project rows show "?" for name, cost, type, effect.
//   - No Rio Grande Arcana rulebook PDF was found linked anywhere.
//   => No card has wiki/rulebook-verified name+cost+types+full text.
//
// UNVERIFIED / PARTIALLY SPOILED — deliberately NOT registered here:
//   - BoardGameGeek "Dominion series" wiki component counts for Arcana
//     (432 deck cards: 340 Action [31x10, 1x30], 20 Treasure, 12
//     Action-Victory, 60 Victory [5x12], 68 other; 31 landscape; 37
//     randomizer; 12 tokens). Counts only, no card identities.
//   - A dominion.games client leak (Reddit, 2026-06-05: German UI lists
//     "Studien" among landscape types; Reddit, 2026-10-22 recap claims
//     Studies are landscapes randomized at setup — leak-attributed).
//   - German forum post (2026-06-06, user Gemblo) giving type counts
//     (37 Kingdom incl. a new type rendered "Lernen"; 3 non-Supply;
//     31 landscape = 8 Studies + 23 Projects in his count) and his own
//     PROPOSED German translations of leaked names. These are proposals,
//     not official names, and carry no costs or card text — except one
//     quoted fragment that a pile starts with 5 copies per player of
//     his proposed "Laborratten". Insufficient to implement any card.
//   - Forum speculation that Carts are a 30-card non-Supply Action pile
//     giving money (explicitly labelled a guess by its author).
//
// DECISION: register nothing. Revisit after the 2026-12-21 previews or
// an official rulebook PDF appears; implement then only from verified
// name+cost+types+text, approximating Studies/Carts/Projects in comments
// only where the engine lacks support. Sources fetched 2026-12-11:
//   riograndegames.com/games/dominion-arcana/ (via search extract; direct
//   fetch 403), boardgamearchive.com/expansions/dominion-arcana-expansion-guide/,
//   icv2.com/articles/news/view/62619, wikiwiki.jp/dominiondeck/Arcana,
//   forum.dominion-welt.de/viewtopic.php?t=2555 (pp.3-7),
//   boardgamegeek.com/wiki/page/Dominion_series,
//   store.steampowered.com/app/4336870/Dominion_Arcana/
