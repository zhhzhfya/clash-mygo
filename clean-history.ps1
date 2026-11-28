# clean-history.ps1 - Purge leaked meow credentials from git history
#
# Run from the repository root in PowerShell:
#   powershell -ExecutionPolicy Bypass -File .\clean-history.ps1 -Yes
#
# What it does:
#   1. Backs up the ENTIRE repo (including .git) to D:\
#   2. Removes leaked runtime files from git tracking (keeps local files)
#   3. Rewrites ALL commits with git-filter-repo to erase those files from history
#   4. Restores the origin remote (filter-repo removes it for safety)
#   5. Prints the manual steps you must still do (force push, tags, GitHub cache)
#
# SAFETY: This script NEVER deletes files from your disk. It only rewrites git history.
#         The full backup at D:\ lets you roll back completely.

param([switch]$Yes)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot

# git-filter-repo was installed via pip to a Python Scripts dir not on PATH.
$pyScripts = 'C:\Users\zzy\.workbuddy\binaries\python\versions\3.13.12\Scripts'
if (Test-Path -LiteralPath $pyScripts) { $env:PATH = "$pyScripts;$env:PATH" }

# Paths to purge from every commit. Directories cover all files underneath them.
# NOTE: meow.exe / wintun.dll / Country.mmdb and dist-staging/runtime/meow/config.yaml
#       are NOT here - they are required by GoReleaser and contain no credentials.
$PURGE = @(
    'runtime/meow/config.yaml',
    'runtime/meow/config.yaml.bak',
    'runtime/meow/profiles',
    'runtime/meow/logbook',
    'runtime/meow/traffic',
    'runtime/meow/meow/logbook',
    'runtime/meow/meow/traffic',
    'runtime/meow/meow/selector-cache.json'
)

function Fail($msg) {
    Write-Host ""
    Write-Host "[ABORT] $msg" -ForegroundColor Red
    exit 1
}

# ---------- 0. Preflight ----------
git rev-parse --is-inside-work-tree 2>$null | Out-Null
if ($LASTEXITCODE -ne 0) { Fail "Current directory is not a git repository." }

$origin = git remote get-url origin 2>$null
if (-not $origin) { Fail "No 'origin' remote found." }
Write-Host "Repository : $origin" -ForegroundColor Cyan

$frVersion = git filter-repo --version 2>&1
if ($LASTEXITCODE -ne 0 -or "$frVersion" -match 'not a git command') {
    Write-Host ""
    Write-Host "git-filter-repo is NOT installed. Install it first, e.g.:" -ForegroundColor Yellow
    Write-Host "  pip install git-filter-repo"
    Write-Host "  choco install git-filter-repo"
    Write-Host "  or: https://github.com/newren/git-filter-repo"
    Fail "git-filter-repo not found."
}
Write-Host "filter-repo: $frVersion" -ForegroundColor Cyan

# ---------- 1. Full backup (repo + entire .git) ----------
$stamp = Get-Date -Format 'yyyyMMdd-HHmmss'
$backup = "D:\meow-mygo-backup-$stamp"
Write-Host ""
Write-Host "Creating FULL backup at: $backup" -ForegroundColor Cyan
New-Item -ItemType Directory -Path $backup -Force | Out-Null
Copy-Item -Path (Join-Path $PSScriptRoot '.git') -Destination $backup -Recurse -Force
Get-ChildItem -Force -Path $PSScriptRoot | Where-Object { $_.Name -ne '.git' } | ForEach-Object {
    Copy-Item -Path $_.FullName -Destination $backup -Recurse -Force
}
if (-not (Test-Path -LiteralPath (Join-Path $backup '.git'))) { Fail "Backup failed - .git not copied. Nothing changed." }
Write-Host "Backup OK. To roll back: delete this repo, copy the backup back, rename it to meow-mygo." -ForegroundColor Green

