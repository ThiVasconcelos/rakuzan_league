# Exports the last game from the open League of Legends client as a JSON
# file — the "game file" an admin uploads for a championship game
# (docs/league_rules.md, Championship games → Game files).
#
# Use: with the client open and signed in on the account that played, run
# this script (right-click → Run with PowerShell, or double-click the
# shortcut). It writes rakuzan-partida-<gameId>.json to the Desktop and
# opens the folder. -GameId picks another recent game; -Count lists more.
#
# It reads the client's own match history through the local client API
# (the "LCU": https://127.0.0.1:<port>, user "riot", the token from the
# client process). Custom games are in that history, which is why the
# Riot web API — which cannot see them without a tournament key — is not
# needed. Nothing is installed and nothing leaves the machine.

param(
    [long]$GameId = 0,
    [int]$Count = 8
)

$ErrorActionPreference = 'Stop'

function Find-Client {
    $procs = Get-CimInstance Win32_Process -Filter "name = 'LeagueClientUx.exe'"
    foreach ($p in $procs) {
        $line = $p.CommandLine
        if ($line -match '--remoting-auth-token=([^" ]+)' ) { $token = $Matches[1] } else { continue }
        if ($line -match '--app-port=(\d+)') { $port = [int]$Matches[1] } else { continue }
        return @{ port = $port; token = $token }
    }
    throw 'O cliente do League of Legends não está aberto.'
}

# The client's certificate is self-signed: trust it for these calls only.
add-type @"
using System.Net; using System.Security.Cryptography.X509Certificates;
public class TrustAll : ICertificatePolicy {
    public bool CheckValidationResult(ServicePoint sp, X509Certificate cert, WebRequest req, int problem) { return true; }
}
"@
[System.Net.ServicePointManager]::CertificatePolicy = New-Object TrustAll
[System.Net.ServicePointManager]::SecurityProtocol = [System.Net.SecurityProtocolType]::Tls12

$client = Find-Client
$auth = [Convert]::ToBase64String([Text.Encoding]::ASCII.GetBytes("riot:$($client.token)"))
$headers = @{ Authorization = "Basic $auth"; Accept = 'application/json' }
$base = "https://127.0.0.1:$($client.port)"

function Get-Json($path) {
    $raw = Invoke-WebRequest -Uri "$base$path" -Headers $headers -UseBasicParsing
    return $raw.Content | ConvertFrom-Json
}

if ($GameId -eq 0) {
    $history = Get-Json "/lol-match-history/v1/products/lol/current-summoner/matches?begIndex=0&endIndex=$Count"
    $games = @($history.games.games)
    if ($games.Count -eq 0) { throw 'Nenhuma partida no histórico do cliente.' }
    $custom = @($games | Where-Object { $_.gameType -eq 'CUSTOM_GAME' })
    $pick = if ($custom.Count -gt 0) { $custom[0] } else { $games[0] }
    $GameId = $pick.gameId
    Write-Host "Última partida: $($pick.gameType) de $([DateTimeOffset]::FromUnixTimeMilliseconds($pick.gameCreation).LocalDateTime) (id $GameId)"
}

$game = Invoke-WebRequest -Uri "$base/lol-match-history/v1/games/$GameId" -Headers $headers -UseBasicParsing
$desktop = [Environment]::GetFolderPath('Desktop')
$file = Join-Path $desktop "rakuzan-partida-$GameId.json"
[IO.File]::WriteAllText($file, $game.Content, [Text.UTF8Encoding]::new($false))
Write-Host "Arquivo salvo: $file"
Write-Host 'Mande este arquivo para o admin da Rakuzan League.'
Start-Process explorer.exe "/select,`"$file`""
