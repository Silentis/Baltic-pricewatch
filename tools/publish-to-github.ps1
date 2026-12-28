param(
    [string]$CommitMessage = "Publish Baltic PriceWatch source"
)
$ErrorActionPreference = "Stop"

$remote = git remote get-url origin 2>$null
if ($LASTEXITCODE -ne 0 -or $remote -notmatch "github.com[:/]Silentis/Baltic-pricewatch(\.git)?$") {
    throw "Run this script from the cloned Silentis/Baltic-pricewatch repository."
}

$branch = git branch --show-current
if ($LASTEXITCODE -ne 0 -or -not $branch) { throw "Could not determine the current Git branch." }

git add -A
if ($LASTEXITCODE -ne 0) { throw "git add failed." }

git diff --cached --quiet
if ($LASTEXITCODE -eq 0) {
    Write-Host "No changes to publish."
    exit 0
}

git commit -m $CommitMessage
if ($LASTEXITCODE -ne 0) { throw "git commit failed." }
git push origin $branch
if ($LASTEXITCODE -ne 0) { throw "git push failed. Check GitHub authentication and retry." }
Write-Host "Published to https://github.com/Silentis/Baltic-pricewatch"
