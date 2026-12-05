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
| match-v5 `/lol/match/v5/matches/{matchId}/timeline` | americas | Per-minute frames and events, 1.3–1.6 MB of JSON. | 2000 / 10 s |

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
- A timeline is ~12× the size of a detail. Extract the minute snapshots we
  need and do not keep the raw JSON.

### Identity

- Key players by PUUID, never by Riot ID.
- Riot encrypts PUUIDs per application. If we move to a key from another
  application (e.g. a Production key), re-resolve every stored Riot ID.
  Ingest does it player by player: Riot answers 400 for a PUUID from
  another application, so ingest unlinks that player and the next run
  resolves the Riot ID again. Rows keyed by the old PUUID (rank snapshots,
  match IDs, participants inside stored details) are not migrated.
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
- Tournament API (codes, lobby events): not granted to our key. Tournament
  games use the same match-v5 shape with `tournamentCode` set; this was not
  verified because we had no tournament game to sample.

## Candidate card attributes

How to compute an axis:

1. Per game, compute the metric. Skip remakes; per-minute values use
   `timePlayed`.
2. Per player, average over the season's solo queue games. Below a minimum
   (e.g. 15 games), the axis shows "not enough data". Championship games use
   the same per-game metrics and are blended in with a weight.
3. Normalise to a 0–100 percentile within the player's position: the most
   frequent `teamPosition`, or the position the league assigned.
4. Reference population for the percentile, two options:
   - **League players only.** About 6 players per position, so the scale is
     coarse.
   - **Every participant at that position in every stored match.** The other
     9 players of each game come free with the detail, which gives thousands
     of BR samples. The pool leans toward the ranks our players play at.
     **Recommended.**

| Axis | Per-game formula | Notes |
|---|---|---|
| **Fighting** | `(kills + assists) / min`; `c.killParticipation` | Mean of the two percentiles |
| **Damage** | `totalDamageDealtToChampions / min`; `c.teamDamagePercentage` | The share is already relative to the game |
| **Survival** | `deaths / min` and `totalTimeSpentDead / timePlayed`, both inverted | Framed as "stays alive" |
| **Farming** | `(totalMinionsKilled + neutralMinionsKilled) / min`; `goldEarned / min` | Weak signal for `UTILITY`; per-position percentiles absorb it |
| **Vision** | `visionScore / min`; `c.controlWardsPlaced`; `c.wardTakedowns / min` | Strongest for `UTILITY` and `JUNGLE` |
| **Early game** | With timelines: gold, XP and CS diff vs the lane opponent at 10 min. Without: `c.laneMinionsFirst10Minutes` (or `c.jungleCsBefore10Minutes` for junglers), `c.maxCsAdvantageOnLaneOpponent`, `c.laningPhaseGoldExpAdvantage` | Timelines give the cleaner version |

Alternative axis, **Objectives**: `damageDealtToBuildings / min` plus
`(c.dragonTakedowns + c.baronTakedowns + c.riftHeraldTakedowns)` divided by
the team's dragon, baron and herald kills from `teams[].objectives`.

### Riot policy constraints

- **No MMR, Elo or alternative ladder.** The radar is a style profile made
  of percentiles. Do not collapse the axes into one number that ranks
  players by skill. The only rank shown is the official league-v4 tier,
  division and LP. Decided: cards carry per-axis points only, no overall
  rating (docs/league_rules.md → Player cards).
- **No shaming.** No "worst" lists, and low values render neutrally. Never
  display the integrity flags (`wasAfk`, `wasSevereTransgressor`, the
  `wasPremadeWith…` and IGNB fields, `PlayerBehavior`) or ping counts.
- Players outside the league appear in every match. Use them only as an
  anonymous reference population; never show their names or stats.
- Our Personal key covers a private, non-commercial site for the league's
  ~35 players. A wider public audience would need a Production key
  application. The site must carry Riot's "not endorsed by Riot Games"
  notice.
- Re-read developer.riotgames.com/policies before launch.

## Card formulas

