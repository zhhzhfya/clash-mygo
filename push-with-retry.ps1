# push-with-retry.ps1 - Retry force-push until GitHub connection succeeds.
#
# Your network (sangfor EAIO proxy) intermittently fails the TLS handshake,
# so a single `git push` often fails. This script simply retries until success.
#
# Run from the repo root:
#   powershell -ExecutionPolicy Bypass -File .\push-with-retry.ps1
#
# It pushes rewritten history + tags. Nothing here touches local files.

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

$MAX_TRIES = 30
$DELAY_SEC = 3

function Try-Push($label, [string[]]$gitArgs) {
    for ($i = 1; $i -le $MAX_TRIES; $i++) {
        Write-Host "[$label] attempt $i/$MAX_TRIES ..." -ForegroundColor Cyan
        & git @gitArgs 2>&1 | ForEach-Object { Write-Host "  $_" }
        if ($LASTEXITCODE -eq 0) {
            Write-Host "[$label] SUCCESS on attempt $i" -ForegroundColor Green
            return $true
        }
        Write-Host "[$label] failed ($LASTEXITCODE). Retrying in $DELAY_SEC s..." -ForegroundColor Yellow
        Start-Sleep -Seconds $DELAY_SEC
    }
    Write-Host "[$label] GAVE UP after $MAX_TRIES attempts." -ForegroundColor Red
    return $false
}

Write-Host "=== Force-pushing main ===" -ForegroundColor Cyan
$ok1 = Try-Push "push --all" @('push', '--force', '--all', 'origin')

if ($ok1) {
    Write-Host ""
    Write-Host "=== Force-pushing tags ===" -ForegroundColor Cyan
    $ok2 = Try-Push "push --tags" @('push', '--force', '--tags', 'origin')
} else {
    Write-Host "Skipping tags because branch push failed." -ForegroundColor Yellow
    $ok2 = $false
}

Write-Host ""
if ($ok1 -and $ok2) {
    Write-Host "ALL DONE. Now do the remaining manual steps:" -ForegroundColor Green
    Write-Host @"
  1. Contact GitHub Support to purge cached views of old commits:
       https://support.github.com/contact
  2. ROTATE your subscription credentials (old ones are compromised).
  3. Change repo to Private: Settings -> Danger Zone -> Change visibility.
  4. Tell anyone who cloned/forked to delete and re-clone.
  5. Check GitHub Releases v0.0.1..v0.0.4 (tags were rewritten).
"@
} else {
    Write-Host "Push did not complete. If sangfor EAIO is running, try:" -ForegroundColor Yellow
    Write-Host "  - switching its connection mode / node, or"
    Write-Host "  - pausing it temporarily, or"
    Write-Host "  - using a different network (e.g. phone hotspot)"
    Write-Host "Then re-run this script. History is already clean locally; nothing is lost."
}
