# Riot API data

What the Riot API gives us for player cards, and how to collect it.

**Verified live** on 2026-12-04 with our Personal key (34 requests) against
`pitbull#cat`, `João Bigode#GAREN`, `gala#zone` and `jovi#peep`. Field lists
come from two ranked solo games: patch 26.23 (`gameVersion` 16.23, December)
and patch 26.4 (16.4, February). Raw samples are not kept in the repo.

Routing for BR: platform host `br1.api.riotgames.com`, regional host
`americas.api.riotgames.com`. Auth: `X-Riot-Token` header.

## Endpoints

| Endpoint | Host | What matters to us | Method limit |
|---|---|---|---|
| account-v1 `/riot/account/v1/accounts/by-riot-id/{gameName}/{tagLine}` | americas | `puuid` and the canonical Riot ID. Lookup is case-insensitive (`joão bigode#garen` → `João Bigode#GAREN`); URL-encode the name. | 1000 / 60 s |
| account-v1 `/riot/account/v1/region/by-game/lol/by-puuid/{puuid}` | americas | `{"game":"lol","region":"br1"}`: the shard the account plays on. The Riot ID lookup is global, so this is the BR-only check at registration. | 20000 / 10 s |
| account-v1 `/riot/account/v1/accounts/by-puuid/{puuid}` | americas | Current Riot ID of a stored PUUID (Riot IDs change). Not called in this survey. | — |
| summoner-v4 `/lol/summoner/v4/summoners/by-puuid/{puuid}` | br1 | `profileIconId`, `summonerLevel`, `revisionDate`. No longer returns `id`, `accountId` or `name`. | 1300 / 60 s |
| league-v4 `/lol/league/v4/entries/by-puuid/{puuid}` | br1 | One entry per ranked queue: `queueType`, `tier`, `rank`, `leaguePoints`, `wins`, `losses` (season totals), `hotStreak`, `veteran`, `freshBlood`, `inactive`, `leagueId`. We use `RANKED_SOLO_5x5`; it also returns `RANKED_FLEX_SR`, `RANKED_PREMADE_5x5`, `JADE_RANKED_SOLO_5x5`. No entry = unranked in that queue. | 20000 / 10 s, 1.2M / 10 min |
| champion-mastery-v4 `/lol/champion-mastery/v4/champion-masteries/by-puuid/{puuid}/top?count=N` | br1 | `championId`, `championLevel`, `championPoints`, `lastPlayTime`, `milestoneGrades`. Lifetime and all queues, so not season data; "most played in 2026" comes from match data. | same as league-v4 |
| match-v5 `/lol/match/v5/matches/by-puuid/{puuid}/ids` | americas | Match IDs, newest first. Filters: `queue`, `type`, `startTime`, `endTime`, `start`, `count` (≤ 100). | 2000 / 10 s |
| match-v5 `/lol/match/v5/matches/{matchId}` | americas | Full end-of-game stats, ~105 KB of JSON. | 2000 / 10 s |
| match-v5 `/lol/match/v5/matches/{matchId}/timeline` | americas | Per-minute frames and events, 0.9–1.6 MB of JSON (887 KB for a 32:44 game, 2026-12-05). | 2000 / 10 s |

Static names and images (champions, items, runes, spells, profile icons)
come from Data Dragon (`ddragon.leagueoflegends.com`), which needs no key.

### Request cost

- The app limit binds everything: `X-App-Rate-Limit: 100:120,20:1`, so 100
  requests per 2 min and 20 per second. Read `X-App-Rate-Limit-Count` and
  back off on 429 using `Retry-After`.
- Registration costs 2 requests: Riot ID → PUUID, then the region check.
- Refreshing one player costs 1 league-v4 request, 1 ids request per queue
  (solo and flex) while fewer than 100 games are new, and 1 detail per new
  game.
- A backfill costs `ceil(N/100)` ids requests plus N details, plus N
  timelines if we want them. For 600 games that is ~606 requests, about
  12 min at 100 per 2 min, or ~24 min with timelines. For ~35 players that
  is about 7 h, or 14 h with timelines. Store match IDs once: games shared
  by league players are fetched once.