What `internal/cards` builds for `GET /api/players/{id}/card` (spec:
[Player cards](league_rules.md#player-cards); JSON shape: `cards.Card`).

- **Games:** every stored ranked game of the account (ingest stores them
  from `RANKED_SINCE` on), minus remakes ([rule](#per-game-data-match-v5))
  and participants with `timePlayed` 0. A missing `endOfGameResult` does
  not drop a game. `min` = `timePlayed / 60`.
- **Queue:** solo/duo (420) with at least 15 games; else flex (440) with at
  least 15, shown as flex; else `not_enough_data` on the queue with more
  games.
- **Position:** the roster position when it is a lane, else the most
  frequent `teamPosition` in the card's queue (the earlier lane on a tie).
- **Axes games** (`axesGames`): the card queue's games at the position when
  there are at least 15, else all of them. A player who fills other roles
  is compared on the role the card shows.
- **Peers** (`axesPeers`): approved players of the current season (the
  players list: approved roster entries and approved free agents) with a
  linked account, at least 15 games in their own card queue and the same
  position — the player included. League players only.
- **Metric:** the mean of the per-game values over the axes games where it
  is known; it counts only with at least 15 known games.
- **Score:** per metric, the mid-rank percentile among the peers it counts
  for: `100 × (peers worse + ½ × peers equal, self included) / peers`. One
  peer scores 50, two score 25 and 75, six run from 8 to 92. ↓ marks a
  metric where lower is better.
- **Axis:** the rounded mean of its metrics' scores; null when none counts.

| Axis | Per-game metrics |
|---|---|
| `fighting` | `(kills + assists) / min`; `c.killParticipation` |
| `damage` | `totalDamageDealtToChampions / min`; `c.teamDamagePercentage` |
| `survival` | `deaths / min` ↓; `totalTimeSpentDead / timePlayed` ↓ |
| `farming` | `(totalMinionsKilled + neutralMinionsKilled) / min`; `goldEarned / min` |
| `vision` | `visionScore / min`; `detectorWardsPlaced / min`; `wardsKilled / min` |
| `earlyGame` | `c.laneMinionsFirst10Minutes + c.jungleCsBefore10Minutes`; `c.maxCsAdvantageOnLaneOpponent`; `c.laningPhaseGoldExpAdvantage` (share of games ahead) |
| `precision` | `c.skillshotsHit / min`; `c.landSkillShotsEarlyGame` |
| `evasion` | `c.skillshotsDodged / min`; `c.dodgeSkillShotsSmallWindow / min` |

Vision reads the participant fields instead of `c.controlWardsPlaced` and
`c.wardTakedowns`: never missing, and equal to them for 98% and 96% of
the 14,320 participants stored on 2026-12-04.

Front stats, over the card queue's games: KDA `(Σkills + Σassists) /
max(Σdeaths, 1)`; CS/min `Σcs / Σmin`; win rate from the latest league-v4
snapshot of the queue (whole season), else from the games. Top champions:
most games, then win rate. Highlights: axes at 80 or more, up to 3
champions with 10+ games and a 60%+ win rate, pentakills.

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
`Sync` after each ingest run keeps that work off card requests. The card
then counts every league player's games by queue and position (index:
`0006_cards_position.sql`) and sums the metrics of its peers only.
Measured on 2026-12-04 with 1,489 matches: deriving all of them took ~1 s
on every CPU and ~3.4 s on one (2.3 ms per match, mostly JSON decoding); a
card requested on one core during that run returned in 2.1 s, and a card
otherwise takes ~5 ms. With all 29 rostered players linked (simulated,
11,244 rows) a card took ~40 ms.

## Collection

`internal/ingest` collects for the approved players of the current season
([Player registration](league_rules.md#player-registration)). One run makes
four passes, in order: link Riot IDs to PUUIDs ([Identity](#identity)),
snapshot the solo and flex league-v4 entries that changed, page queue 420
and 440 match IDs from `RANKED_SINCE` on, and fetch each new detail of a
player in scope once, newest first.

- `server ingest` makes one run and exits. `server serve` makes one at
  startup and another `INGEST_INTERVAL` after each run ends (`0` turns
  this off); a failed run is logged and the next one retries. Collection
  needs `RIOT_API`, read at startup: after a development key expires, runs
  fail until the key is replaced and the server restarted.
- One collector at a time: a run holds the lock file `DATABASE_PATH` +
  `.ingest-lock`, so `server ingest` fails while serve collects, and a
  serve run due meanwhile fails and waits for the next interval. Each
  process counts only its own requests against the app limits; it honors
  `Retry-After` but does not read `X-App-Rate-Limit-Count`.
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
- Timelines are not collected.
