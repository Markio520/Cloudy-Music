# Enumerate only build inputs. A newly added source is drift too.
function Get-DesktopSources {
    $paths = @(git -c core.quotepath=false ls-files -co --exclude-standard -- internal)
    if ($LASTEXITCODE) { throw 'Cannot enumerate working tree' }
    $files = @('go.mod','go.sum','main.go','mygo.json','icon/AppIcon.icon/icon.json','icon/AppIcon.icon/Assets/cloudy.png')
    $files += $paths | Where-Object {
        ($_ -match '\.go$' -and $_ -notmatch '_test\.go$|/testdata/') -or
        $_ -match '^internal/(app/(brand/icon-[^/]+|tray/tray-(light|dark|template))\.png|privatecloud/adminweb\.html)$'
    } | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf }
    $files += Get-Content scripts/signedupdate/resources.txt | Where-Object { $_.Trim() } | ForEach-Object { "resources/$($_.Trim())" }
    $files | Sort-Object -Unique
}

function Get-DesktopTools {
    'scripts/signedupdate/resources.txt'
    Get-ChildItem -LiteralPath scripts/desktop -File | Where-Object {
        $_.Name -match '\.(go|ps1|tmpl)$' -and $_.Name -notmatch '_test\.go$|\.test\.ps1$'
    } | ForEach-Object { "scripts/desktop/$($_.Name)" }
}

function Get-DesktopManifest([string] $Base, [string[]] $Files, [string] $CopyTo) {
    if (-not $PSBoundParameters.ContainsKey('Files')) {
        $Files = Get-ChildItem -LiteralPath $Base -Recurse -Force | ForEach-Object {
            if ($_.LinkType) { throw "Unexpected link: $($_.FullName)" }
            if (-not $_.PSIsContainer) { [IO.Path]::GetRelativePath($Base, $_.FullName).Replace('\','/') }
        }
    }
    if (-not $Files) { throw "Empty input in $Base" }
    foreach ($file in ($Files | Sort-Object -CaseSensitive)) {
        if ($file -match '(^|/)\.{1,2}(/|$)|^/|[:\\\r\n]|//') { throw "Invalid input $file" }
        $path = Join-Path $Base $file
        if ((Get-Item -LiteralPath $path -Force).LinkType) { throw "Unexpected link: $file" }
        if ($CopyTo) {
            $copy = Join-Path $CopyTo $file
            [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($copy)) | Out-Null
            [IO.File]::Copy($path, $copy)
            $path = $copy
        }
        "$((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash)  $file"
    }
}

function Assert-DesktopManifest([string] $Manifest, [string[]] $Current) {
    $saved = @(Get-Content -LiteralPath $Manifest -Encoding UTF8)
    if (-not $Current -or ($saved -join "`n") -cne ($Current -join "`n")) {
        $diff = Compare-Object $saved @($Current) -CaseSensitive | Select-Object -First 2 -ExpandProperty InputObject
        throw "Desktop inputs differ from $Manifest. Choose a new -Batch. $diff"
    }
}