- A timeline is ~8–15× the size of a detail. Extract the minute snapshots
  we need and do not keep the raw JSON. Which games get one, and what that
  costs: [Card scoring v2 → Timelines](#timelines).

### Identity

- Key players by PUUID, never by Riot ID.
- Riot encrypts PUUIDs per application. If we move to a key from another
  application (e.g. a Production key), every stored Riot ID resolves to a
  new PUUID. Ingest does it player by player: Riot answers 400 for a PUUID
  from another application, so ingest resolves the Riot ID again and
  re-keys every row and stored detail to the new PUUID
  ([Collection](#collection)).
- Match IDs (`BR1_<gameId>`) are not encrypted.

## Ranked 2026 history

```
GET americas /lol/match/v5/matches/by-puuid/{puuid}/ids?queue=420&startTime=1767236400&start=0&count=100
```

- `startTime` and `endTime` are epoch **seconds**. `1767236400` is
  2026-01-01T00:00:00-03:00 (Brazil has no DST).
- Page with `start=0,100,200,…` until a page returns fewer than 100 IDs,
  then fetch `/matches/{matchId}` for every ID we have not stored.

Observed on 2026-12-04:

| Account | Solo queue IDs since 2026-01-01 | league-v4 `RANKED_SOLO_5x5` |
|---|---|---|
| pitbull#cat | **584** (5 × 100 + 84). Oldest: 2026-02-22 | Master I, 433 W / 440 L = **873** |
| João Bigode#GAREN | first page full (100) | Master I, 316 W / 299 L = 615 |
| jovi#peep | first page full (100) | not fetched |
| gala#zone | **0** | no entry (plays flex: 57 W / 53 L) |

**The match list does not reach back to the start of the season.**

- pitbull's list across all queues has 661 IDs and ends on the same
  2026-02-22 game. João Bigode and jovi return 0 IDs between 2026-01-01 and
  2026-02-22 in every queue, and João Bigode returns 0 IDs for 2025.
- Older match details still exist: a 2026-01-27 game (queue 900) returned
  200 when requested by ID. Without the list we cannot discover those IDs.
- So about 290 of pitbull's 873 season games (January to 2026-02-22) are
  out of reach. We do not know whether the horizon is fixed or rolling
  (~9.5 months back). Assume it is rolling: ingest continuously and store
  everything the cards need.
- Season totals (wins, losses, win rate) come from league-v4, which covers
  the whole season. Per-game stats cover only the games we ingested.
- A player can have no solo queue games at all (gala), so the card needs an
  empty state.

Other limits:

- There is no LP history and no LP change per game. Snapshot league-v4
  ourselves (1 request per player, daily and after each ingest) and store
  tier, rank, LP, wins and losses with a timestamp.
- league-v4 shows only the current season. Snapshot the final 2026 rank
  before the ranked reset in January 2027.
- A match detail carries no rank: we cannot tell the tier of a past lobby.
- Filter remakes on the detail (see below).

## Per-game data (match-v5)

`metadata`: `dataVersion` (`"2"`), `matchId`, `participants` (10 PUUIDs).

`info`: `gameId`, `platformId` (`BR1`), `queueId` (420), `mapId` (11),
`gameMode` (`CLASSIC`), `gameType` (`MATCHED_GAME`), `gameName`,
`gameVersion` (16.23.x = patch 26.23), `gameCreation`, `gameStartTimestamp`,
`gameEndTimestamp` (epoch ms), `gameDuration` (s), `endOfGameResult`
(`GameComplete`), `tournamentCode` (empty outside tournament games),
`participants[10]`, `teams[2]`.

Rules for every metric:

- **Remakes:** drop games with `gameEndedInEarlySurrender` (or
  `teamEarlySurrendered`) true, and any game whose `endOfGameResult` is not
  `GameComplete`.
- **Duration:** normalise per minute with `timePlayed / 60`. `timePlayed` is
  per participant (seconds); `gameDuration` and `c.gameLength` are per game.
- **Challenges are not guaranteed.** Keys come and go between patches, and
  the ones marked † exist only for some participants of a game. A missing
  key means unknown, not 0.
- The schema changed during 2026; see [Schema drift](#schema-drift).

Each participant has 156 fields, and `challenges` holds 136 more (December
sample). `c.` = inside `participant.challenges`; every other field sits
directly on the participant.

### Identity, champion, position

| Field | Meaning |
|---|---|
| `puuid`, `riotIdGameName`, `riotIdTagline` | Player, with the Riot ID at that game |
| `participantId` | 1–10; joins to the timeline |
| `teamId` | 100 = blue, 200 = red |
| `win` | Won the game |
| `summonerId` | Legacy encrypted ID; do not use |
| `summonerName` | Always empty (replaced by Riot IDs) |
| `summonerLevel`, `profileIcon` | Account level and icon at that game |
| `championId`, `championName` | Champion |
| `champLevel`, `champExperience` | Final level and XP |
| `championTransform` | Kayn form (0 = none) |
| `teamPosition` | `TOP` `JUNGLE` `MIDDLE` `BOTTOM` `UTILITY`: **the position to use** |
| `individualPosition` | Riot's inferred position; can differ |
| `lane`, `role` | Legacy and unreliable (a top Fiora came back as `lane = JUNGLE`) |
| `positionAssignedByMatchmaking` | Position matchmaking assigned (new in 2026) |
| `selectedRolePreferences` | Queue role picks, e.g. `TOP.PRIMARY.TOP.MIDDLE.FILL` (new in 2026) |
| `c.playedChampSelectPosition` | 1 if the player played the assigned position |
| `perks` | Runes: `statPerks` {`offense`, `flex`, `defense`}, `styles[]` (primary/sub) with `selections[].perk`, `var1`–`var3` |
| `summoner1Id`, `summoner2Id` | Summoner spells |
| `item0`–`item6` | Final inventory; `item6` is the trinket |
| `roleBoundItem` | Role-bound item ID (undocumented) |

### Combat

| Field | Meaning |
|---|---|
| `kills`, `deaths`, `assists` | K / D / A |
| `c.kda` | (K + A) / D, computed by Riot |
| `c.takedowns` | Kills + assists |
| `c.killParticipation` | Takedowns / team kills (0–1) |
| `doubleKills`, `tripleKills`, `quadraKills`, `pentaKills`, `largestMultiKill`, `c.multikills` | Multikills |
| `unrealKills` | Always 0 |
| `killingSprees`, `largestKillingSpree`, `c.killingSprees` | Sprees; the two `killingSprees` disagree (2 vs 1 in our sample) |
| `firstBloodKill`, `firstBloodAssist` | First blood |
| `c.soloKills`, `c.quickSoloKills` | 1v1 kills |
| `c.outnumberedKills`, `c.killedChampTookFullTeamDamageSurvived` | Outplays |
| `c.pickKillWithAlly`, `c.immobilizeAndKillWithAlly`, `c.knockEnemyIntoTeamAndKill`, `c.killAfterHiddenWithAlly` | Coordinated kills |
| `c.killsNearEnemyTurret`, `c.killsUnderOwnTurret` | Dives and turret defence |
| `c.multikillsAfterAggressiveFlash`, `c.multiKillOneSpell`, `c.killsWithHelpFromEpicMonster`, `c.elderDragonMultikills` | Highlight kills |
| `c.fullTeamTakedown`, `c.acesBefore15Minutes`, `c.flawlessAces`, `c.doubleAces`, `c.shortestTimeToAceFromFirstTakedown`†, `c.perfectGame` | Aces and flawless games |
| `timeCCingOthers`, `totalTimeCCDealt`, `c.enemyChampionImmobilizations`, `c.highestCrowdControlScore`† | Crowd control (the † flag is 1 only on the game's top player) |
| `c.skillshotsHit`, `c.skillshotsDodged`, `c.landSkillShotsEarlyGame`, `c.dodgeSkillShotsSmallWindow` | Skillshots |
| `spell1Casts`–`spell4Casts`, `c.abilityUses`, `summoner1Casts`, `summoner2Casts` | Casts |
| `c.takedownsInAlcove`, `c.takedownsInEnemyFountain`, `c.outnumberedNexusKill`, `c.12AssistStreakCount`, `c.maxKillDeficit`, `c.blastConeOppositeOpponentCount`, `c.quickCleanse` | Trivia; mostly 0 |

### Damage

| Field | Meaning |
|---|---|
| `totalDamageDealtToChampions`, `physicalDamageDealtToChampions`, `magicDamageDealtToChampions`, `trueDamageDealtToChampions` | Damage to champions |
| `c.damagePerMinute` | Champion damage per minute |
| `c.teamDamagePercentage` | Share of the team's champion damage (0–1) |
| `c.highestChampionDamage`† | 1 only on the game's top damage dealer |
| `totalDamageDealt`, `physicalDamageDealt`, `magicDamageDealt`, `trueDamageDealt` | All damage, minions and monsters included |
| `largestCriticalStrike` | 0 for champions that do not crit |
| `damageDealtToBuildings`, `damageDealtToTurrets` | Structures |
| `damageDealtToObjectives`, `damageDealtToEpicMonsters` | Objectives and epic monsters |

### Survivability

| Field | Meaning |
|---|---|
| `totalDamageTaken`, `physicalDamageTaken`, `magicDamageTaken`, `trueDamageTaken` | Damage taken |
| `damageSelfMitigated` | Damage prevented by resistances and shields |
| `c.damageTakenOnTeamPercentage` | Share of the team's damage taken |
| `totalHeal`, `totalUnitsHealed`, `c.HealFromMapSources` | Healing |
| `totalTimeSpentDead`, `longestTimeSpentLiving` | Seconds |
| `c.deathsByEnemyChamps` | Deaths caused by champions |
| `c.survivedSingleDigitHpCount`, `c.survivedThreeImmobilizesInFight`, `c.tookLargeDamageSurvived` | Close calls |

### Teamplay and support

| Field | Meaning |
|---|---|
| `totalHealsOnTeammates`, `totalDamageShieldedOnTeammates`, `c.effectiveHealAndShielding` | Heals and shields on allies |
| `c.saveAllyFromDeath` | Saves |
| `c.completeSupportQuestInTime`, `c.fasterSupportQuestCompletion`† | Support quest |
| `c.fistBumpParticipation` | Emote trivia |
| `allInPings`, `assistMePings`, `basicPings`, `commandPings`, `dangerPings`, `enemyMissingPings`, `enemyVisionPings`, `getBackPings`, `holdPings`, `needVisionPings`, `onMyWayPings`, `pushPings`, `retreatPings`, `visionClearedPings` | End-of-game ping counts; several are always 0. Do not show. |

### Economy and farming

| Field | Meaning |
|---|---|
| `goldEarned`, `goldSpent`, `c.goldPerMinute` | Gold |
| `c.bountyGold` | Bounty gold collected |
| `totalMinionsKilled` | Lane CS |
| `neutralMinionsKilled` | Jungle CS (CS = sum of both) |
| `totalAllyJungleMinionsKilled`, `totalEnemyJungleMinionsKilled`, `c.alliedJungleMonsterKills`, `c.enemyJungleMonsterKills` | Own and enemy jungle; the `c.` pair counts in a different unit |
| `c.moreEnemyJungleThanOpponent` | Counter-jungling vs the enemy jungler; can be negative |
| `c.scuttleCrabKills`, `c.initialCrabCount`, `c.initialBuffCount`, `c.buffsStolen` | Jungle control |
| `c.twentyMinionsIn3SecondsCount` | Fast wave clears |
| `itemsPurchased`, `consumablesPurchased`, `c.legendaryItemUsed` | Purchases; the last one lists legendary item IDs |
| `c.legendaryCount` | 0 even with four legendaries; do not trust |
| `c.fastestLegendary`† | Time of the first legendary (February only) |

### Vision

| Field | Meaning |
|---|---|
| `visionScore`, `c.visionScorePerMinute` | Vision score |
| `wardsPlaced`, `c.stealthWardsPlaced` | Wards placed |
| `detectorWardsPlaced`, `c.controlWardsPlaced`, `visionWardsBoughtInGame` | Control wards placed and bought |
| `sightWardsBoughtInGame` | Always 0 |
| `wardsKilled`, `c.wardTakedowns`, `c.wardTakedownsBefore20M` | Wards cleared |
| `c.highestWardKills`† | 1 only on the game's top ward clearer |
| `c.controlWardTimeCoverageInRiverOrEnemyHalf`† | Share of time a control ward covered the river or enemy half |
| `c.visionScoreAdvantageLaneOpponent` | Vision vs the lane opponent, relative; can be negative |
| `c.wardsGuarded`, `c.twoWardsOneSweeperCount`, `c.unseenRecalls` | Trivia |

### Objectives

| Field | Meaning |
|---|---|
| `turretKills`, `turretTakedowns`, `c.turretTakedowns`, `turretsLost` | Towers |
| `c.turretPlatesTaken` | Plates |
| `firstTowerKill`, `firstTowerAssist`, `c.firstTurretKilled`, `c.firstTurretKilledTime`†, `c.quickFirstTurret`, `c.takedownOnFirstTurret` | First tower |
| `c.kTurretsDestroyedBeforePlatesFall`, `c.outerTurretExecutesBefore10Minutes`, `c.soloTurretsLategame`†, `c.turretsTakenWithRiftHerald`, `c.multiTurretRiftHeraldCount` | Other tower feats |
| `inhibitorKills`, `inhibitorTakedowns`, `inhibitorsLost`, `c.lostAnInhibitor` | Inhibitors |
| `nexusKills`, `nexusTakedowns`, `nexusLost`, `c.hadOpenNexus` | Nexus |
| `dragonKills`, `c.dragonTakedowns`, `c.earliestDragonTakedown`†, `c.perfectDragonSoulsTaken`, `c.teamElderDragonKills`, `c.elderDragonKillsWithOpposingSoul`, `c.InfernalScalePickup` | Dragons |
| `baronKills`, `c.baronTakedowns`, `c.soloBaronKills`, `c.teamBaronKills`, `c.earliestBaron`† | Baron |
| `c.riftHeraldTakedowns`, `c.teamRiftHeraldKills`, `c.dancedWithRiftHerald` | Rift Herald |
| `c.voidMonsterKill` | Void monster takedowns (grubs, herald) |
| `objectivesStolen`, `objectivesStolenAssists`, `c.epicMonsterSteals`, `c.epicMonsterStolenWithoutSmite` | Steals; rare |
| `c.epicMonsterKillsNearEnemyJungler`, `c.epicMonsterKillsWithin30SecondsOfSpawn`, `c.junglerTakedownsNearDamagedEpicMonster` | Objective timing |

### Laning and early game

| Field | Meaning |
|---|---|
| `c.laneMinionsFirst10Minutes` | Lane CS at 10 min |
| `c.jungleCsBefore10Minutes` | Jungle CS at 10 min |
| `c.maxCsAdvantageOnLaneOpponent`, `c.maxLevelLeadLaneOpponent` | Peak lead over the lane opponent |
| `c.laningPhaseGoldExpAdvantage`, `c.earlyLaningPhaseGoldExpAdvantage` | 0/1 flags: ahead in gold and XP at the end of (early) laning |
| `c.takedownsFirstXMinutes`, `c.takedownsBeforeJungleMinionSpawn`, `c.takedownsAfterGainingLevelAdvantage` | Early takedowns (X is not documented) |
| `c.junglerKillsEarlyJungle`†, `c.killsOnLanersEarlyJungleAsJungler`† | Junglers only |
| `c.killsOnOtherLanesEarlyJungleAsLaner`†, `c.getTakedownsInAllLanesEarlyJungleAsLaner`† | Laners only |

### Game state and integrity flags

| Field | Meaning |
|---|---|
| `timePlayed` | Seconds this participant was in the game |
| `c.gameLength` | Game length in seconds (float) |
| `gameEndedInEarlySurrender`, `teamEarlySurrendered` | **Remake**: drop the game |
| `gameEndedInSurrender` | Normal surrender; the game counts |
| `gameEndedInIGNBSurrender`, `teamIGNBSurrendered`, `causedGameEndFromIGNBSurrender`, `wasPremadeWithIGNBGameEndCauser` | Surrender flags new in 2026, undocumented. Never display. |
| `wasAfk`, `wasSevereTransgressor`, `wasPremadeWithSevereTransgressor`, `PlayerBehavior` | Behaviour flags. Never display. |
| `eligibleForProgression` | Progression flag, not a stat |

Ignore (other modes, or always empty): `PlayerScore0`–`PlayerScore11`,
`missions.playerScore0`–`playerScore11`, `playerAugment1`–`playerAugment6`,
`placement`, `subteamPlacement`, `playerSubteamId` (Arena), `c.SWARM_*`
(10 keys, Swarm mode), `c.poroExplosions`, `c.snowballsHit`,
`c.killsOnRecentlyHealedByAramPack` (ARAM), `c.mejaisFullStackInTime`.

### Teams

| Field | Meaning |
|---|---|
| `teamId`, `win` | Side and result |
| `bans[]` | `championId` (−1 = no ban) and `pickTurn` (1–10) |
| `objectives.<name>` | `{first, kills}` for `baron`, `champion` (team kills), `dragon`, `horde` (void grubs), `inhibitor`, `riftHerald`, `tower`, plus `atakhan` (February) or `voidGator` (December) |
| `feats` | February only: `EPIC_MONSTER_KILL`, `FIRST_BLOOD`, `FIRST_TURRET` → `featState` |

### Schema drift

Between the February (16.4) and December (16.23) samples:

- Teams: `feats` and `objectives.atakhan` disappeared; `objectives.voidGator`
  appeared.
- New participant fields in December: `wasAfk`, `wasSevereTransgressor`,
  `wasPremadeWithSevereTransgressor`, the four IGNB flags,
  `positionAssignedByMatchmaking`, `selectedRolePreferences`.
- Challenges: `fastestLegendary` and `fasterSupportQuestCompletion` appear
  only in February; `shortestTimeToAceFromFirstTakedown` only in December.

Parse defensively: unknown keys are ignored and missing keys stay unknown.

## Timeline data (match-v5 timeline)

- `info.frameInterval` = 60000 ms. `frames[i].timestamp` ≈ minute `i`; the
  last frame is the end of the game (32 frames for a 30-min game).
- `frames[i].events` holds the events of the minute before that frame. Each
  event carries its own `timestamp` in ms.
- `info.participants[]` maps `participantId` → `puuid`. `participantFrames`
  is keyed `"1"`…`"10"`.

### participantFrames (cumulative at the frame)

| Field | Meaning |
|---|---|
| `totalGold`, `currentGold` | Gold earned so far, gold unspent |
| `xp`, `level` | Experience and level |
| `minionsKilled`, `jungleMinionsKilled` | Lane CS and jungle CS |
| `position` `{x, y}` | Map position at that instant: one point per minute, not a path |
| `timeEnemySpentControlled` | Cumulative CC applied to enemies (ms) |
| `damageStats` | `{physical,magic,true,total}DamageDone`, `…DoneToChampions`, `…Taken` (12 keys) |
| `championStats` | Current stats: `health`, `healthMax`, `healthRegen`, `power`, `powerMax`, `powerRegen`, `armor`, `magicResist`, `attackDamage`, `abilityPower`, `attackSpeed`, `abilityHaste`, `cooldownReduction`, `armorPen`, `armorPenPercent`, `bonusArmorPenPercent`, `magicPen`, `magicPenPercent`, `bonusMagicPenPercent`, `lifesteal`, `omnivamp`, `physicalVamp`, `spellVamp`, `ccReduction`, `movementSpeed` |
| `goldPerSecond` | Unreliable (mostly 0); ignore |

### Events (seen in both games)

| Type | Fields |
|---|---|
| `CHAMPION_KILL` | `killerId`, `victimId`, `assistingParticipantIds`, `position`, `bounty`, `shutdownBounty`, `killStreakLength`, plus `victimDamageDealt`, `victimDamageReceived`, `victimTeamfightDamageDealt`, `victimTeamfightDamageReceived` (per-spell damage breakdown) |
| `CHAMPION_SPECIAL_KILL` | `killType` (`KILL_FIRST_BLOOD`, `KILL_MULTI`, `KILL_ACE`), `multiKillLength`, `killerId`, `position` |
| `ELITE_MONSTER_KILL` | `monsterType` (`DRAGON`, `BARON_NASHOR`, `RIFTHERALD`, `HORDE`), `monsterSubType` (`FIRE_DRAGON`, `AIR_DRAGON`, `EARTH_DRAGON`, …), `killerId`, `killerTeamId`, `assistingParticipantIds`, `bounty`, `position` |
| `DRAGON_SOUL_GIVEN` | `name`, `teamId` |
| `BUILDING_KILL` | `buildingType` (`TOWER_BUILDING`, `INHIBITOR_BUILDING`), `towerType` (`OUTER_TURRET`, `INNER_TURRET`, `BASE_TURRET`, `NEXUS_TURRET`), `laneType`, `killerId`, `assistingParticipantIds`, `teamId`, `bounty`, `position` |
| `TURRET_PLATE_DESTROYED` | `killerId`, `laneType`, `teamId`, `position` |
| `WARD_PLACED`, `WARD_KILL` | `creatorId` / `killerId`, `wardType` (`YELLOW_TRINKET`, `SIGHT_WARD`, `CONTROL_WARD`, `BLUE_TRINKET`) |
| `ITEM_PURCHASED`, `ITEM_SOLD`, `ITEM_DESTROYED` | `participantId`, `itemId` |
| `ITEM_UNDO` | `participantId`, `beforeId`, `afterId`, `goldGain` |
| `SKILL_LEVEL_UP` | `participantId`, `skillSlot`, `levelUpType` (`NORMAL`, `EVOLVE`) |
| `LEVEL_UP` | `participantId`, `level` |
| `OBJECTIVE_BOUNTY_PRESTART`, `OBJECTIVE_BOUNTY_FINISH` | `teamId`, `actualStartTime` |
| `PAUSE_END`, `GAME_END` | `realTimestamp`; `GAME_END` also has `winningTeam`, `gameId` |

### What the timeline adds

- **Lane differences at 10 and 15 min.** The opponent is the participant on
  the other team with the same `teamPosition`. Diff `totalGold`, `xp` and
  `minionsKilled + jungleMinionsKilled` at `frames[10]` and `frames[15]`.
  Example: pitbull (Viego, mid) at 15 min was +1174 gold, −20 CS and −38 XP
  against his opponent.
- Damage or gold at a given minute, time of the first completed item, where
  and when kills and deaths happen (early ganks), objective timing.
- A game that ends before minute 15 has no `frames[15]`.
- A timeline doubles the request cost. The detail's challenges already give
  early-game signals (`c.laneMinionsFirst10Minutes`,
  `c.maxCsAdvantageOnLaneOpponent`, `c.laningPhaseGoldExpAdvantage`), so
  timelines can be limited to championship games or recent games.

## Not available

- MMR or any hidden rating. Never exposed, and we must not estimate it.
- LP history and LP change per game: we snapshot league-v4 ourselves.
- Rank of a past game's lobby, or the player's rank at the time of a game.
- Games older than the match list horizon (2026-02-22 as of 2026-12-04).
- Duo or premade partners in ranked.
- Champion select: pick order, hovers, trades, role swaps. We only get
  `bans[].pickTurn`, `positionAssignedByMatchmaking` and
  `selectedRolePreferences`.
- Chat, voice, and ping content or timing; pings are end-of-game counts.
- Continuous movement: one position per minute, plus event positions.
- Replays of past games.
- Honor, reports, penalties. The integrity flags above exist, but we must
  not show them.
- **Custom games** (verified 2026-12-05, 16 requests): our key cannot list
  them (`queue=0` and `type=tourney` return 0 IDs for all four accounts;
  the unfiltered list holds only matchmade games) and cannot fetch one by
  ID (404 since 2021, developer-relations issue #472). Riot DevRel,
  2024-07-18: "To protect player privacy, you can only get custom match
  history using RSO clients, NOT your product API key." RSO (Riot sign-in)
  needs a Production key. So championship games played in a plain custom
  lobby reach us only as a scoreboard an admin types
  ([Championship games](#championship-games)).
- Tournament API (codes, lobby events): needs a Production key ("Running
  tournaments" is a Production use case). A tournament-code game is a
  normal match-v5 game with `tournamentCode` set: it shows in a player's
  list with `type=tourney` and fetches by ID like any other. The
  `tournament-stub-v5` API lets the code flow be built before approval;
  sampled 2026-12-05 ([Tournament codes](#tournament-codes), Live check).

## Riot policy constraints

Read on 2026-12-05 from the developer portal (General, "LAST UPDATED: MAY
29, 2025"; League of Legends, developer.riotgames.com/docs/lol#game-policy)
and its help-center copies (support-developer.riotgames.com: General
Policies, updated 2025-05-29; League of Legends, updated 2025-03-11).
Quotes are exact.

- **Game Integrity, every version:** "Products cannot create alternatives
  for official skill ranking systems such as the ranked ladder. Prohibited
  alternatives include MMR or ELO calculators."
- **Help-center versions only (General and LoL):** "Leaderboards or
  rankings based off of a third party platform's community tournaments or
  challenges that would not reasonably be interpreted as official are
  allowed."
- "Products may not expose a player's historic Riot IDs" (help-center
  General).
- "Products cannot identify or analyze players who are deliberately hidden
  by the game." (LoL)
- "Products may not publicly display a player's match history from the
  custom match queue unless the player opts in to share this specifically
  for League of Legends. Otherwise, a player's custom match data may only
  be made available to them using RSO." (LoL, unapproved use cases)
- "Your product cannot feature betting or gambling functionality."
  (Monetization, every version); tournaments must "Not include any
  gambling".
- "Any new features or changes to a product must be audited through the
  product's page in the Developer Portal" (help-center General, Product
  Registration).
- Approved Production-key uses include "Showing (self) player stats",
  "Running tournaments" and "Aggregate player stats (no specific
  players)"; a Personal key covers "Personal sites".

What the site does about them:

- **Ranked numbers are attributes, never a rating.** The ranked radar is a
  play-style profile ("atributos"): per axis, against fixed references,
  from the player's own ranked games ([Card scoring v2](#card-scoring-v2)).
  Never average the ranked axes into one number — not in the backend, not
  in the frontend —, never sort or list league players by a ranked axis,
  and never call a ranked number rating, nota, Elo, MMR, tier or rank. No
  Riot tier names, emblems or LP-like units on any scale or tooltip ("top
  of solo queue", not "Challenger"). The only rank shown is the official
  league-v4 tier, division and LP.
- **The overall is the league's own score.** The card's one big number is
  the **Nota Rakuzan** ("Rakuzan rating"), computed only from Rakuzan
  League championship games among league players — the "community
  tournaments" clause above. Wording rule: always named as the league's
  ("Nota Rakuzan"), never a bare "rating", Elo, MMR, tier or rank; its
  caption (a locale key) reads "Calculada só com jogos da Rakuzan League.
  Não é ranking da Riot nem MMR." / "Computed only from Rakuzan League
  games. Not a Riot ranking or MMR."; no Riot tier names, emblems or LP-like
  units; never used to guess a ranked tier. No league player's ranked game
  enters it: the fixed scale constants it uses (`benchmarks.json`) come
  from anonymous aggregate data and pro / top-of-solo-queue references,
  frozen for the season. A championship table sorted by it is allowed.
- **Before any championship game** the overall slot shows a muted "–" and a
  localized "waiting for championship games" line — never a number and
  never a ranked substitute.
- **Championship stats are public by consent.** The join and claim pages
  carry one line (locale key): "Os números dos seus jogos do campeonato
  ficam públicos no site." / "Your championship game stats are public on
  the site." — the custom-match opt-in rule, which applies once
  championship games come from Riot.
- **No historic Riot IDs.** A per-game row shows the player's current
  nickname and Riot ID from `players`, never `riotIdGameName` /
  `riotIdTagline` read from a stored match, and never another
  participant's name or stats.
- **No shaming.** No "worst" lists, never name who sets a floor, and low
  values render neutrally. Never display the integrity flags (`wasAfk`,
  `wasSevereTransgressor`, the `wasPremadeWith…` and IGNB fields,
  `PlayerBehavior`) or ping counts.
- Players outside the league appear in every match. Use them only as an
  anonymous aggregate reference population; never show their names or
  stats. The one narrow exception is an admin's test game: besides league
  players, it shows, to admins only, the people the admin named on its
  sides by Riot ID (who joined the admin's test); everyone else in its
  match counts in the side totals and is never stored
  ([Test games](#test-games)).
- **Riot data stays out of the tavern.** The tavern is a betting satire,
  and Riot bans betting functionality in API products. Per-game stats
  (`GET /api/players/{id}/games`) and any stats hub live on the player
  page or a route of their own; the tavern may link there but never
  renders Riot data inside its route. The key application describes the
  tavern honestly.
- Our Personal key covers a private, non-commercial site for the league's
  ~35 players. A wider public audience would need a Production key
  application. The site must carry Riot's "not endorsed by Riot Games"
  notice. Each new card feature goes through the product's page in the
  Developer Portal.
- Re-read developer.riotgames.com/policies before launch.

## Card formulas

What `internal/cards` derives per game, and the card's front (spec:
[Player cards](league_rules.md#player-cards); JSON shape: `cards.Card`).
How the per-game values become 1–99 axes and the Nota Rakuzan is
[Card scoring v2](#card-scoring-v2), which replaces v1's peer percentiles.

- **Games:** every stored ranked game of the account (ingest stores them
  from `RANKED_SINCE` on), minus remakes ([rule](#per-game-data-match-v5))
  and participants with `timePlayed` 0. A missing `endOfGameResult` does
  not drop a game. `min` = `timePlayed / 60`.
- **Queue:** solo/duo (420) with at least 15 games; else flex (440) with at
  least 15, shown as flex; else `not_enough_data` on the queue with more
  games.
- **Position:** the roster position when it is a lane, else the most
  frequent `teamPosition` in the card's queue (the earlier lane on a tie).
  Which games and anchors the ranked axes use:
  [Ranked view](#ranked-view).

Per-game metrics, one `card_games` column each (↓ = lower is better):

| Axis | Per-game metrics |
|---|---|
| `fighting` | `(kills + assists) / min`; `c.killParticipation` |
| `damage` | `totalDamageDealtToChampions / min`; `c.teamDamagePercentage` |
| `survival` | `deaths / min` ↓; `totalTimeSpentDead / timePlayed` ↓ |
| `farming` | `(totalMinionsKilled + neutralMinionsKilled) / min`; `goldEarned / min` |
| `vision` | `visionScore / min`; `detectorWardsPlaced / min`; `wardsKilled / min` |
| `earlyGame` | `c.laneMinionsFirst10Minutes + c.jungleCsBefore10Minutes`; `c.maxCsAdvantageOnLaneOpponent`; `c.laningPhaseGoldExpAdvantage` (share of games ahead) |
| `precision` | `c.skillshotsHit / min`; `c.landSkillShotsEarlyGame` (stored, shown in the details panel; v2 scores hits per minute only) |
| `evasion` | `c.skillshotsDodged / min`; `c.dodgeSkillShotsSmallWindow / min` |

Vision reads the participant fields instead of `c.controlWardsPlaced` and
`c.wardTakedowns`: never missing, and equal to them for 98% and 96% of
the 14,320 participants stored on 2026-12-04.

Front stats, over the card queue's games: KDA `(Σkills + Σassists) /
max(Σdeaths, 1)`; CS/min `Σcs / Σmin`; win rate from the latest league-v4
snapshot of the queue (whole season), else from the games. Top champions:
most games, then win rate. Highlights: axes at 80 or more (either view,
[Card scoring v2](#card-scoring-v2)), up to 3 champions with 10+ games and
a 60%+ win rate, pentakills.

Champion IDs and names come from Data Dragon `champion.json`, embedded as
`internal/cards/champions.json`; the match's `championName` is a fallback
for newer champions (it spells `FiddleSticks`, Data Dragon `Fiddlesticks`).

Performance: a card never parses raw JSON. `cards.Sync` derives one
`card_games` row (`0004_cards.sql`) per account and stored match, once; a
row records `formulaVersion`, and bumping it re-derives every row. `Sync`
holds its lock one batch of 100 matches at a time, so concurrent runs take
turns, and it returns at once when no match or match ID was stored since
its last complete run. A card first derives what is pending for up to 2 s,
then uses the rows derived so far: on a new database or after a
`formulaVersion` bump, early cards lack the games still pending. Running
`Sync` after each ingest run keeps that work off card requests. v2 reads
the player's own axes games (a median needs the values, not sums: at most
a few hundred rows of 18 numbers) and the season's championship lines
(`series_game_players`, a few hundred rows for the whole league); it never
loads other league players' ranked games. Measured on 2026-12-04 with
1,489 matches: deriving all of them took ~1 s on every CPU and ~3.4 s on
one (2.3 ms per match, mostly JSON decoding); a v1 card otherwise took
~5 ms, and ~40 ms with all 29 rostered players linked (simulated, 11,244
rows).

## Card scoring v2

Decided 2026-12-05. The user's binding rules are in
[Player cards](league_rules.md#player-cards) ("Scales in v2", "What a 99
is in practice"); this section turns them into formulas and is the one
spec the code follows. It replaces v1's peer percentiles. Inputs:
a reference population built from our stored games; pro (gol.gg 2026
LCK/LPL/LEC/CBLOL, Oracle's Elixir 2026) and top-of-solo-queue (GPTilt
Challenger 10K via the Riot API, EloAscend BR 16.23) benchmarks; a
variance-components and small-sample study of our data; Riot's policy
text ([Riot policy constraints](#riot-policy-constraints)). Every choice
is listed with the options it beat in [Decisions](#decisions).

### Three numbers, two views

| | Ranked radar ("Solo/duo") | Championship radar ("Campeonato") | Nota Rakuzan |
|---|---|---|---|
| Games | the card queue's ranked games | the season's [championship games](#championship-games) at the player's league position | as the championship radar |
| Per metric | median (mean for sparse metrics) | mean (per-minute metrics: total over total minutes) | as the championship radar |
| Scale | the [axis scale](#the-axis-scale), fixed per metric and position | the same axis scale | re-anchored on the league's players at the same position |
| Compared with league players | never | never | yes — the only number that is |
| Shows with | 15 known games per metric | 3 games per axis | 3 games and 3 peers |

- Both radars use one scale per (metric, position), so their series
  overlay and compare like with like. Neither moves when another league
  player plays: their anchors are constants frozen for the season.
- The Nota Rakuzan is the card's one big number and the only one that
  weighs the player against the other league players at the same
  position.
- The ranked axes are never averaged into one number.

### Axes and metrics

Each axis is the weighted mean of its metrics' scores. ↓ = lower is
better. *agg* = how the ranked view aggregates the games: median, or mean
where the per-game median is 0 for most players. **S** = also on the
scoreboard an admin types for a championship game; the others exist only
in Riot games. The first metric is the axis's **headline**: the real value
the radar label shows beside the score.

| Axis | Kind | Metrics: per-game formula [weight, agg] |
|---|---|---|
| `fighting` | league-referenced | kill participation `c.killParticipation` (typed: `(K + A) / team kills`) **S** [2, median]; takedowns/min `(kills + assists) / min` **S** [1, median] |
| `damage` | standard | damage/min `totalDamageDealtToChampions / min` **S** [1, median]; damage share `c.teamDamagePercentage` (typed: `damage / team damage`) **S** [2, median] |
| `survival` | standard | deaths/min ↓ `deaths / min` **S** [1, median]; dead share ↓ `totalTimeSpentDead / timePlayed` [1, median] |
| `farming` | standard | CS/min `(totalMinionsKilled + neutralMinionsKilled) / min`, adjusted to a game of typical length by the role curve **S** [1, median; support: on the mid/top knots] — per-role knots from the user's table (docs/league_rules.md, Player cards) |
| `gold` | standard | gold/min `goldEarned / min` **S** [1, median] — its own axis (the user, 2026-12-05: "vamos adicionar um eixo de ouro e deixar ouro separado") |
| `vision` | standard | vision/min `visionScore / min` **S** [2, median]; control wards/min `detectorWardsPlaced / min` [1, mean]; wards killed/min `wardsKilled / min` [1, median] |
| `earlyGame` | league-referenced | CS at 10 `c.laneMinionsFirst10Minutes + c.jungleCsBefore10Minutes` [1, median; not scored for support]; max CS lead `c.maxCsAdvantageOnLaneOpponent` [1, median]; laning lead `c.laningPhaseGoldExpAdvantage`, 0/1 [1, mean = share of games ahead] |
| `precision` | league-referenced | skillshots hit/min `c.skillshotsHit / min` [1, median] — only games with at least one hit count (a 0 means the champion had no skillshot to land; the user, 2026-12-05); no share-of-games threshold; the reference counts games with hits only |
| `evasion` | league-referenced | skillshots dodged/min `c.skillshotsDodged / min` [1, median]; quick dodges/min `c.dodgeSkillShotsSmallWindow / min` [1, mean] |

- `min` = `timePlayed / 60` in a Riot game, the game's duration / 60 in a
  typed scoreboard. A missing `c.` key is unknown, never 0.
- **Support and farming:** at the support position the farming axis is **not applicable** — empty on the radar, `missing: not_applicable` (the user, 2026-12-07: "quando a role for sup não mostra farm, só no overall"; it showed, on the mid/top CS/min knots, from 2026-12-05 until then). The overall role (every lane together) still scores it. It has no weight in the support's Nota. Support CS at 10 is not scored.
- **Gold is its own axis** (the user, 2026-12-05): gold/min, standard,
  for every position, 99 at 460/505/470/535/350 (top/jungle/mid/bot/
  support). Farming is CS/min only.
- **Precision counts hits only:** skillshots that hit champions, per
  minute — never abilities cast (`spell1Casts`…, `c.abilityUses`):
  junglers spend cheap spells on camps and minions, and casts say nothing
  about aim. Early skillshots hit (`c.landSkillShotsEarlyGame`, a count,
  not per minute) moved to the details panel. Skillshot counts depend on
  the champion (many have none; Zeri and Mel make the top values), so a
  game with no hit is left out — the champion had none to land (the user,
  2026-12-05) — and every game with a hit counts, however few: once the
  view has its minimum games (15 ranked, 3 championship), precision shows
  from one game with a hit, shrunk and flagged `small`. It is null with
  `few_skillshots` only when no game has a hit. Its reference (floor,
  typical, excellence, `k`) is computed over games with a hit too.
- **Evasion** stays (the user's axis list), but players barely differ on
  it: the share of its variance that belongs to the player (ρ) is 0.04–0.07,
  against 0.2–0.6 elsewhere, so shrinkage keeps most players near 60. It
  weighs 0 in the Nota Rakuzan. An Objectives axis (structure damage/min,
  share of the team's turrets and epic monsters) is ready to replace it if
  the user agrees; its metrics are in the details panel meanwhile.

### The axis scale

Per (metric, position), `benchmarks.json` holds three knots (plus extra
`knots` [value, score] where a scale needs them: CS/min), and the score is
the piecewise-linear line through them:

| Knot | Score |
|---|---|
| `floor` | 30 |
| `typical` | 60 |
| `excellence` | 99 |

- Linear between knots; 99 at and above `excellence`; below the lowest
  knot its segment's slope continues down to 1. Scores are rounded and
  clamped to 1–99. ↓ metrics compare on the negated value (their `floor`
  is the high end). When `floor` = `typical` (a metric whose low end is 0
  at the position), anything below `typical` scores 30.
- **CS/min is calibrated per role** — the user's table (docs/league_rules.md,
  Player cards), the same knots in both views, hand-set in `anchors.json`
  as knots alone: bot 2.9 → 1, 5.8 → 25, 7.2 → 50, 8.5 → 80, 9.5 → 95,
  10.0 → 99; mid and top 2.6, 5.2, 6.5, 7.8, 8.8, 9.2; jungle 2.4, 4.8,
  5.8, 6.8, 7.5, 8.2. The generator reads `floor` (30) and `typical` (60)
  off the line (bot 6.08 and 7.63; mid/top 5.46 and 6.93; jungle 5.0 and
  6.13). Support does not enter it (the farming axis does not apply).
- **Game length (CS/min):** each game's CS/min is scaled to a game of
  typical length before it is scored: `x · E(T) / E(t)`, where `E` is the
  role's reference curve (the median CS/min of the reference games per
  5-minute bucket of game length, buckets with 100+ games, linear between
  bucket midpoints and flat beyond the ends), `t` the game's minutes and
  `T` the reference's median game length (28.8 minutes in 2026.1). The
  curve is in `benchmarks.json` (`length`). The card still shows CS/min
  as played; only the score uses the scaled value. In 2026.1 the curve is
  flat from 15 to 30 minutes and falls about 5–10% by 40+ minutes (bot
  7.60 at 15–20, 7.32 at 40–45; mid 7.47 and 6.78): long games are scaled
  up a little, short ones down a little. Games under 15 minutes are too
  few (under 100 per role) to have a bucket of their own.

**Kinds of axis** (the user's rule, 2026-12-05):

- **Standard** — `damage`, `survival`, `farming`, `gold`, `vision`: metrics that
  mean the same for everyone (CS, gold, damage and vision per minute,
  deaths). All their knots are fixed numbers, hand-set in
  `tools/benchmarks/anchors.json` and never moved by a regeneration: the
  score shows the player's real level against the game's excellence,
  never lifted or lowered by how the league compares. The radar label and
  tooltip show the headline's real value beside the score ("Farm 74 ·
  8.3 CS/min").
- **League-referenced** — `fighting`, `earlyGame`, `precision`,
  `evasion`: metrics too champion-, role- or tempo-dependent for a
  universal low end. `floor` and `typical` come from the league's
  reference population and follow it at each regeneration, so a weak
  league player is not a 20; `excellence` stays the metric's excellence
  target, so the league's best is not a 99 just for being the best.

**Reference population** ("the league's distribution"): every anonymous
participant of the league players' stored ranked solo/duo games — the
lobbies the league plays in. Benchmark 2026.1 (regenerated 2026-12-05
with the per-role CS/min knots and the precision rule): 2,237 games,
20,035 player-games (TOP 3,895, JUNGLE 3,840, MIDDLE 4,158, BOTTOM 3,861,
UTILITY 4,281), patches 16.1–16.23, 2026-01-11 to 2026-12-05, mostly
Emerald to Master lobbies. League players' own rows are
excluded, so no league player moves another's scale. `floor` = the
reference per-game p10 at the position (p90 for ↓), `typical` = its p50
(the mean for a mean-agg metric). A per-game p10 sits far below any
player's median (pure chance spreads a 20-game median only from p33 to
p67), so on the 7 linked players with 15+ games the axes read 45–90, with
standouts at 80–99 and no zeros.

**Excellence targets** — one per (metric, position), the same in both
views:

- **The user's anchors** for CS/min (above).
- **The pro average** (gol.gg 2026, players with 10+ games; Oracle's
  Elixir) for organisation metrics, where an organised 5v5 is the
  ceiling: kill participation, CS at 10, vision/min, control wards/min,
  wards killed/min, and bot damage share.
- **The top of solo queue** (the top 10% of player averages, GPTilt
  Challenger 10K, corrected to 2026 patches) for tempo metrics, where pro
  games are slower and less bloody than amateur ones (BR amateurs already
  out-damage pros): damage/min, damage share (except bot), gold/min,
  deaths/min, dead share.
- **Derived** where no outside benchmark exists (takedowns/min, max CS
  lead, laning lead, skillshots hit and dodged): `typical + max(2·ρ·σ,
  0.3·(p90 − p10))`, with σ the per-game SD of values winsorized to
  [p01, p99] and ρ the metric's between-player share ([Shrinkage](#shrinkage)).
  It reproduces the curated top-of-solo-queue values where both exist
  (CS/min 8.2/7.8/8.2/8.5 against 8.2/7.8/8.3/8.5).

### Shrinkage

One great game never makes a 99: a player's value is pulled toward the
position's typical value until their games add up.

- `k` per metric = `(1 − ρ²) / ρ²`, where ρ is the between-player share of
  the per-game SD (one-way random effects over reference accounts with 2+
  games at a position; the median over positions), **clamped to [2, 8]**.
  `k` is the number of games at which the player's own data weighs as
  much as the prior. Benchmark 2026.1 (as generated; values winsorized
  before the variance split): vision/min and control wards/min 2;
  CS/min 4.2; skillshots hit/min 5.3 (games with a hit only); deaths/min
  5.6; dead share 5.9; damage share 6.3; wards killed/min 6.7; CS at 10
  7.3; every other metric 8. The generated file is the source of truth.
- Weight of the player's own value: `r = n / (n + k)` for a mean,
  `r = n / (n + 1.57·k)` for a median (a median is ~64% as efficient);
  `n` = the games where the metric is known.
- Shrunk value: `x̃ = prior + r · (x − prior)`, then scored on the axis
  scale. Each view names its prior below.

### Ranked view

- **Games:** the card queue ([Card formulas](#card-formulas)). **Axes
  position:** the card position when it has 15+ games in the card queue;
  else the lane with the most games there, when it has 15+ (the card says
  "attributes as jungle"); else all the queue's games, scored with the
  card position's anchors. Flex uses the solo/duo references, and the
  tooltip says so.
- **Per metric:** the median of the per-game values (the mean for a
  mean-agg metric) over the axes games where it is known; it counts with
  15+ known games (precision: from one game with a hit, once there are 15+
  axes games). Prior: the position's `typical` (score 60).
- **Axis:** the rounded weighted mean of its counting metrics' scores;
  null when none counts (`not_enough_games`; `few_skillshots` for
  precision). An axis resting on fewer than 30 games is `small`: the card
  says the sample is small.
- Real values: the unshrunk median (or mean) of each metric, so the label
  shows what the player actually did — CS/min as played, before the
  game-length scaling that only the score uses; precision over the games
  with a hit.
- No league player is compared: v1's `axesPeers` is gone.

### Championship view

- **Games:** the current season's championship games the player played at
  their **league position** — the position with the most lines this
  season, a tie going to the roster position. Games at other positions are
  listed (`/games`) but not scored. A game counts only while its series
  has a played result (not a walkover) with at least that many games; a
  correction that breaks this leaves the rows, ignored, until an admin
  fixes them.
- **Per game:** a Riot game reads its `card_games` row; a typed scoreboard
  gives the **S** metrics only, everything else unknown. Each value is
  winsorized to the position's reference [p01, p99], so one stomp cannot
  carry a mean of six — widened to the scale's knots where they lie
  outside it (support vision's 4.2 sits above its p99 of 3.95), so a
  player at excellence game after game reaches 99, as in the ranked view.
  A CS/min value is first scaled to a game of typical length (Game
  length, above). Precision leaves out the games without a hit.
- **Mean:** per-minute metrics are total over total minutes (Σ count /
  Σ min: a short game weighs less); shares and 0/1 flags are plain means.
- **Prior — the position's league mean:** `L` = the mean of every line at
  the position this season (`N` lines, all players), pulled toward the
  scale while lines are few: `μ = (N·L + 10·typical) / (N + 10)`. A
  position with one or two players is never its own prior.
- **Per metric:** `x̃ = μ + r · (x − μ)` with `r = n / (n + k)`, scored on
  the axis scale.
- **Axis:** shows with 3+ games where one of its metrics is known
  (precision: 3+ games at the position and one with a hit); `small`
  below 6. Early game, precision and evasion are null (`no_data`) while
  every championship game is a typed scoreboard.
- The league enters only through the prior: no player is ranked against
  another here.

### Nota Rakuzan

The overall rating: the only number that weighs the player against the
other league players at the same position — per metric, the league's
lowest at the position and the excellence target, then weights per
position (the user's design).

- **Metrics:** the scoreboard metrics (**S**): kill participation,
  takedowns/min, damage/min, damage share, deaths/min, CS/min, gold/min,
  vision/min. Typed and Riot games then score alike, and every game fills
  every input.
- **Peers:** every player with 3+ championship games at that position
  this season, whatever their own league position (so role Notas have
  peers too), self included; `q` = how many.
- **Per metric:** `s` = the player's championship score on the axis scale.
  Floor `F = (q·F_obs + 4·45) / (q + 4)`, `F_obs` = the lowest `s` among
  the peers: while few qualify the floor leans toward 45, so one outlier
  cannot stretch everyone upward. Metric points
  `o = 55 + 44 · clamp((s − F) / (99 − F), 0, 1)`: the league's lowest at
  the position reads 55, and only excellence (`s` = 99) reads 99.
- **Axis points:** the weighted mean of its metrics' `o` (weights as in
  the axes table). **Nota:** `round(Σ W[position][axis] · axis / Σ W)`:

| Axis | Top | Jungle | Mid | Bot | Support |
|---|---|---|---|---|---|
| fighting | 20 | 30 | 20 | 15 | 30 |
| damage | 25 | 15 | 30 | 30 | 10 |
| survival | 20 | 20 | 20 | 20 | 25 |
| farming (CS) | 15 | 10 | 10 | 20 | 0 |
| gold | 10 | 5 | 10 | 10 | 0 |
| vision | 10 | 20 | 10 | 5 | 35 |
| early game, precision, evasion | 0 | 0 | 0 | 0 | 0 |

- **Status:** `no_games` (no championship game this season), `few_games`
  (1–2 at the league position), `few_peers` (fewer than 3 peers there),
  `provisional` (3–5 games: the value with a "provisional" tag), `ok` (6+
  games). Only `provisional` and `ok` carry a value; the others show the
  muted "–".
- **Worked example** (mid, CS/min, games of typical length): 4 games
  averaging 7.8; 24 mid lines this season averaging 7.0, so μ = (24·7.0 +
  10·6.93) / 34 = 6.98; k = 4.2 gives r = 0.49, x̃ = 7.38 and s = 70 (mid
  knots 6.93 → 60, 7.8 → 80). The six mid peers' lowest s is 48, so F =
  (6·48 + 4·45) / 10 = 46.8 and o = 55 + 44 · 23.2 / 52.2 = 74.6.
- Simulated on reference data (6 players per position, 2–12 games each):
  the weakest reads about 56–58, the middle 64–71, the best 73–82 — "um 55
  e outros de 70 e poucos". Rank agreement with the full-data truth is
  only 0.4 at 3 games and 0.7 at 15, hence "provisional".

### Per-axis summary (for the user's review)

Farming was recalibrated per role by the user (2026-12-05): the knots and the game-length adjustment in docs/league_rules.md (Player cards) override the CS/min anchors anywhere below.

Min games: ranked 15 known games per metric (`small` below 30);
championship 3 games per axis (`small` below 6). Prior: ranked, the
position's typical value (score 60); championship, the league's mean at
the position. Tooltips: one line per axis below, plus one line per view —
ranked: "Median of your N ranked games at {position}; with few games it
leans toward 60. Compared with fixed references, not with league
players."; championship: "Average of your N championship games at
{position}; with few games it leans toward the league's average there."
Locale files hold the pt-BR and en wording.

| Axis | Kind | Metrics | 99 at | Floor (30) | Tooltip line |
|---|---|---|---|---|---|
| Fighting | league-referenced | kill participation, takedowns/min | pro-average kill participation (51/72/65/65/74%) | league reference p10 | How much you take part in your team's kills. 99 = pro-level kill participation. |
| Damage | standard | **damage/min**, damage share | 980/930/1040/1090/540 per min; share 26/24/27/30/15% | 455/365/485/475/190 per min | Damage to champions per minute and your share of the team's. Fixed scale: 60 = typical, 99 = top of solo queue. |
| Survival | standard | **deaths/min** ↓, share of the game spent dead ↓ | 0.13/0.13/0.13/0.14/0.15 deaths/min | 0.36/0.34/0.36/0.37/0.37 deaths/min | How rarely you die and how little of the game you spend dead. Fixed scale. |
| Farming | standard | **CS/min**, game-length adjusted (support: mid/top knots, low by nature) | bot 10.0, mid/top 9.2, jungle 8.2 (95 at 9.5 / 8.8 / 7.5) | 25 at 5.8 / 5.2 / 4.8 | Minions and monsters per minute, adjusted for game length, on your role's scale (a jungler at 7.5 equals a bot at 9.5). Support: does not apply. |
| Gold | standard | **gold/min** | 460/505/470/535/350 per min | 325/360/340/375/260 per min | Gold earned per minute. Fixed scale: 99 = top of solo queue. |
| Vision | standard | **vision/min**, control wards/min, wards killed/min | pro average: 1.35/1.8/1.35/1.35/4.2 vision/min | 0.47/0.51/0.39/0.36/1.65 | Vision score per minute, control wards placed and wards cleared. Fixed scale: 99 = pro-level vision. |
| Early game | league-referenced | CS at 10, max CS lead, laning lead | pro-average CS at 10 (91/78/96/91); leads derived | league reference p10 | CS at 10 minutes, your biggest CS lead over your lane opponent, and how often you leave lane ahead. |
| Precision | league-referenced | skillshots hit/min (games with a hit only) | derived (≈ 1.33/1.34/2.16/2.88/1.58) | league reference p10 | Skillshots that hit enemy champions, per minute. Only hits count, never abilities cast; depends on your champions. |
| Evasion | league-referenced | skillshots dodged/min, quick dodges/min | derived (≈ 1.2/1.4/1.5/1.7/1.7 dodged/min) | league reference p10 | Enemy skillshots you dodged per minute, close calls included. |
| **Nota Rakuzan** | league players at the position | the **S** metrics, position weights | excellence (s = 99) | the league's lowest at the position = 55 | Rakuzan League games only: your averages at your position, weighed against the league's players there. 55 = the lowest level at the position, 99 = excellence. Not a Riot ranking or MMR. Provisional until 6 games. |

Values are top/jungle/mid/bot/support. Bold metrics are headlines.

### Anchors per metric (benchmark 2026.1)

Standard metrics (S): every knot fixed by hand. League-referenced (L):
`floor` and `typical` are the 2026.1 reference and move at a
regeneration; `excellence` as listed (≈ = derived, final value from the
generator). `k` as generated for 2026.1, rounded; `benchmarks.json` holds
the exact values.

| Metric | Kind | floor → 30 | typical → 60 | excellence → 99 | k | 99 source |
|---|---|---|---|---|---|---|
| kill participation | L | .17/.32/.24/.30/.38 | .34/.50/.43/.49/.55 | .51/.72/.65/.65/.74 | 8 | pro average |
| takedowns/min | L | .15/.26/.20/.23/.28 | .37/.53/.46/.53/.61 | ≈ .52/.71/.63/.71/.80 | 8 | derived |
| damage/min | S | 455/365/485/475/190 | 785/685/840/865/350 | 980/930/1040/1090/540 | 8 | top of solo queue |
| damage share | S | 14/12/15/15/5.6% | 21.5/18.6/22.8/23.5/9.8% | 26/24/27/30/15% | 6.3 | top of solo queue; bot: pro average |
| deaths/min ↓ | S | .36/.34/.36/.37/.37 | .21/.21/.22/.23/.22 | .13/.13/.13/.14/.15 | 5.6 | top of solo queue |
| dead share ↓ | S | 19/18/19/17/15% | 11.7/10.4/11.4/10.6/8.9% | 6.5/6.0/6.5/6.5/5.5% | 5.9 | top of solo queue |
| CS/min (game-length scaled) | S | 5.46/5.0/5.46/6.08/– | 6.93/6.13/6.93/7.63/– | 9.2/8.2/9.2/10.0/– (+ 1, 25, 50, 80, 95: The axis scale) | 4.2 | the user's per-role table |
| gold/min | S | 325/360/340/375/260 | 410/450/425/480/315 | 460/505/470/535/350 | 8 | BR mean × top-of-solo-queue ratio (1.10) |
| vision/min | S | .47/.51/.39/.36/1.65 | .76/.87/.69/.62/2.56 | 1.35/1.8/1.35/1.35/4.2 | 2 | pro average |
| control wards/min (mean) | S | 0/0/0/0/.03 | .018/.055/.031/.024/.162 | .15/.29/.18/.15/.57 | 2 | pro average |
| wards killed/min | S | 0/0/0/0/.09 | .036/.113/.046/.068/.231 | .18/.39/.24/.35/.48 | 6.7 | pro average |
| CS at 10 | L | 51/54/57/48/– | 70/67.5/74/63/– | 91/78/96/91/– | 7.3 | pro average |
| max CS lead | L | 1/4/2/1/1 | 21/19/20/20/6 | ≈ 42/40/39/38/14 | 8 | derived |
| laning lead (share of games, mean) | L | 0 | .19/.11/.12/.12/.09 | ≈ .49/.41/.42/.42/.21 | 8 | derived |
| skillshots hit/min (games with a hit) | L | .22/.28/.29/.44/.43 | .74/.74/1.2/1.18/.90 | ≈ 1.33/1.34/2.16/2.88/1.58 | 5.3 | derived |
| skillshots dodged/min | L | .12/.21/.22/.31/.28 | .61/.75/.82/.89/.88 | ≈ 1.24/1.38/1.45/1.72/1.70 | 8 | derived |
| quick dodges/min (mean) | L | 0 | .069/.078/.067/.087/.089 | ≈ .135/.152/.122/.178/.176 | 8 | derived |

The research's own 99 for max CS lead (50/30/45/30/20) failed the
fairness check — easy for jungle and bot, hard elsewhere — so the uniform
rule sets it.

### Benchmarks file and generator

- `internal/cards/benchmarks.json`: generated, committed, embedded with
  `go:embed` like `champions.json`. The card reads it and never computes
  an anchor at runtime.
- `go run ./tools/benchmarks -db <copy> -anchors tools/benchmarks/anchors.json -out internal/cards/benchmarks.json [-since 2026-01-01] [-version 2026.1]`:
  - `-db` is a `server backup` (or `VACUUM INTO`) copy, opened read-only;
    never the live file. No environment variable is read.
  - Population: queue 420 games since `-since`, the remake rule,
    `timePlayed > 0`, a `teamPosition`, every league PUUID
    (`players.puuid`) excluded.
  - Per-game values come from the same Go derivation as `card_games`
    (exported from `internal/cards`); the formulas are never written twice.
  - Per (metric, position) it writes `n`, `p01`, `p10`, `p50`, `mean`,
    `p90`, `p99`, `sd` (winsorized) and the knots; per metric `k`; and
    `details`, the reference value per detail stat and position (see
    [Details](#details-mais-detalhes)). Quantiles interpolate linearly.
  - Standard metrics' knots are copied from `anchors.json`; given as
    knots alone (CS/min), `floor` and `typical` are read off them at 30
    and 60. A league-referenced metric's `floor` and `typical` come from
    the population; its `excellence` from `anchors.json` when present,
    else derived. Precision's population is its games with a hit.
  - For a metric marked `lengthCurve` (CS/min), per scored position the
    `length` curve: the reference's median game length and, per 5-minute
    bucket of game length with 100+ games, the median value at the
    bucket's midpoint ([Game length](#the-axis-scale)). The quantiles stay
    those of the values as played.
  - It refuses fewer than 1,000 rows at a position, keeps a generated knot
    whose move is under 3% of |excellence − typical| (data growth alone
    never churns the file), and writes sorted keys with 4 significant
    digits so the diff reads.
  - Report (stdout): the anchor diff, every league player's ranked axes
    with the old and the new file, and a fairness check — the reference's
    top-10% player per position, flagged when positions differ by more
    than 2×.
- `tools/benchmarks/anchors.json`, hand-set: per metric its `kind`, a
  `source` note and `lengthCurve` (CS/min); per position `floor`,
  `typical` and `excellence` for standard metrics (CS/min: the user's
  `knots` alone, 1 to 99), `excellence` only for curated
  league-referenced ones.
- Shape (values illustrative):

```json
{"version": "2026.1", "generatedAt": "2026-12-05",
 "reference": {"queue": 420, "from": "2026-01-11", "to": "2026-12-04",
               "games": 2232, "playerGames": 19997, "patches": "16.1-16.23"},
 "metrics": {
   "cs_per_min": {"k": 4.18, "positions": {
     "mid": {"n": 4158, "p01": 4.177, "p10": 5.516, "p50": 7.107, "mean": 7.114, "p90": 8.713, "p99": 10.11, "sd": 1.234,
             "length": {"typicalMinutes": 28.78, "points": [[17.5, 7.468], [22.5, 7.385], [27.5, 7.191], [32.5, 6.978], [37.5, 6.704], [42.5, 6.778]]},
             "floor": 5.46, "typical": 6.933, "excellence": 9.2,
             "knots": [[2.6, 1], [5.2, 25], [6.5, 50], [7.8, 80], [8.8, 95]]}}}},
 "details": {"soloKills": {"mid": 2.25}}}
```

- Rules stay in Go, next to `metrics`: axis membership, direction, agg,
  weights inside an axis, the Nota Rakuzan weights, the **S** flag.
- A table-driven Go test checks the embedded file: every scored (metric,
  position) has its knots (support CS and CS at 10 exempt); `floor` <
  `typical` < `excellence` in the metric's direction and the knots are
  monotonic; `k` within [2, 8]; `p01` ≤ `p50` ≤ `p99`; a version; standard
  knots equal `anchors.json`; only CS/min has a `length` curve, rising in
  minutes and above 0.
- **When:** between seasons, before round 1 — never between round 1 and
  the final — and once the Production key brings more linked players. A
  regeneration commit carries the report. The card echoes the version
  (`axes.benchmark`).

### Championship games

Data side; the rules and the admin API are in
[Championship games](league_rules.md#championship-games).

- **Now:** an admin types each game's scoreboard (our key cannot see
  custom games: [Not available](#not-available)). **Later** (Tournament API,
  Production key): an admin attaches the match ID of a tournament-code
  game, or the code's callback / `tournament-v5` games-by-code fills it,
  with a poll of each recent code's games catching missed callbacks
  ([How a code gets its game](#how-a-code-gets-its-game)).
- **Attach flow** (`internal/ingest`, the shared Riot client, bounded at
  12 s like Refresh):
  1. Parse `BR1_<digits>` (prefix in any case) or bare digits with
     `strings.CutPrefix` and `strconv.ParseUint` — no regex.
  2. Fetch the detail. A 404 is `match_not_found` — also what a plain
     custom game answers.
  3. Refuse anything but queue 0 on map 11 (`match_not_custom`) and a
     remake or unfinished game (`match_incomplete`).
  4. Map each of the 10 PUUIDs to an approved roster player (substitutes
     included) of the series' two teams, five per side; else
     `roster_mismatch`. Position: `teamPosition`, else the roster lane.
  5. In one transaction: `riot_matches` (queue 0) and `player_matches`
     (queue 0) for each participant, so `cards.Sync` derives their
     `card_games` rows with no new code; the `series_games` row (match ID,
     blue side, winner, `gameDuration`); ten `series_game_players` lines
     with the scoreboard columns copied from the detail (cs = lane +
     jungle CS, gold = `goldEarned`, damage =
     `totalDamageDealtToChampions`, vision = `visionScore`; kill
     participation and damage share from `c.`, else from the team
     totals) and the `puuid`.
  6. Fetch the timeline ([Timelines](#timelines)), best effort; the next
     run retries.
- An attached game replaces a typed scoreboard of the same number, and the
  other way round. Ranked queries already filter queues 420/440, so queue
  0 rows never reach the ranked view.
- A typed scoreboard's kill participation and damage share are computed
  from its ten lines; NULL when the team total is 0.
- **Migration `0011_series_games.sql`:**

```sql
-- Championship games and who played them, for the player card's
-- championship view and the Nota Rakuzan (docs/riot_data.md, "Card
-- scoring v2"). A game never changes the series result
-- (docs/league_rules.md, Results). match_id NULL: a scoreboard an admin
-- typed; set: an attached Riot match (a tournament-code game; our key
-- cannot see plain custom games). Who entered it: the audit log.
CREATE TABLE IF NOT EXISTS series_games (
    id             INTEGER PRIMARY KEY,
    series_id      INTEGER NOT NULL REFERENCES series (id) ON DELETE CASCADE,
    number         INTEGER NOT NULL CHECK (number BETWEEN 1 AND 5),
    match_id       TEXT UNIQUE,
    blue_team_id   INTEGER NOT NULL REFERENCES teams (id),
    winner_team_id INTEGER NOT NULL REFERENCES teams (id),
    duration       INTEGER NOT NULL CHECK (duration BETWEEN 600 AND 5400), -- seconds
    played_at      TEXT NOT NULL,                                            -- RFC 3339 UTC
    UNIQUE (series_id, number)
);

-- One line per player and game; both sources fill the scoreboard columns.
-- kill_participation and damage_share are fractions (0-1) of the team's
-- totals, NULL when the team total is 0. puuid: the account that played
-- an attached Riot game (joins card_games); NULL in a typed scoreboard.
CREATE TABLE IF NOT EXISTS series_game_players (
    game_id            INTEGER NOT NULL REFERENCES series_games (id) ON DELETE CASCADE,
    player_id          INTEGER NOT NULL REFERENCES players (id),
    team_id            INTEGER NOT NULL REFERENCES teams (id),
    position           TEXT NOT NULL CHECK (position IN ('top', 'jungle', 'mid', 'bot', 'support')),
    champion_id        INTEGER NOT NULL,
    puuid              TEXT,
    kills              INTEGER NOT NULL CHECK (kills >= 0),
    deaths             INTEGER NOT NULL CHECK (deaths >= 0),
    assists            INTEGER NOT NULL CHECK (assists >= 0),
    cs                 INTEGER NOT NULL CHECK (cs >= 0),
    gold               INTEGER NOT NULL CHECK (gold >= 0),
    damage             INTEGER NOT NULL CHECK (damage >= 0), -- to champions
    vision_score       INTEGER NOT NULL CHECK (vision_score >= 0),
    kill_participation REAL,
    damage_share       REAL,
    PRIMARY KEY (game_id, player_id),
    UNIQUE (game_id, team_id, position)
);

CREATE INDEX IF NOT EXISTS series_game_players_player ON series_game_players (player_id);
```

- The `players` foreign key already blocks deleting a player who has a
  line (Panels: "delete the player when nothing refers to them"); a test
  covers that case. MVP candidates can later come
  from these lines ([MVP](league_rules.md#mvp); a follow-up).

### Details ("Mais detalhes")

The card's details panel: every metric we collect, in the groups the user
listed, in both views. Endpoint: `GET /api/players/{id}/details`
([players.md](players.md#api)).

- **Views:** `ranked` = the ranked view's axes games; `league` = the
  championship games at the league position (a typed game fills only
  the **S** stats).
- **Aggregates:** `typ` — the median on `ranked`, the mean on `league`
  (per-minute: total over total minutes); `mean` — sparse counts whose
  per-game median is 0 for most players; `rate` — % of games, for 0/1
  flags; `total` — the sum over the games, with the per-game rate, for rare
  events, which are never axis inputs; `ratio` — a ratio of totals.
- **Units:** `count`, `perMin`, `percent` (0–100, one decimal), `seconds`,
  `ratio`.
- **Reference** beside each value: on `ranked`, the lobby's typical value
  at the position (`benchmarks.json` `details`: the p50 for `typ`, the mean
  for `mean`, `rate` and per-game `total`); on `league`, the league's mean
  at the position this season, when 3+ players have games there; none for
  casts and timeline values.
- Each stat carries its own `games` (games where it is known). A stat with
  no game, or a group with no stat, is hidden. Low values render
  neutrally; nothing ranks league players.

Catalog (key — formula, agg; **A** = also a radar input, **S** = on the
typed scoreboard):

- **combat** ⚔️ — `kills`, `deaths`, `assists` per game, typ **S**;
  `kda` — (ΣK + ΣA) / max(ΣD, 1), ratio **S**; `killParticipation` **A S**;
  `takedownsPerMin` **A S**; `doubleKills`, `tripleKills`, `quadraKills`,
  `pentaKills` — total; `firstBlood` — `firstBloodKill ||
  firstBloodAssist`, rate; `soloKills` — `c.soloKills`, mean (shown, never
  scored: solo kills fall as rank rises); `outnumberedKills` —
  `c.outnumberedKills`, mean; `pickKillsWithAlly` — `c.pickKillWithAlly`,
  typ; `immobilizeAndKill` — `c.immobilizeAndKillWithAlly`, typ;
  `killsNearEnemyTurret` — `c.killsNearEnemyTurret`, mean;
  `killsUnderOwnTurret` — `c.killsUnderOwnTurret`, mean; `aces` —
  `c.fullTeamTakedown`, total; `perfectGames` — `c.perfectGame`, total;
  `ccPerMin` — `timeCCingOthers / min` (seconds), typ;
  `immobilizationsPerMin` — `c.enemyChampionImmobilizations / min`, typ;
  `skillshotsHitPerMin` **A**; `earlySkillshotsHit` —
  `c.landSkillShotsEarlyGame`, typ; `skillshotsDodgedPerMin` **A**;
  `quickDodgesPerMin` **A**; `castsQ`, `castsW`, `castsE`, `castsR` —
  `spell1Casts`…`spell4Casts` / min, typ, no reference; `summonerCasts` —
  `summoner1Casts + summoner2Casts` per game, typ.
- **damage** 💥 — `damage` per game, typ **S**; `damagePerMin` **A S**;
  `damageShare` **A S**; `physicalShare`, `magicShare`, `trueShare` —
  Σ`physical|magic|trueDamageDealtToChampions` /
  Σ`totalDamageDealtToChampions`, ratio; `buildingDamagePerMin` —
  `damageDealtToBuildings / min`, typ; `epicMonsterDamagePerMin` —
  `damageDealtToEpicMonsters / min` (dragons, baron), typ.
- **survival** 🛡️ — `deathsPerMin` **A S**; `deadShare` **A**;
  `damageTakenPerMin` — `totalDamageTaken / min`, typ; `mitigatedPerMin` —
  `damageSelfMitigated / min`, typ; `damageTakenShare` —
  `c.damageTakenOnTeamPercentage`, typ (a style: a tank and a carry who
  gets caught both score high, so never scored); `healPerMin` —
  `totalHeal / min`, typ; `timeDead` — `totalTimeSpentDead` per game
  (seconds), typ; `longestAlive` — `longestTimeSpentLiving` (seconds), typ;
  `lowHpSurvivals` — `c.survivedSingleDigitHpCount`, total; `ccSurvivals` —
  `c.survivedThreeImmobilizesInFight`, total; `bigHitSurvivals` —
  `c.tookLargeDamageSurvived`, total.
- **team** 🤝 — `allyHealPerMin` — `totalHealsOnTeammates / min`, typ;
  `allyShieldPerMin` — `totalDamageShieldedOnTeammates / min`, typ;
  `saves` — `c.saveAllyFromDeath`, total; `supportQuest` —
  `c.completeSupportQuestInTime`, rate over support games only.
- **farm** 💰 — `csPerMin` **A S**; `laneCsPerMin` —
  `totalMinionsKilled / min`, typ; `jungleCsPerMin` —
  `neutralMinionsKilled / min`, typ; `gold` per game, typ **S**;
  `goldPerMin` **A S**; `bountyGold` — `c.bountyGold`, mean;
  `enemyJungleCs` — `totalEnemyJungleMinionsKilled`, typ; `buffsStolen` —
  `c.buffsStolen`, total; `scuttles` — `c.scuttleCrabKills`, typ. Fast
  wave clear (`c.twentyMinionsIn3SecondsCount`) is 0 in every stored game,
  so it is not shown.
- **vision** 👁️ — `visionScore` per game, typ **S**; `visionPerMin`
  **A S**; `wardsPlacedPerMin` — `wardsPlaced / min`, typ;
  `controlWardsBought` — `visionWardsBoughtInGame`, mean;
  `controlWardsPlaced` — `detectorWardsPlaced` per game, mean;
  `wardsKilledPerMin` **A**; `visionVsLaneOpponent` —
  `c.visionScoreAdvantageLaneOpponent`, typ (relative; can be negative).
- **objectives** 🏰 — `turretTakedowns`, typ; `plates` —
  `c.turretPlatesTaken`, typ; `firstTower` — `firstTowerKill ||
  firstTowerAssist`, rate; `inhibitorTakedowns`, mean; `nexusTakedowns`,
  total; `dragonTakedowns` — `c.dragonTakedowns`, typ; `dragonSoul` — games
  where the team's `objectives.dragon.kills − c.teamElderDragonKills ≥ 4`
  (an approximation), rate; `elders` — `c.teamElderDragonKills`, total;
  `baronTakedowns` — `c.baronTakedowns`, mean; `heraldTakedowns` —
  `c.riftHeraldTakedowns`, mean; `voidgrubs` — `c.voidMonsterKill`, typ;
  `turretShare` — `turretTakedowns / the team's objectives.tower.kills`,
  mean; `epicShare` — `(c.dragonTakedowns + c.baronTakedowns +
  c.riftHeraldTakedowns) / the team's dragon + baron + riftHerald kills`,
  mean; `steals` — `objectivesStolen + objectivesStolenAssists`, total.
  The two shares are NULL when the team total is 0.
- **end of game** (per game only, never aggregated into a card number;
  docs/players.md, Stats views — item 4) — `laneGoldDiff` — `goldEarned`
  minus the lane opponent's (the other team's participant at the same
  `teamPosition`), unknown when either side's gold is missing;
  `teamGoldDiff` — the team's `goldEarned` total minus the other team's,
  unknown when any participant's is missing. The one place another
  participant's number reaches a row, as a difference.
- **early** ⏱️ — `csAt10` **A**; `maxCsLead` **A**; `aheadAfterLaning` —
  `c.laningPhaseGoldExpAdvantage`, rate **A**; `maxLevelLead` —
  `c.maxLevelLeadLaneOpponent`, typ; `aheadEarlyLaning` —
  `c.earlyLaningPhaseGoldExpAdvantage`, rate; `earlyTakedowns` —
  takedowns before 10:00 from the timeline, mean; `levelOneTakedowns` —
  `c.takedownsBeforeJungleMinionSpawn`, total; `gankKills` —
  `c.killsOnLanersEarlyJungleAsJungler` (jungle games), mean; `roamKills` —
  `c.killsOnOtherLanesEarlyJungleAsLaner` (lane games), mean.
  `c.takedownsFirstXMinutes` is not shown: its X is undocumented.
- **timeline** 📍 — gold at 5/10/15/20/25/30, lane differences at 10 and
  15, and the kill / death / assist map ([Timelines](#timelines)).

Per-game details also keep **`opponentChampionId`** (detailsVersion 3):
the lane opponent's champion — the other team's participant at the same
`teamPosition` — for the ranked matchups (docs/players.md, Stats views —
item 12). It is the one other thing of another participant a row keeps,
and only the champion: never the opponent's name or account.

### Timelines

- **Which games:** every attached championship game, and each linked
  league player's latest 10 usable ranked games (solo and flex together,
  newest first), championship games first. A game shared by league
  players is fetched once; a fetched timeline is never fetched again (a
  404 is recorded as "no timeline"); a game that leaves the latest 10
  keeps its row. Attaching a championship game fetches its timeline at
  once, best effort.
- **Cost:** 1 request per game. Backfill ≈ 10 per linked player — 80
  today (8 linked), ~350 with ~35, about 8 minutes at the background
  share of 90 requests per 2 minutes. Then about 1 per new ranked game, and
  1 per attached championship game. A pass after the detail pass; an error
  is skipped and retried next run, like a detail. One timeline took
  0.6–1.4 s to fetch (2026-12-05). Without a key
  (production today) there is no timeline, and every timeline field is
  null.
- **Extracted** per (match, league participant), the raw JSON never kept
  (0.4–0.9 KB a row on four real games, 2026-12-05):
  - **Gold at 5/10/15/20/25/30:**
    `info.frames[m].participantFrames["<participantId>"].totalGold`.
    `frames[i]` is minute i for i below the last frame (the game's end);
    a game shorter than m minutes has no value at m.
  - **Lane differences at 10 and 15:** gold (`totalGold`), CS
    (`minionsKilled + jungleMinionsKilled`), XP (`xp`) and `level`, the
    player minus the lane opponent — the participant on the other team
    with the same `teamPosition` (match detail; join on `participantId`).
    Null without an opponent or that frame. Checked on BR1_3310192592: at
    10, gold −534, CS +2, XP −86; and on BR1_3310467587 at 15: +1174
    gold, −20 CS, −38 XP ([What the timeline adds](#what-the-timeline-adds)).
  - **Early takedowns:** `CHAMPION_KILL` events with `timestamp < 600000`
    where the player is the killer or an assister.
  - **Map points:** each `CHAMPION_KILL` `position` with its minute — a
    kill when `killerId` is the player, a death when `victimId` is, an
    assist when `assistingParticipantIds` holds them. Normalized to 0–1 in
    image space (origin top-left, the minimap's orientation):
    `x' = (x + 120) / 14990`, `y' = 1 − (y + 120) / 15100` — Summoner's
    Rift bounds (−120, −120)–(14870, 14980) from Riot's older docs.
    Checked on 2026-12-05 against Data Dragon 16.23.1 `img/map/map11.png`
    (512 × 512): the Baron and dragon pits, both fountains and every turret
    of a real game land in place. The minute is `timestamp / 60000`,
    rounded down.
- **Migration `0012_card_details.sql`** stores these rows and the
  per-game detail stats, each keyed (puuid, match_id), in `internal/stats`:
  - `card_game_details (puuid, match_id, version, stats)`: a JSON object,
    stat key → value, a missing key unknown; one row per usable
    `card_games` row, derived by `stats.Sync` — the collection's pass right
    after `cards.Sync`, and a details or games request for its own player
    for up to 2 s, newest games first, so the game list's games are
    derived first. Measured 2026-12-05: 3,145 rows in 2.7–3.5 s on 12 threads;
    one player's 575 games in 0.5 s. Bumping `detailsVersion` derives every
    row again.
  - `card_timelines (puuid, match_id, version, data)`: the extracted JSON,
    NULL when Riot has no timeline for the match. Bumping
    `timelineVersion` fetches the timelines still in scope again (the raw
    JSON is gone).
  - JSON rather than one column per stat, so a new detail stat needs no
    migration; radar inputs (and early skillshots hit) stay `card_games`
    columns.

### Per-game rows

`GET /api/players/{id}/games` ([players.md](players.md#api)) lists a
player's games in one row shape for ranked and championship games — the
player page's game list, and later the stats hub's "latest 10 ranked
games" and championship games. Rows come from `card_games`, the timeline
rows and `series_game_players`; they never carry a Riot ID or another
participant's data.

### Decisions

Options considered → choice. Two proposals were weighed point by point
(statistical robustness; how the numbers feel); where they differed the
better one won and the other's best part was grafted.

1. **Ranked statistic:** mean / median → median (the user); the mean for
   metrics whose per-game median is 0 for most players (control wards,
   laning lead, quick dodges).
2. **Championship statistic:** plain mean / time-weighted and winsorized
   → per-minute metrics as total over total minutes, every value
   winsorized to the reference [p01, p99] widened to the scale's knots: a
   short game weighs less, one stomp cannot carry the mean, and the
   excellence anchor stays reachable (a plain [p01, p99] capped a support
   at 4.2 vision/min, its excellence, at 93).
3. **Scale map:** percentile of the median among per-game values
   (everyone near 50) / 0 at p10 and 99 at excellence (real players got
   0, 14, 18) / 50 at typical, linear to 99 (a weak player reads in the
   20s) / floor 30, typical 60, excellence 99 → the last: on real data
   45–90 with standouts at 80–99 and no zeros; a weak league player is not
   a 20.
4. **Excellence per view:** separate ranked and championship 99s / one
   → one: the user's CS/min rule is the same in both views, the overlay
   compares like with like, and 99 has one meaning. Organised play
   scoring higher on the championship radar is real, not an artefact.
5. **Excellence sources:** pro average for organisation metrics, top of
   solo queue for tempo metrics (pro games are slower and less bloody than
   amateur ones), the user's anchors for CS/min, the uniform derived rule
   elsewhere. Max CS lead: the research's 50/30/45/30/20 / the rule →
   the rule (the research values failed the fairness check).
6. **"The league's distribution":** the league players' own values (8
   linked accounts, ~6 per position; a few championship games each) / the
   anonymous participants of the league players' ranked games → the
   latter. The binding text says "the distribution of the championship's
   players", but the user also ruled that neither radar is based on the
   league's players ("o gráfico do eixo de ranked não é baseado com os
   players do camp, e o eixo do camp também"); the lobbies the league plays
   in carry the league's level without comparing league players, and hold
   ~20,000 player-games instead of a handful. The league's own players
   enter only the Nota Rakuzan and the championship prior. To review with
   the user.
7. **Standard vs league-referenced:** per metric / per axis → per axis.
   Standard: damage, survival, farming, gold, vision (the user's list: CS, gold,
   damage and vision per minute, deaths), all knots fixed by hand. The
   rest: low knots from the reference, regenerated.
8. **Shrinkage strength:** a fixed k ≈ 5 (the user's example) / measured
   k of 2–30 / measured, clamped to [2, 8] → clamped: grounded in our
   data, yet 15 championship games stay mostly the player's own, and a 99
   takes several excellent games.
9. **Ranked prior:** 50 / the position's typical value → typical (60).
10. **Championship prior:** the reference typical / the raw league mean /
    the league mean pulled toward typical (k₀ = 10) → the last: a thin
    position is never its own prior, and the league still sets it once
    games add up.
11. **Overall anchoring:** on a composite (stabler, 50–78) / per metric
    (the user's "pra cada métrica olhar o melhor e pior"; 56–80, lower
    error) → per metric.
12. **Overall floor:** the raw lowest at the position / pooled across
    positions / per position, shrunk toward 45 while few peers qualify →
    the last: "same position" as the user said, without the one-outlier
    risk the pooling solved.
13. **Overall's low point:** 50 / 55 → 55 (the user's number).
14. **Overall inputs:** every metric with a coverage rule / the scoreboard
    metrics → the scoreboard metrics: this season's games are typed, so
    typed and Riot games score alike and no coverage rule is needed.
15. **Overall weights:** a 7-axis table with Objectives / the 5 scoreboard
    axes → the 5-axis table; early game has no scoreboard data.
16. **Overall thresholds:** from 2 games / from 3, provisional below 6 →
    3 and 6, plus 3 peers at the position.
17. **Label:** "Nota do campeonato" / "Overall Rakuzan" / "Nota Rakuzan"
    → "Nota Rakuzan" ("Rakuzan rating"), with the not-Riot caption.
18. **Evasion:** keep / drop / swap for Objectives (more signal) → keep
    (the user's axis list), weight 0 in the overall; Objectives metrics in
    details; the swap is the user's call.
19. **Precision inputs:** hits per minute plus early hits / hits per
    minute only → hits per minute only (the user: hits per minute, never
    casts). Games without a hit: a 40%-of-games gate / left out → left
    out, every game with a hit counting however few (the user,
    2026-12-05: the champion had no skillshot to land).
20. **Radar:** overlay (design manual) / a toggle → the overlay, now that
    both series share one scale; a null axis is a gap, never 0. The toggle
    is the fallback if testers read gaps as zeros.
21. **Ranked axes when the card position lacks 15 games:** all games with
    the card position's anchors (v1) / the lane with the most games → the
    lane with the most games, when it has 15.
22. **Flex references:** separate / solo/duo → solo/duo, stated in the
    tooltip.
23. **Small sample:** ranked below 30 games, championship below 6.
24. **Highlights:** axis highlights from both views at 80+, tagged with
    the view; championship ones only on an axis that is not small.
25. **Championship game source:** detection from players' match lists
    (impossible) / an admin attaching a match ID (tournament-code games
    only) / a desktop importer or replay files (rejected: unsupported, and
    stats left replay files in 13.20) / a typed scoreboard → the typed
    scoreboard now, match attach once tournament codes exist. Revisited
    2026-12-06 (no production key this championship): a **game file**
    exported from the client's own match history by a one-file script
    (`web/public/ferramentas/exportar-partidas.txt`), uploaded per game and mapped to the rosters
    (league_rules.md, Game files) — permanent, the fallback beside the
    Tournament API.
26. **Who types it:** an admin / a president, confirmed by the other →
    an admin; presidents are a follow-up.
27. **Attach mapping:** 3+ players per side / all ten → all ten: the league
    rules already require approved rosters.
28. **Schema:** a composite key with a `source` column / a surrogate id
    with the scoreboard filled by both sources → the latter, so the overall
    reads one table; who entered a game lives in the audit log.
29. **Detail stats storage:** one column per stat / a JSON row per game →
    JSON (migration 0012).
30. **Timelines:** every stored game (~14 h of backfill) / championship
    games plus each player's latest 10 ranked → the latter.
31. **Map points:** game space / image space → image space, so the UI only
    scales.
32. **Generator:** a Python script / Go under `tools/` → Go, reusing the
    derivation; no environment variable.
33. **Regeneration:** any time / between seasons with a dead band →
    between seasons.
34. **Stats hub:** inside the tavern (the user's idea) / its own route,
    linked from the tavern → its own route: Riot bans betting
    functionality in API products. Flagged for the user.
35. **Consent:** none / one line at join and claim → the line: Riot's
    custom-match opt-in rule.

## Collection

**Collection on approval** (decided 2026-12-05): a player who starts to
count — an approved Riot ID or free agent, a player an admin adds, a Riot
ID an admin edits — gets one background refresh at once
(`accounts.Service.Collect` → `ingest.Refresh`, bounded like the admin's
refresh), so their card shows up before the next periodic run. The
approval itself never waits; a failed refresh is logged and the periodic
run retries. **A refresh that leaves work** (the caps, the deadline) kicks
the collector (`ingest.Kick`): the periodic run starts at once instead of
at its next tick, one run at a time, and fetches the rest at the
background share of the limit — a new account's whole season (hundreds of
matches) lands within the hour, not after it (the user, 2026-12-06: the
MDP accounts approved at 19:13–19:55 showed 25 games "since Nov 8" while
~1,200 details sat in the queue). Meanwhile the player page says the card
is still filling in and how many matches are left (`extras.pending`),
never that the API reaches no further.

**PUUIDs are encrypted per application** (found 2026-12-05): the same
player has a different PUUID under the development key and under the
personal key, and will again under a production key from a new
application. Match ids (`BR1_…`) and Riot IDs stay the same. When
production switched to the personal key, ingest re-linked the eight
players to their new PUUIDs and every stored game stopped matching them;
the cards came back after a one-off re-key (the stored match JSON and
every puuid column moved from the old PUUID to the new one, derived card
rows dropped and derived again). **Rule:** ingest re-keys on its own
(`internal/ingest/rekey.go`), so a key change never empties the cards:

- A PUUID Riot answers 400 for is one encrypted under another key. The
  pass that hits it keeps the PUUID, resolves the player's Riot ID again
  at once, and when Riot answers a different PUUID re-keys the player in
  one transaction: the old PUUID is rewritten inside every stored match
  that names it (every stored detail is scanned, about a second per 3000
  matches, a page at a time outside the transaction: the player can be in
  a teammate's game their own account has no row for yet), and the rows
  of every table with a `puuid` column move to the new one (`UPDATE OR
  IGNORE`, leftovers deleted). The derived card rows move too, instead of
  being dropped: they do not depend on the PUUID's value, a timeline we
  no longer hold would be lost (only the latest 10 ranked games are
  fetched again), and `cards.Sync` skips a database with no new match.
  The pass skips the rest of that player's work; the following passes,
  and the next run, read the new PUUID.
- An account change is never taken for a key change: changing a player's
  Riot ID (the seed, a president's request) drops the stored PUUID first,
  so a plain link follows and the old account's rows stay where they
  were. The re-key only ever resolves the Riot ID the rejected PUUID was
  linked under, which is why it needs no second check. A rejected PUUID
  whose Riot ID no longer resolves (the player renamed) stays on the row
  and is logged every run until the Riot ID is corrected.
- The window between the key switch and the next run (`INGEST_INTERVAL`)
  is open: every player still holds an old-key PUUID, and a free-agent
  registration or a roster request for one of those Riot IDs resolves the
  new PUUID, matches no player (`internal/accounts` matches by PUUID, or
  by Riot ID only for a player without one) and makes a second player row
  holding it. The re-key then finds that holder and refuses ("riot account
  already linked to another player", every run); the admin merges the two
  players by hand. Run `server ingest` right after switching the key to
  close the window. *(proposed)*: match a stale PUUID by Riot ID in
  `internal/accounts` and re-key there instead of overwriting.
- Data copied between machines with different keys needs the same re-key
  ([prod-ops](../.claude/skills/prod-ops/SKILL.md)).

`internal/ingest` collects for the approved players of the current season
([Player registration](league_rules.md#player-registration)). One run makes
six passes, in order: link Riot IDs to PUUIDs ([Identity](#identity)),
snapshot the solo and flex league-v4 entries that changed, page queue 420
and 440 match IDs from `RANKED_SINCE` on, fetch each new detail of a
player in scope once, newest first, derive the card rows (`cards.Sync`,
then the details panel's `stats.Sync`), and fetch the timelines in scope
([Timelines](#timelines)). An admin's refresh of one player is guarded
(the user, 2026-12-06): one at a time (409 `refresh_busy`), a 5-minute
cooldown per player (429 `refresh_cooldown`), and at most 20 matches and
10 timelines per refresh (`complete: false` leaves the rest to the next
run) — so clicks never burn the 100-per-2-minutes budget the collection
run shares. It runs the same
passes; its `stats.Sync` derives that player's rows only.

- `server ingest` makes one run and exits. `server serve` makes one at
  startup and another `INGEST_INTERVAL` after each run ends (`0` turns
  this off); a failed run is logged and the next one retries. Collection
  needs `RIOT_API`, read at startup: after a development key expires, runs
  fail until the key is replaced and the server restarted.
- One collector at a time: a run holds the lock file `DATABASE_PATH` +
  `.ingest-lock`, so `server ingest` fails while serve collects, and a
  serve run due meanwhile fails and waits for the next interval. Each
  process counts only its own requests against the app limits; it honors
  `Retry-After` but does not read `X-App-Rate-Limit-Count`. One exception:
  serve's tournament-code watch, a few requests a minute, runs outside
  the lock ([How a code gets its game](#how-a-code-gets-its-game)).
- A run's requests are background work (`riot.Background`): they use at
  most 90% of each app limit, so the checks a user waits on (claims, free
  agent registrations, an admin's refresh) never queue behind a run.
- A Riot error about one player or match is logged and skipped; the next
  run retries it. A rejected key, a 429 that outlasts the retries or a
  stopped server end the run.
- Linking also checks the account's shard (`region/by-game`): an account
  that does not play on `br1` is logged and not linked. Changing a
  player's Riot ID in the seed unlinks the PUUID, so the next run resolves
  the new account; the same Riot ID in another case keeps the link.
- Backfill: the first run for an account and queue pages back to the
  [horizon](#ranked-2026-history), which takes hours at the app limit
  ([Request cost](#request-cost)), then records it in `match_backfills`.
  Later runs stop at the first page whose oldest ID is stored. An account
  and queue are stored in one transaction once their paging ends, so an
  interrupted paging stores nothing and the next run pages from the top.
- Storage (schema in `internal/db/migrations/0002_riot.sql`):
  `players.puuid`, `rank_snapshots`, `player_matches` (IDs per account) and
  `riot_matches` (the raw detail, gzipped, plus queue, start, duration and
  `remake`). `remake` covers `gameEndedInEarlySurrender` only; apply the
  full [remake rule](#per-game-data-match-v5) to the raw JSON.
- Timelines: each linked player's latest 10 ranked games and every
  attached championship game, extracted into `card_timelines` and never
  kept raw ([Timelines](#timelines)), in the last pass. Championship games
  enter through the admin ([Championship games](#championship-games)).

## Tournament codes

Asked by the user, 2026-12-05 ("já começa a implementar essa parte e deixa
o admin criar uma partida de teste para ele entrar, fazer algo e ver stats
se tá pegando"). Our personal key gets **403 on tournament-v5** and 200 on
**tournament-stub-v5** (checked 2026-12-05): real lobby codes need a
Production key with the Tournament API, which the user applies for. Until
then everything runs against the stub; the switch to the real API is
configuration only. Code: `internal/tournament` (codes, callback, watch,
poll, test games), `internal/riot/tournament.go` (the calls, on the shared
client and rate limits), `internal/api/tournament.go`; tables in
`internal/db/migrations/0016_tournament.sql`.

- **Mode:** `RIOT_TOURNAMENT` = `off` (default; production today) |
  `stub` (development: fake codes, no real lobby) | `real` (once Riot
  grants access). Codes are off without `RIOT_API` too; `serve` logs the
  mode. In `.env.example`.
- **Provider and tournament:** registered on first use, per mode — a
  provider for region `BR` with the callback URL
  `PUBLIC_URL + /api/riot/tournament/callback` (a new `PUBLIC_URL`
  registers a new one), then a tournament per name: the season's
  ("Rakuzan League 2026/27") and one for test games ("Rakuzan League
  tests"). Their ids are stored per mode, so stub ids never serve real
  use.
- **Codes:** one per series game (BO3 up to 3, BO5 up to 5), made on
  demand by an admin in the series editor: `teamSize` 5, `pickType`
  `TOURNAMENT_DRAFT`, `mapType` `SUMMONERS_RIFT`, `spectatorType` `ALL`,
  `enoughPlayers` false, `allowedParticipants` = the PUUIDs of both
  teams' approved roster players, substitutes included (players without a
  linked account come back in `missing`), `metadata` =
  `{"series":id,"game":n}`. Regenerating keeps the old code, marked
  `superseded`; its games still count. A code's lobby can play more than
  one game (a remake's replay, "play again" for the next game): each is
  recorded, and the complete ones fill the series in the order played
  ([How a code gets its game](#how-a-code-gets-its-game)) — so a series
  played in game 1's lobby needs no other code.
- **A PUUID Riot cannot decrypt fails the whole code** (400 "Exception
  decrypting …"): one encrypted under another key ([Identity](#identity))
  — the dev database after a key change, or every account right after the
  switch to a Production key, until the next collection run re-keys the
  players ([Collection](#collection)). The admin sees `accounts_rejected`.

### How a code gets its game

The callback's word is never trusted: its body only names a code. A
lobby can play more than one game, so a code is never done: every game
it played is recorded, and each complete one is a game of its own.

1. **Callback** `POST /api/riot/tournament/callback` (no session, no
   same-origin or JSON check: Riot calls it — [auth.md](auth.md),
   Protecting endpoints): body at most 16 KiB; an unknown code or a body
   it cannot read answers 200 and is logged — the callback is a hint the
   poll covers, and anything but 200 asks Riot to resend it. A stored code — one with an attached game too: its lobby
   may play the next game — gets a **watch** for 20 minutes; a later
   callback restarts it (a remake's replay can end within the first one),
   but one within a minute of the last changes nothing. The handler asks
   Riot nothing.
2. **Watch**, every minute in `real` mode, checks each watched code: Riot's
   match data can lag its callback.
3. **Poll**, in each collection run (`server ingest` and serve's runs),
   checks every code of the last 30 days: it covers a missed callback.
   Watch and Poll take turns within a process.
4. **Check** (1 games-by-code request, 1 detail per new game — again to
   attach one recorded at an earlier check —, 1 timeline per attach):
   tournament-v5 games by code → each `gameId` not
   recorded yet → match `BR1_<gameId>` → its match-v5 detail, which must
   carry `info.tournamentCode` equal to the code (Riot's record, not the
   callback's). The game is recorded on the code (`tournament_code_games`)
   — complete, or not: a remake, an unfinished game or one outside 10–90
   minutes is never attached — with, for a series code's complete game,
   the **detected winner — a suggestion, never the series result**: the
   team of the series' season holding at least three of the winning
   side's accounts on its approved roster. A detail not out yet is asked
   again at the next check.
5. **Series games:** the complete games of all the series' codes, in the
   order played, fill its games: a code's first game takes the code's game
   number, and each game the next number above the one before it — the
   next game played in a lobby ("play again") is the series' next game,
   whichever code its lobby had. Each is attached with the championship
   attach ([Championship games](#championship-games): custom game on the
   Rift, both rosters, a played result with enough games, no more game
   wins than the score) — the scoreboard comes from the match and replaces
   a typed one, `riot_matches` stores it for the cards. A game is attached
   **once**, into an empty game or over a typed scoreboard, **never over
   another match** (the admin's, or an earlier check's): an admin's later
   change stands.
6. A game the championship refuses (the series has no result yet, beyond
   the games played, another roster, a winner the score contradicts…)
   stays recorded on the code, unattached, and every check retries it — a
   game played before its result attaches at the first poll after the
   result — without a request while the series game cannot take it. The
   code's games list shows it; the admin attaches it by match ID
   (`PUT …/games/{n}/match`) to see the exact refusal.
7. **Test games:** the code's newest complete game becomes its test game's
   match; a later game in the lobby replaces it.
8. **Stub mode asks nothing:** the stub plays no game and has no games by
   code (403, 2026-12-05), so a stub code never gets a match. The test
   game's pasted match covers the extraction until the real API.

A Riot error about one code is logged and skipped; a rejected key, the
rate limit or a stopped server end the watch or poll. Their requests are
background work ([Collection](#collection)). Serve's watch runs outside
the collector lock, beside a `server ingest` run too: at most one
games-by-code request per watched code a minute, within the 10% of each
app limit background work leaves.

### Test games

Admin → "Jogo de teste" (off the tab bar until the Tournament API is
approved — the user, 2026-12-06; `/admin?aba=teste` opens it): a game
outside the season that never counts
anywhere — its own tables (`test_games`, `test_game_sides`,
`test_game_lines`), never `riot_matches`, `player_matches`, `card_games` or
`series_games`, so no standing, card, Nota, MVP or tavern reads it.

- **Sides:** a name (1–60 characters) and two sides of up to five, each a
  league player or a Riot ID (`Name#TAG`), nobody twice. A side's Riot ID
  is resolved to an account when a code is made or a match is read (one
  account request each), then kept; one Riot does not know is asked
  again next time.
- **Now — a pasted match:** any finished game on Summoner's Rift — normal,
  ranked, Co-op vs AI —, read exactly as a championship game stores it
  (`ingest.ReadMatch`, then the shares completed from the side's totals):
  champion, K/D/A, CS (lane + jungle), gold, damage to champions, vision
  score, kill participation, damage share; the game's duration, queue and
  winning side. Another map is `match_not_rift`; a remake, an unfinished
  game or one outside 10–90 minutes `match_incomplete` — as a championship
  game. A new match replaces the lines.
- **With the real API — a code:** a lobby as large as the larger side
  (5v5 when no side is named), open to the sides' accounts — anyone with
  the code when none is known; `missing` lists the players without a
  linked account and the Riot IDs Riot does not know. Played, its game
  reaches the test game through the callback, the watch or the poll, as
  above. Until the code has played a game, the test game shows the
  lobby's events (one Riot request per view).
- **Whose lines:** only league players' (by PUUID) and the sides' Riot
  IDs'; everyone else in the match — strangers in a ranked game, bots —
  counts in the side totals (the shares) and is never stored or shown
  ([Riot policy constraints](#riot-policy-constraints)). A line names the
  player, or the Riot ID the admin typed, never a Riot ID read from the
  match. Delete test games once done.
- Listed newest first; deleting one takes its sides, lines and codes.

### Live check (2026-12-05, 11 requests)

On a copy of the dev database, through `internal/tournament` with the key
in `.env`:

- The stub answers fixed fake ids: provider 1, tournament 2 (for both
  tournaments).
- A code without participants: 200,
  `STUB05138-e082e957-5c69-455c-9de8-a31c7d57428a` (the test game's). The
  series code failed: 400 "Exception decrypting …" — the dev database's
  PUUIDs were resolved under another key — hence `accounts_rejected`.
- Lobby events: three fake ones (`PracticeGameCreatedEvent`,
  `ChampSelectStartedEvent`, `GameAllocationStartedEvent`), no `puuid`,
  `timestamp` as Java's `Date.toString()` ("Sat Dec 05 20:31:06 UTC
  2026"); epoch milliseconds are read too.
- Games by code on the stub: 403.

### API

Admin only, same origin, JSON body on writes (an empty one on the code
routes); every write is audited (`tournament.code` on `series:<id>`;
`test_game.create`, `.delete`, `.match`, `.code` on `test_game:<id>`).

| Endpoint | Answer |
|---|---|
| `GET /api/admin/tournament` | `{mode, providerId, tournamentId, testTournamentId, codes: [Code]}`: the current mode's ids (null until registered) and every code of both modes, newest first |
| `POST /api/admin/series/{id}/games/{n}/code` | 201 `{code: Code, missing: [{playerId, nickname, riotId: null, teamId}]}` |
| `GET /api/admin/test-games` | `{testGames: [TestGame]}`, newest first, `lines` null |
| `POST /api/admin/test-games` `{name, sides: [[{playerId} \| {riotId}], […]]}` | 201 `TestGame` |
| `GET /api/admin/test-games/{id}` | `TestGame` with `lines` and, while its code (current mode) has played no game, `lobbyEvents` (null when Riot does not answer within 5 s) |
| `DELETE /api/admin/test-games/{id}` | 204 |
| `PUT /api/admin/test-games/{id}/match` `{matchId}` | 200 `TestGame`; `BR1_<digits>` or the digits, within 12 s |
| `POST /api/admin/test-games/{id}/code` | 201 `{code: Code, missing: [{playerId, nickname, riotId, teamId: null}]}` |
| `POST /api/riot/tournament/callback` | Riot's: 200, also for an unknown code and a body it cannot read (not JSON, over 16 KiB), logged |

- `Code` = `{code, mode, seriesId | null, game | null, testGameId | null,
  createdAt, callbackAt | null, checkedAt | null, games: [CodeGame],
  superseded}`; `CodeGame` = `{matchId, playedAt, complete, winnerTeamId |
  null (a suggestion, never the result), attachedAt | null, game | null
  (the series game holding the match now)}`, oldest first. A complete
  game with `game` null is one the championship refused, or one an admin
  moved since (`attachedAt` set).
- `TestGame` = `{id, name, createdAt, createdBy: {id, name}, sides:
  [[Participant], [Participant]], code: Code | null (the newest), match:
  {matchId, queueId, duration, winner: "blue" | "red", playedAt,
  attachedAt} | null, lines: [Line] | null, lobbyEvents: [{at | null, type,
  playerId | null, nickname | null, riotId | null}] | null}`;
  `Participant` = `{playerId | null, nickname | null, riotId | null,
  linked}`.
- `Line` = `{playerId | null, nickname | null, riotId | null, side: "blue"
  | "red", win, position | null, champion: {id, name}, kills, deaths,
  assists, cs, gold, damage, visionScore, killParticipation | null,
  damageShare | null}`, blue first then by lane, the shares in percent with
  one decimal (as `SeriesGame`).

Errors: 400 `invalid_series_id`, `invalid_game_number`,
`invalid_test_game_id`, `invalid_test_game`, `invalid_body`,
`invalid_match_id`; 404 `series_not_found`, `test_game_not_found`,
`match_not_found`; 409 `tournament_off` (a code while the mode is off or
without `RIOT_API`), `sides_undecided`, `accounts_rejected`,
`match_not_rift`, `match_incomplete`; 429 `slow_down`; 503
`riot_unavailable` (a match without `RIOT_API`, a key Riot rejects —
tournament-v5 with our personal key —, or no answer in time).

### Decisions

Options → choice, 2026-12-05 (the user: "se tiver trava e tiver
recomendação siga sua recomendação").

- **What the callback does:** resolve in the handler | a goroutine per
  callback | **open a watch that a one-minute loop checks** — the handler
  never calls Riot, so forged callbacks cost a lookup, and Riot's match
  data can lag the callback.
- **A callback body it cannot read:** 400 | **200, logged** — the
  callback is a hint the poll covers; a non-200 only asks Riot to resend.
- **What to trust:** the callback's `gameId` | **games by code plus the
  detail's own `tournamentCode`**.
- **A game before its series result** (the attach needs a played
  result): relax the championship rule | **record the match on the code
  and retry each check** — the rule guards the cards.
- **Winner suggestion:** the attached game's winner (only once
  attachable) | **the team holding three or more of the winning
  accounts**, known at once.
- **More than one game under a code** (a remake's replay, "play again";
  found in review, 2026-12-05): keep the newest game | flag the extra
  games for the admin | **record every game, attach each complete one in
  play order** — a code's first game takes its number, each game the next
  number above the one before, across the series' codes; attached once,
  never over another match. A series played in one lobby fills itself,
  and nothing is lost: what the championship refuses stays listed.
- **The watch on a repeated callback:** keep the first for an hour |
  **restart it unless the last came within a minute** — a replay ending
  inside the first watch still gets one; forged callbacks still cost at
  most one check per code and minute.
- **Watch and the collector lock:** take the lock (no watch during a
  collection run, hours on a backfill) | **take turns with Poll within the
  process, documented outside the lock** — a few requests a minute.
- **Test games' data:** `riot_matches` and the cards' tables, filtered |
  **tables of their own** that nothing else reads.
- **Who a test game shows:** all ten lines, to admins (an exception to the
  policy section) | **league players and the sides' Riot IDs only** —
  everyone else counts in the shares, never stored.
- **A Riot ID on a test side:** resolved when named | **when a code is
  made or a match read** (no request until it is used; the pasted match
  needs it to find the side's line).
- **Stub mode:** fake a game | **ask nothing** (the stub has no games by
  code).
