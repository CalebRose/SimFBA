# Football achievement system

This document specifies the SimCFB and SimNFL work needed to award achievements
for new events and backfill previous seasons. It is a design, not a description
of a complete football award system. `managers/AchievementManager.go` contains
college and NFL game candidate evaluators. The unfinished backfill contains a
college game loop, but neither evaluator is wired to live games.
`firebase/achievement_service.go` contains an
award service, `firebase/types.go` defines the document types, and
`data/achievementTypesList.json` contains the catalog. The basketball and
hockey implementations are references, not football code.

## Award contract

An achievement is stored under `users/{uid}/achievements/{id}` with `id`,
`userId`, `createdAt`, `title`, `league`, `teamId`, `seasonId`, `description`,
`achievementTypeID`, and `oneTime`, matching the existing Firebase type and
profile UI. The UI can display achievements, let users hide them, and allow up
to three to be featured on forum posts.

Build a shared Go award service modeled on the basketball/hockey services:

- Load the catalog, reject duplicate/unknown IDs and invalid recipients, and
render every `[[...]]` placeholder from explicit event data. `[[Season]]` is
the season year, not the database season ID. Resolve the catalog's inconsistent
`[[Bowl Name]]` and `[[Bowl]]` placeholders for ID 10 without silently leaving
either unresolved.
- Use a deterministic create-only document ID: type ID for a one-time award,
  `typeID-seasonID` for a seasonal award, and a stable event-key-derived ID for
  any future repeatable, nonseasonal type. A user's duplicate qualifying events
  must not overwrite an existing award. Catalog flags determine uniqueness,
  including for one-time awards with a nonzero season ID.
- A user who wins multiple bowls in a season currently receives only one ID 10
  award. If multiple bowl awards per season are wanted, the catalog and ID
  policy must change together; do not silently change the shared contract.
- Resolve each human username to a unique Firebase UID. Trim whitespace, reject
  empty names and case-insensitive `AI`, and report missing or ambiguous users
  instead of attributing the award to someone else. Deduplicate recipients by
  UID. The existing generic Firebase resolver skips missing users and limits
  its query to one result, so the award path needs stricter resolution.
- Use stable source keys for idempotent notifications. Record and return
  failures for retry; live award failures should be logged without undoing a
  successfully persisted simulation result. For historical imports, provide a
  notification suppression or digest policy so a backfill does not flood users.

### Recipient policy

SimCFB awards go to the human coach responsible for the event. Use the game's
`HomeTeamCoach`/`AwayTeamCoach` snapshot for game events, not the current
coach. For season-level events, use the historical standings coach as a
documented proxy if no more precise history exists. A standings coach does not
prove full-season tenure; report proxy-based awards separately.

SimNFL team awards go to the human owner, GM, coach, and assistant, once per
person even if they hold multiple roles. Live processing can use the team
staff at the event. Historical NFL games and standings retain a coach name,
not a full front-office roster: use event-time staff history when available,
then the recorded game/standings coach as a proxy for the coach only. Report
missing historical roles rather than awarding past events to current staff.
Apply the same human and UID checks to action-specific awards, and use the
authenticated actor when an achievement explicitly describes a user's action.

## Achievement inventory

IDs and exact descriptions come from `data/achievementTypesList.json`.
Seasonal entries are marked **S**; the others are one-time. The game evaluators
produce candidates for IDs 1, 6, 10, 11, 63, 69, 82, 84, 96, 97, 102, 110,
126, 132, 148-157, 160-169, 171-175 and 180-194. Other rules remain
unimplemented, as do the live integrations and NFL backfill for these candidates
(see Implementation status).
Backfill availability is conditional on historical data and recipient
resolution, not a guarantee that all seasons have complete records.
The backfill endpoint returns HTTP 204 when processing completes without
reported errors, or HTTP 500 when it fails or completes partially. Check the
server log for details; some awards may already have been written on failure.

### Implementation status

Status is based on `managers/AchievementManager.go`. "Evaluator" means a pure,
tested candidate function exists; nothing is wired into live game processing.

**Evaluator exists, college backfill loop runs it:** 1, 10, 11, 63, 69, 82, 84,
96, 97, 110, 126, 148-157, 160-169, 172-175. Venue awards use the current-stadium
proxy.

