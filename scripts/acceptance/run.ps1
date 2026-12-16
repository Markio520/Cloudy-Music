# Compile a temporary MCP server without editing or installing the old project.
param([Parameter(Mandatory)][string]$Mcp)
$ErrorActionPreference = 'Stop'
$Mcp = (Resolve-Path -LiteralPath $Mcp).Path
$out = Join-Path $PSScriptRoot '..\..\build\acceptance'
$dir = (New-Item -Force -ItemType Directory -Path $out).FullName
$oldWork = $env:GOWORK
try {
    $env:GOWORK = 'off'
    # Reuse downloaded Go dependencies. The player still gets a fresh isolated profile.
    $source = Join-Path $Mcp 'workspace.go'
    $override = Join-Path $dir 'workspace.txt'
    $overlay = Join-Path $dir 'overlay.json'
    $encoding = [Text.UTF8Encoding]::new($false)
    $code = [IO.File]::ReadAllText($source)
    foreach ($pair in @(@('go-cache','GOCACHE'), @('gopath','GOPATH'))) {
        $path = go env $pair[1]
        if ($LASTEXITCODE -or !$path) { throw 'go env failed' }
        $code = $code.Replace(('filepath.Join(cfg.state, "' + $pair[0] + '")'), ('`' + $path + '`'))
    }
    [IO.File]::WriteAllText($override, $code, $encoding)
    $runtime = Join-Path $Mcp 'runtime.go'
    $prepared = Join-Path $dir 'runtime.txt'
    $start = 'id := strings.TrimPrefix(filepath.Base(dir), "s-")'
    $init = @"
    appDir := filepath.Join(dir, "profile", "app")
    if err := os.MkdirAll(appDir, 0700); err != nil { return err }
    if err := os.WriteFile(filepath.Join(appDir, "settings.json"), []byte(``{"motion":"off","volume":0}``), 0600); err != nil { return err }
"@
    $run = [IO.File]::ReadAllText($runtime)
    if (!$run.Contains($start)) { throw 'Unexpected isolated profile launcher' }
    [IO.File]::WriteAllText($prepared, $run.Replace($start, $start + "`n" + $init), $encoding)
    [IO.File]::WriteAllText($overlay, (@{Replace=@{$source=$override;$runtime=$prepared}} | ConvertTo-Json), $encoding)
    go -C $Mcp build "-overlay=$overlay" -mod=readonly -o "$dir\dev-shots.exe" .
    if ($LASTEXITCODE) { throw 'MCP build failed' }
    node "$PSScriptRoot\live.mjs"
    if ($LASTEXITCODE) { throw 'Acceptance run failed' }
} finally {
    $env:GOWORK = $oldWork
}

