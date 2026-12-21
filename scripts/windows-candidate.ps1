#requires -Version 7.3
# Build only tracked files at HEAD, never local credentials or untracked resources.
param([string]$Output='build/windows-candidate')
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$env:GOWORK='off'
$env:GOENV='off'
$env:GOFLAGS=$null
$env:GOEXPERIMENT=$null
$env:GOCACHEPROG=$null
$env:GOAMD64='v1'
$env:CGO_ENABLED='0'
$env:GIT_NO_REPLACE_OBJECTS='1'
$env:MYGO_SIGNER=$null
$env:MYGO_SIGN_SETTINGS=$null
$env:MYGO_UPDATER_PRIVATE_KEY=$null
$env:MYGO_UPDATER_DELTA_FEEDS=$null
$env:GOARCH='amd64'
$env:GOOS='windows'
Set-Location "$PSScriptRoot/.."
$dest=[IO.Path]::GetFullPath($Output,$PWD.Path)
$rev=git rev-parse HEAD
$stage=New-Item -ItemType Directory -Force "build/temp/pack-$([guid]::NewGuid())"
git archive --format=zip --output="$stage/source.zip" $rev
Expand-Archive -LiteralPath "$stage/source.zip" -DestinationPath "$stage/src"
Push-Location "$stage/src"
try {
    $env:GOTOOLCHAIN='go'+(Get-Content -Raw .go-version).Trim()
    if ((go env GOVERSION) -cne $env:GOTOOLCHAIN) { throw 'Incorrect Go toolchain' }
    $server=New-Item -ItemType Directory resources/windows-amd64/Server
    go run ./scripts/buildproof -archive "$stage/source.zip" -revision $rev -server-license "$server/LICENSE"
    $env:GOFIPS140='certified'
    go build -trimpath -ldflags='-s -w' -o "$server/cloudyd.exe" ./cmd/cloudyd
    go build -trimpath -ldflags='-s -w' -o "$server/cloudyd-ctl.exe" ./cmd/cloudyd-ctl
    go build -trimpath -ldflags='-s -w -H=windowsgui' -o "$server/Cloudy Server.exe" ./cmd/cloudy-server
    $env:GOFIPS140=$null
    Copy-Item docs/server/windows-server.txt "$server/README.txt"
    Get-ChildItem $server -File | Get-FileHash | ForEach-Object {
        "$($_.Hash)  $([IO.Path]::GetFileName($_.Path))"
    } | Set-Content "$server/SHA256SUMS.txt" -Encoding ascii
    go tool mygo build -platform windows/amd64 -o "$stage/dist"
    $app=(Get-ChildItem "$stage/dist" -Filter 'Cloudy Music.exe' -Recurse -File).Directory
    foreach($file in Get-ChildItem $server -File){
        if((Get-FileHash "$app/Server/$($file.Name)").Hash -ne (Get-FileHash $file).Hash){throw 'Server mismatch'}
    }
    foreach($name in 'Player','Server','Installer','Portable'){
        New-Item -ItemType Directory "$dest/$name" | Out-Null
    }
    New-Item -ItemType Directory -Force "$dest/Evidence" | Out-Null
    $rev | Set-Content "$dest/Evidence/revision.txt"
    Push-Location $server
    try {
        go version -m cloudyd.exe cloudyd-ctl.exe 'Cloudy Server.exe' | Set-Content "$dest/Evidence/server-build.txt"
    } finally { Pop-Location }
    Copy-Item "$app/*setup*.exe" "$dest/Installer/Cloudy-Music-Setup.exe"
    Get-ChildItem $app | Where-Object Name -NotLike '*setup*.exe' | Copy-Item -Recurse -Destination "$dest/Player"
    Copy-Item "$server/*" "$dest/Server"
    Copy-Item "$server/Cloudy Server.exe" "$dest/Server/Cloudy-Server.exe"
    Compress-Archive -Path "$server/*" -DestinationPath "$dest/Server/Cloudy-Server-Windows.zip"
    Compress-Archive -Path "$dest/Player/*" -DestinationPath "$dest/Portable/Cloudy-Music-Portable.zip"
    go run ./scripts/buildproof -archive "$stage/source.zip" -revision $rev -candidate $dest
    # Follow the pinned MyGo compiler search order, including its download cache.
    $compiler=@(
        (Get-Command makensis.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
        "${env:ProgramFiles(x86)}/NSIS/makensis.exe"
        "$env:ProgramFiles/NSIS/makensis.exe"
        "$env:LOCALAPPDATA/mygo/nsis-3.13/Bin/makensis.exe"
        "$env:LOCALAPPDATA/mygo/nsis-3.13/makensis.exe"
    ) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) } | Select-Object -First 1
    if (!$compiler) { throw 'NSIS compiler not found after build' }
    $signatures=foreach ($file in Get-ChildItem "$dest/Player","$dest/Installer","$dest/Server" -Filter '*.exe' -File -Recurse) {
        $status=Get-AuthenticodeSignature -LiteralPath $file.FullName
        if ($status.Status -ne 'NotSigned') { throw "Unexpected signature status for $($file.Name)" }
        [ordered]@{Path=[IO.Path]::GetRelativePath($dest,$file.FullName); Status=$status.Status.ToString()}
    }
    [ordered]@{
        Candidate='unsigned'
        Version=(Get-Content -Raw mygo.json | ConvertFrom-Json).version
        NSIS=(& $compiler /VERSION)
        CompilerSHA256=(Get-FileHash -LiteralPath $compiler).Hash
        Authenticode=$signatures
    } | ConvertTo-Json -Depth 4 | Set-Content "$dest/Evidence/packaging.json"
    # Consumers can start as soon as the manifest appears. Publish only
    # after all digests are written and the output stream has closed.
    $manifest = Join-Path $dest "SHA256SUMS-$([guid]::NewGuid()).tmp"
    Get-ChildItem "$dest/Player","$dest/Server","$dest/Installer","$dest/Portable" -File -Recurse | Get-FileHash | ForEach-Object {
        "$($_.Hash)  $([IO.Path]::GetRelativePath($dest,$_.Path))"
    } | Set-Content -LiteralPath $manifest -Encoding utf8NoBOM
    [IO.File]::Move($manifest, (Join-Path $dest 'SHA256SUMS.txt'))
} finally {
    Pop-Location
    if ($stage -and (Test-Path -LiteralPath $stage.FullName)) {
        Remove-Item -LiteralPath $stage.FullName -Recurse -Force -ErrorAction SilentlyContinue
    }
}