**Season-usage backfill (`collegeSeasonUsageAchievements`):** 143-147. Sums
regular-season snaps (>= 552) and passing yards per player/team/season, joining
snaps to game stats for the team. Position and archetype come from the current
or historic player record and the coach from season standings; both are
logged as proxies.

**QB-start awards (proxy-based):** college 102, 103, 171 and NFL 132, 194. A
start is any QB snap in the game; position and archetype come from the current
or historic/retired player record; the team comes from the game stats row. ID
103 counts distinct games per player, team, season and game coach (>= 12). All
are logged as proxies. Players missing from the records, missing or duplicate
stat/snap rows, and teams that did not play the game are returned as errors.

**NFL game backfill (`backfillNFLGameAchievements`):** 6, 132, 180-194. Team
awards go to the game coach only (owner, GM and assistant history is
unavailable and logged); home venues use the current team stadium as a proxy.

**Standings and season-level achievements:** college 48 (journeyman), 54
(rebuilder), 60 (no place like home), 119 and 158/159; NFL 49 (journeyman) and
55 (rebuilder). Details:

- Journeyman and no place like home no longer filter on `LeagueID` (college
  1 = FBS, 2 = FCS; NFL standings carry no league ID).
- Rebuilder treats a team as a playoff participant if it played any
  `IsPlayoffGame`, `IsNationalChampionship` (college) or playoff/conference
  championship/Super Bowl (NFL) game, excluding the Toilet Bowl and spring
  games. A season counts as a complete field only when its championship game
  was completed. Games are keyed by `SeasonID`.
- 119 goes to the coach of team 267, 268 or 270 per season standings.
- 158 (teams 13, 128, 91) and 159 (teams 12, 18, 111) require all three wins in
  one season by the same team and human coach.

**Game-level additions:** 176 goes to the FBS loser's coach and 177 to the FCS
winner's coach, using historical `IsFBS` for both teams (skipped when either is
unknown). 113 awards a Tennessee (team 100) opponent that won when Tennessee
was ranked and the winner was unranked or ranked lower (rank-based proxy; both
unranked is not an underdog).

**Live (event-driven) awards:** 

