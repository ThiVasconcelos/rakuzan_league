# Game file export

`export-last-game.ps1` exports the last game from the open League of Legends
client as a JSON file: the **game file** an admin uploads for a championship
game in the admin panel (docs/league_rules.md, Championship games → Game
files). It exists because no Riot key reads the league's custom games
without the Tournament API, and replay files lost their stats in patch
13.20.

- Any of the ten players runs it on their own machine right after the game,
  with the client open and signed in: right-click → *Run with PowerShell*.
  It writes `rakuzan-partida-<gameId>.json` to the Desktop and opens the
  folder; the player sends the file to an admin.
- It reads the client's local API (match history, which includes custom
  games), picks the latest custom game (`-GameId <id>` picks another, `-Count`
  looks further back) and saves the client's match JSON as it is. Nothing is
  installed, nothing leaves the machine, no password is involved.
- If Windows blocks scripts: `Set-ExecutionPolicy -Scope CurrentUser
  RemoteSigned` once, in PowerShell.

The panel maps the ten Riot IDs in the file to the two rosters and shows the
scoreboard before the admin confirms it; the file itself is never stored.
A proper standalone tool may replace this script later (its own repository).