# ---------- 2. Untrack leaked files (local files are kept) ----------
Write-Host ""
Write-Host "Removing leaked files from git tracking (local files stay on disk)..." -ForegroundColor Cyan
$rmArgs = @('rm', '--cached', '--ignore-unmatch', '-r') + $PURGE
git @rmArgs
if ($LASTEXITCODE -ne 0) { Fail "git rm --cached failed." }

# ---------- 3. Require a clean worktree before rewriting ----------
$dirty = git status --porcelain
if ($dirty) {
    Write-Host ""
    Write-Host "Working tree is still dirty. Commit or stash your changes first, then re-run this script." -ForegroundColor Yellow
    Write-Host "IMPORTANT: do NOT commit runtime/meow/config.yaml or profiles/ again - .gitignore now blocks them." -ForegroundColor Yellow
    git status --short
    exit 1
}

# ---------- 4. Confirm ----------
Write-Host ""
Write-Host "About to rewrite ALL git history and delete the leaked files from every commit." -ForegroundColor Red
Write-Host "This will change commit hashes and rewrite tags v0.0.1 .. v0.0.4." -ForegroundColor Red
if (-not $Yes) {
    $answer = Read-Host "Type YES to continue (anything else aborts)"
    if ($answer -ne 'YES') { Write-Host "Aborted. Backup remains at $backup"; exit 0 }
} else {
    Write-Host "-Yes supplied; skipping interactive confirmation." -ForegroundColor Yellow
}

# ---------- 5. Rewrite history ----------
$frArgs = @('filter-repo', '--force', '--invert-paths')
foreach ($p in $PURGE) { $frArgs += @('--path', $p) }
git @frArgs
if ($LASTEXITCODE -ne 0) { Fail "git filter-repo failed. Restore from backup: $backup" }
Write-Host ""
Write-Host "History rewritten successfully." -ForegroundColor Green

# ---------- 6. Restore origin (filter-repo removes it) ----------
git remote add origin $origin
if ($LASTEXITCODE -ne 0) { Fail "Could not restore origin remote. Add it manually: git remote add origin $origin" }

# ---------- 7. Verify ----------
Write-Host ""
Write-Host "Verifying no leaked files remain in history..." -ForegroundColor Cyan
$left = git log --all --pretty=format: --name-only -- runtime/meow/config.yaml runtime/meow/config.yaml.bak runtime/meow/profiles | Sort-Object -Unique | Where-Object { $_ }
if ($left) {
    Write-Host "WARNING: still found in history:" -ForegroundColor Red
    $left
} else {
    Write-Host "OK: no config.yaml / profiles in git history." -ForegroundColor Green
}
Write-Host ""
Write-Host "Files still on disk (ignored, not tracked):" -ForegroundColor Cyan
git status --short

# ---------- 8. Manual steps ----------
Write-Host ""
Write-Host "========== MANUAL STEPS (you must do these) ==========" -ForegroundColor Yellow
Write-Host @"
1. Verify locally: open SourceTree / 'git log --all --name-only' and confirm no config.yaml or profiles.

2. Force-push the rewritten history:
     git push --force --all origin
     git push --force --tags origin
   NOTE: this rewrites published tags v0.0.1..v0.0.4 and their GitHub Releases.
   Review each Release page afterwards; you may need to recreate them.

3. The repo was PUBLIC - old commits may still be cached or cloned.
   Contact GitHub Support (https://support.github.com/contact) and ask them to
   purge cached views of the old commits. Force-pushing alone does NOT do this.

4. ROTATE THE CREDENTIALS. Regenerate your subscription link in your provider's
   dashboard. Old node passwords/UUIDs must be considered compromised.

5. Tell anyone who cloned/forked the repo to delete and re-clone.

6. Consider changing the repo to Private: Settings -> Danger Zone -> Change visibility.

Backup of the original repo (including leaked history): $backup
Delete it only when you are certain you no longer need to roll back.
"@ -ForegroundColor Yellow