- SimCFB: 34 (first-round draft pick, `DraftManager`), 37 (top 25 recruiting
  class, post-season), 64 (#1 poll ranking, `PollManager`), 93 (custom croot),
  105 (revoked scholarship), 115 (5-star signing), 119 (coach of team 267, 268
  or 270, also checked on the team record), 170 (more than 11 QB recruits
  signed, checked in `CFBProgressionMain` when recruits are added to rosters),
  179 (Guam recruit) and 195 (Alaska recruit).
- SimNFL: 30 (90+ overall player on the roster, post-season), 55 (rebuilder,
  post-season, to owner, GM, assistant and coach), 122/123 (signing a
  free agent with total salary plus bonus over $50M/$100M), 128/131 (cutting a
  player with at least $30M/$50M of contract remaining). Rebuilder uses a
  completed Super Bowl as the complete-field marker.
- The hockey IDs and filters that were lifted (109, 39, 59, 120, 130 and
  `LeagueID == 1` checks) have been replaced with the football equivalents.

**Not implemented (SimCFB):** 17 (Heisman winner), 73 (coach of the year).

**Not implemented (SimNFL):** 74 (coach of the year).

**Live and backfilled from game history (`AchievementRecordManager.go`):**
196-245 (career conference wins per coach, conference games including the
conference championship, conference taken from that season's standings),
246 (100 wins as Notre Dame, matched on team name "ND"/"Notre Dame"), 247-251
(career FCS wins, FCS status from that season's standings), 252/255 (CFB
undefeated regular season/full season), 258/259 (NFL equivalents), and
260-270 (win streaks per coach username across teams and seasons; a loss or tie
resets). Undefeated awards require at least 8 regular-season games and no
unfinished games in the relevant phase; the awarded coach is the last coach to
appear in the team's games. CBB/CHL IDs (253, 254, 256, 257) are not football.

**Live (SimNFL, added later):** 40 (`UpdateDraftPicks` in `DraftPickManager`,
when a team holds its own non-compensation #1 overall pick), 43 (5 trades) and
44 (15 cuts).

**Partial:** 122/123 are awarded only when signing a free agent; contract
extensions are not hooked in yet.

**Remaining infrastructure:** shared award service (create-only IDs,
placeholders, strict UID resolution, notification suppression), live wiring,
dry-run/resume support, and NFL staff history. `BackfillAchievements` now loads
NFL games, players, stats and snaps, and `go build ./...` passes.

### SimCFB: games and standings

| ID | Achievement and qualifying event | Historical evidence / limitations |
| --- | --- | --- |
| 1 S | National Champion: win the national championship. | Completed `CollegeGame.IsNationalChampionship`, winner and game coach. |
| 10 S | Bowl Winner: win a bowl. | Completed `IsBowlGame`, winner, game title and coach; verify title and overlapping playoff flags. |
| 11 S | Conference Champion: win the conference championship. | Completed `IsConferenceChampionship` and winner; obtain the season's conference name from standings, not the current team. |
| 48 | Journeyman: coach five different teams for a full season each. | Season standings `Coach` is a tenure proxy, not proof of a full season; count distinct teams chronologically and disclose proxy use. |
| 54 | Rebuilder: reach the playoffs after at least three seasons without a playoff appearance. | Require three consecutive prior seasons with complete schedules/standings and no playoff appearance, followed by a completed playoff appearance. Missing data is unknown, not a miss. |
| 60 | No Place Like Home: undefeated at home and lose every road game in one season. | Require at least one home and away regular-season game, all completed; exclude spring, postseason and neutral games. Attribute only when the same human coach is recorded throughout. |
| 63 / 69 | Lose / win the Toilet Bowl. | Identify the actual completed Toilet Bowl from reliable historical game metadata; do not assume every bowl is the Toilet Bowl. |
| 64 | Started from the bottom: be ranked #1 at any point in the season. | `CollegePollOfficial.Rank1ID` and season/week; use time-appropriate coach evidence, with standings coach as a labeled proxy. |
| 82 / 84 | Face Guam / American Samoa on their home turf. | Completed away game against the correct historical team ID, at its home stadium and not a neutral site. |
| 96 / 97 | Score over 100 / allow over 100 points in one game. | Completed game scores, **strictly > 100**, attributed to the respective game coach. |
| 110 | Beat TuscanSota. | Opponent's game coach snapshot, case-insensitive after trimming; winner's coach receives it. |
| 113 | Beat Tennessee as the underdog. | Historical opponent ID plus authoritative pregame underdog evidence; rankings alone do not necessarily establish an underdog. |
| 119 | Coach a school that is not actually a D1 football school. | Requires a maintained, season-aware set of eligible schools and coach tenure evidence; `IsFBS == false` also includes FCS and is not sufficient. |
| 126 | Beat Tulane at its home stadium. | Same home-stadium checks as IDs 148-168 below. |
| 148-157 | Beat Alabama, Ohio State, LSU, Georgia, Michigan, Oklahoma, Penn State, Nebraska, Idaho, or Idaho State, respectively, in its home stadium. | Completed away win against the specified historical team, with verified home stadium and non-neutral game. |
| 158 | Triple-Crown: beat Boise State, Western Michigan, and SMU in one season. | Group completed wins by season, team and responsible coach; require all three opponents. |
| 159 | Unbearable: beat Baylor, California, and UCLA in one season. | Same grouping and completeness rules as ID 158. |
| 160-168 | Beat Florida State, Oregon, South Dakota State, Texas, Air Force, Houston, Bowling Green, Western Michigan, or UNC, respectively, in its home stadium. | Same home-stadium checks as IDs 148-157. |
| 169 | Nice: score exactly 69 points in one game. | Completed game score and scoring team's game coach. |
| 172-174 | Beat USC, Baylor, or TCU, respectively, in its home stadium. | Same home-stadium checks as IDs 148-157. |
| 175 | Shut out TCU in its home stadium. | Completed away win, TCU score zero, verified home stadium and non-neutral site. |
| 176 / 177 | Chad Henne Award / App State Award: FBS school loses to FCS school. | Catalog currently gives both IDs the same description. Use historical `CollegeStandings.IsFBS` for both teams and the game coach; confirm whether both awards go to the losing coach or one should instead reward the FCS winner before implementing. |

Use stable team IDs, not team names, for opponent matching; verify IDs and
stadium history before enabling these rules. `HomeTeamID` alone is not proof of
playing at a team's home stadium: neutral and unusual venues exist. Validate
completed game scores and winner flags; handle ties explicitly rather than
assuming a winner. Exclude spring games. Define postseason inclusion per rule
and apply it consistently in live processing and backfill.

### SimCFB: recruiting, awards, draft and player usage

| ID | Achievement and qualifying event | Evidence / live integration |
| --- | --- | --- |
| 17 S | Coach the Heisman winner. | An authoritative final award/winner record is required; the current awards manager generates a watch list, not a confirmed winner. |
| 34 S | Development-U: have a player drafted in the first round. | `NFLDraftPick` selection and the player's historical college team/season; credit that season's coach, not the current coach. Verify college-to-draft season mapping and player identity. |
| 37 S | Top of the Class: recruit a top-25 team. | Final recruiting class rank before reset, plus recruiter and season. `RecruitingTeamProfile` is mutable and has no season ID, so historical availability must be verified. |
| 73 S | SimCFB Coach of the Year. | Requires an authoritative final award record and recipient; do not infer from wins or a watch list. |
| 93 | Create a custom croot. | Award `CustomCrootFor` when `CreateCustomCroot` succeeds; a retained custom recruit may be historical evidence, but its season and recipient must be verified. |
| 102 / 103 | Start a punter at QB in one / at least 12 games. | Requires verified starting QB and the player's original position for each completed game. QB snaps or a generic `StartedGame` flag alone do not prove a QB start; season depth-chart snapshots are not per-game starters. Count distinct games for ID 103. |
| 105 | Revoke a recruit's scholarship. | Hook `RevokeScholarshipFromRecruit` only on a successful actual revocation; historical mutable flags are not a complete action log. |
| 115 | Sign a five-star recruit. | Hook successful signing in `SyncRecruiting`; historical signed recruit/class/coach evidence must be verified before attribution. |
| 143 | Scrambled Eggs: Scrambler QB plays RB for a season's worth of snaps. | Same player/team/season: original QB, Scrambler archetype, qualifying RB snaps. |
| 144 | David Ross Award: punter plays QB for a season's worth of snaps. | Same player/team/season: original P, qualifying QB snaps. |
| 145 | Out of the Pocket: Pocket QB plays TE for a season's worth of snaps. | Same player/team/season: original QB, Pocket archetype, qualifying TE snaps. |
| 146 | Johnny Football: Scrambler QB plays QB for a season's worth of snaps and throws for at least 2,000 yards. | Qualifying QB snaps and passing yards for that player, team, and season. |
| 147 | Brandon Savage Award: Pocket QB plays QB for a season's worth of snaps and throws for at least 4,000 yards. | Qualifying QB snaps and passing yards for that player, team, and season. |
| 170 | Wonderbread: sign more than 11 quarterback recruits in one season. | At least 12 signed QBs for one team/class; require historical class identity and attribution. |
| 171 | DSA Award: play in a playoff game with a Scrambler QB taking QB snaps. | Completed playoff game, game-position QB snaps greater than zero, historical original QB/Scrambler identity and game coach. |

For IDs 143-147, use the highest regular-player progression tier in
`ProgressionManager.go`: integer snaps per game over 12 games must be **> 45**,
so at least **552 snaps at the specified position** in the season. This is a
deliberate achievement threshold derived from progression; progression itself
uses total snaps and its tier is not a preexisting achievement rule. Apply the
same calculation live and historically. The passing-yard thresholds are
inclusive. Define and consistently use regular-season games for these
season-long totals; do not include spring or count postseason stats twice.

`CollegePlayerGameSnaps` identifies player, game and season but not team;
join its game to `CollegePlayerStats` using player and game to obtain `TeamID`,
and validate the team against the game's participants. Sum per-game position
snaps and passing yards for the same player/team/season, preventing transfers
from combining work for different coaches. Season snap rows also lack team and
game type, so use them only after proving the intended scope. Check missing or
duplicate rows and reconcile totals; absent snaps are unknown, not zero.
Current player position/archetype may have changed through progression or
transfer. A season depth-chart snapshot includes original position but not
archetype and is not necessarily a game-time snapshot; do not invent historical
archetypes or positions when no reliable source exists.

### SimNFL

| ID | Achievement and qualifying event | Historical evidence / limitations |
| --- | --- | --- |
| 6 S | Superb Owl Winner: win the Super Bowl. | Completed `NFLGame.IsSuperBowl`, winning team and historical staff/coach proxy. |
| 30 | NFL Elite: have a 90+ overall player on the roster. | Award at the live event or a reliable roster snapshot; current rating/roster does not establish a past roster. |
| 40 | Tank Commander: earn the #1 overall draft pick without trading. | Draft pick's overall number and original team, plus trade history proving it was not traded. Current ownership equal to original team alone does not exclude a round trip trade. |
| 43 | Trade-Heavy: conduct five trades in one season. | Count distinct completed/synced trades per team and season; `NFLTradeProposal` has no explicit season, so trustworthy event timestamps/season mapping are needed. |
| 44 | Butcher: cut at least 15 players in one season. | Count distinct successful cut events, team and season; current contract state is not necessarily a complete event history. |
| 49 | Journeyman: participate in five different front offices for a full season each. | Requires historical staff/tenure by role; standings coach can establish only a labeled coach proxy, not other roles or full-season tenure. |
| 55 | Rebuilder: reach the playoffs after at least three seasons without a playoff appearance. | Require three consecutive complete prior seasons and a completed playoff appearance; use event-time staff or the historical coach proxy. |
| 74 S | SimNFL Coach of the Year. | Requires an authoritative award record; identify the coach rather than assigning a coach-specific honor to all staff. |
| 122 / 123 | Sign or extend a player for a contract worth over $50m / $100m. | Strictly greater than each threshold; award both when over $100m. Capture original signed terms and responsible staff; current contract values may have changed. |
| 128 / 131 | Cut a player with at least $30m / $50m remaining. | Inclusive thresholds; award both at $50m or more. Capture remaining contract value at the cut, before mutation; progressed contracts cannot reliably reconstruct it. |
| 132 | Foundation Contribution: start Matt Howard at QB for a game. | Stable historical player ID, original identity and verified QB start; game snaps or a generic start alone are insufficient. |
| 180-192 | Beat Denver, Washington, Green Bay, Kansas City, Philadelphia, Miami, Pittsburgh, Las Vegas, the Los Angeles Rams, Seattle, San Francisco, Chicago, or Dallas, respectively, in their home stadium. | Completed away win, historical event-time staff, verified home stadium and non-neutral game. ID 188 targets the Rams. |
| 193 | WE FINALLY DID IT!: Seattle, Minnesota, San Francisco, Indianapolis, New England, or Cincinnati makes the playoffs. | Completed playoff participation and historical staff; both participants can qualify. |
| 194 | DSA Award: start a Scrambler at QB in the SimNFL playoffs. | Requires game-time player identity, archetype and verified QB start; QB snaps alone are not proof of a start. |

Contract value units and the exact sum of salary/bonus for signing and remaining
value must follow the football contract rules and be confirmed before coding;
do not equate `NFLContract.ContractValue` with the original deal without
checking its calculation and progression.

Lifetime catalog entries are shared site-wide, not football simulation awards.
Keep their existing IDs and handle them at their owning site/action or through
an authorized manual award process rather than inventing football backfill.

### Game evaluator inputs and limitations

The college and NFL evaluators accept game-time player evidence explicitly;
`StartedAtQB` must be verified independently of generic starts or QB snaps,
and position/archetype must reflect the game, not a later player record. NFL
player ID 10 identifies Matt Howard in the historical NFL player data. Supply
only players joined to the game and the correct team. The college evaluator
uses the recorded QB snap count for ID 171. The caller must assemble these
inputs: the evaluators do not query or join snap and stat records themselves.

`HomeStadiumVerified` must be established against stadium evidence
for that season: `true` means confirmed home stadium, `false` means confirmed
otherwise, and `nil` means unknown and produces an error when a venue award
could apply. The evaluators also exclude neutral games. The winner's
season-matched standings provide conference name, while NFL `StaffByTeam`
must contain the staff at the event. When a team is absent from that map, the
NFL evaluator uses its game coach as a historical proxy. Callers must report
the other missing roles. The evaluators return partial candidates alongside
errors when required season, conference, or player-team evidence is invalid;
callers must process the candidates and record the errors for retry.

The college backfill loop uses a matching current team stadium ID or name as a
historical proxy and logs each venue award based on that proxy. A mismatch or
missing value remains unknown, not proof that the game was elsewhere. The
loop issues IDs 102 and 171 from the QB-snap proxy described in the status
section. It derives season years and conference
names from season standings, processes partial candidates even when evidence
is missing, and returns errors for review and retry. Live wiring is not done.

A named playoff bowl may earn ID 10, but a playoff round merely flagged as a
bowl does not; the national championship is handled separately. All completed
non-spring college games and non-preseason NFL games are eligible for the
relevant single-game rules, including postseason games. Historical starter,
stadium and roster evidence is not yet automatically supplied.

## Historical backfill design

Implement an explicitly invoked `ImportPreviousAchievementsForAllUsers` (or
equivalent admin job), not an automatic startup or season-sync operation. It
should use the **separate** `Timestamp.CollegeSeasonID` and
`Timestamp.NFLSeasonID` cutoffs, excluding each league's current season.
Translate each stored season ID to the corresponding season year from
historical standings/season records; detect conflicts and missing mappings.
Do not assume the college and NFL season IDs or years are interchangeable.

1. Load eligible prior seasons in bounded, deterministic batches. Read
   completed college and NFL games, standings, relevant game stats and snaps,
   official polls, and only the other event/history sources needed for the
   supported rules. Include scheduled but incomplete games when testing season
   completeness; do not treat an absent record as a loss or nonappearance.
2. Derive event candidates using the same pure rule functions used for live
   results. Include game, team, player, season, source IDs, event date/order,
   recipient evidence and whether the attribution is exact or a proxy. Sort
   chronologically so one-time achievements consistently retain their first
   qualifying event.
3. Join game snaps to per-game player stats and completed games as described
   above; group only same-player, same-team, same-season records. Validate
   roster identity, original position/archetype, game type, season completeness
   and historical coach. Do not use current player attributes as historical
   fact. For multi-season awards require continuous, sufficiently complete
   historical seasons.
4. Resolve recipients with a run-scoped cache and explicit ambiguity handling.
   Apply the recipient policy above, including the agreed coach proxy and
   separate reporting of NFL staff who cannot be reconstructed. Do not assume
   the currently assigned team or staff owned a historical result.
5. Offer a dry run with counts and candidate provenance, then create awards via
   the shared idempotent service. Return created, already-existing, proxy,
   skipped/unknown and failed counts with actionable source IDs and reasons.
   Support bounded retries/resume; propagate database, resolution and Firebase
   errors rather than treating an incomplete scan as success. Do not mutate
   historical game or standings records merely to issue achievements.

Availability must be audited by season before enabling each family. Game and
season rows may support many results, but missing coach snapshots, incomplete
schedules, absent original archetypes, no game-specific starter, mutable
recruiting profiles, missing final honors, incomplete trade/cut history, and
missing NFL staff history limit coverage. Report gaps for review or a later
manual correction; proxies are not permission to fabricate missing events.

## Live integration and verification

- Evaluate completed game results after their scores, snapshots, player stats
  and game snaps are durably saved (`ExportCFBStatisticsFromSim` and
  `ExportNFLStatisticsFromSim`). Evaluate season totals after the relevant
  `SyncTimeslot` aggregation and before mutable data is reset or progression
  changes player identity. Ensure retries work if a result was already saved.
- Integrate poll, recruiting, draft, trade, signing, extension and cut awards at
  their successful persistence boundaries. Capture actor, roles, contract
  terms and season while they are known; never award on merely proposed or
  failed actions. Record actual final award winners before issuing honors.
- Add focused tests for catalog coverage and placeholders, exact threshold
  boundaries (100/101 points; 551/552 position snaps; 1,999/2,000 and
  3,999/4,000 yards; contract limits), team/season joins and transfer cases,
  postseason/neutral/spring games, no full-season evidence, missing seasons,
  coaching changes, NFL staff deduplication, historical proxy reporting and
  missing roles. Test dry-run versus writes, deterministic reruns, partial
  failure/retry, and independent college/NFL cutoffs.

## Decisions still needed before implementation

- Specify authoritative historical sources for original archetype, game-time
  starting QB, home stadium, underdog status, confirmed individual awards,
  school D1 eligibility, recruiting class history and NFL staff tenure.
- Confirm which non-season awards include postseason games, and how historical
  achievement notifications should be delivered. Define the football contract
  value calculation at signing and cutting.
