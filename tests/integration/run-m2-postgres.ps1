# Shared Windows M2 runner. Own cluster only; per-run evidence; verify stop before deletion.
[CmdletBinding()]
param(
    [switch]$Race,
    [ValidateSet('identity','tenant','catalog','governance','configuration','audit')]
    [string[]]$Packages = @('identity','tenant','catalog','governance','configuration','audit'),
    [string[]]$GoTestArgs = @(),
    [switch]$KeepCluster
)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$repoRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$runID = [DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ') + '-' + [guid]::NewGuid().ToString('N')
$binRoot = [IO.Path]::GetFullPath((Join-Path $repoRoot 'bin'))
$runRoot = Join-Path $binRoot ('m2-postgres-' + [guid]::NewGuid().ToString('N'))
$pgBin = Split-Path (Get-Command initdb -ErrorAction Stop).Source
$pgVersion = & (Join-Path $pgBin 'postgres.exe') --version
if ($LASTEXITCODE -ne 0) { throw 'Cannot read PostgreSQL version' }
$goVersion = & go version
if ($LASTEXITCODE -ne 0) { throw 'Cannot read Go version' }
$evidenceParent = Join-Path $repoRoot 'evidence/local/postgres'
$evidenceRoot = Join-Path $evidenceParent $runID
New-Item -ItemType Directory -Force $runRoot,$evidenceRoot | Out-Null
$probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
$probe.Start()
$port = $probe.LocalEndpoint.Port
$probe.Stop()
$dataPath = Join-Path $runRoot 'data'
$oldDSN = [Environment]::GetEnvironmentVariable('M2_TEST_ADMIN_DSN')
$result = 1
$testExit = $null
$cleanupStatus = 'not_started'
$testArgs = @('test','-tags=integration','-p=1','-count=1','-timeout=5m','-v')
if ($Race) { $testArgs += '-race' }
$testArgs += $GoTestArgs
$testArgs += @($Packages | ForEach-Object { './internal/' + $_ })
Push-Location $repoRoot
try {
    & (Join-Path $pgBin 'initdb.exe') -D $dataPath -U postgres --auth=trust --no-locale --encoding=UTF8 *> (Join-Path $runRoot 'init.log')
    if ($LASTEXITCODE -ne 0) { throw 'Isolated PostgreSQL initialization failed' }
    $options = "-h 127.0.0.1 -p $port -c log_statement=none -c log_min_error_statement=panic -c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0"
    # Keep pg_ctl startup attached to the console: piping it through PowerShell
    # can leave inherited child handles open and block after startup on Windows.
    & (Join-Path $pgBin 'pg_ctl.exe') -D $dataPath -l (Join-Path $runRoot 'server.log') -o $options -w start
    if ($LASTEXITCODE -ne 0) { throw 'Isolated PostgreSQL startup failed' }
    $env:M2_TEST_ADMIN_DSN = "postgres://postgres@127.0.0.1:$port/postgres?sslmode=disable"
    & go @testArgs 2>&1 | Tee-Object (Join-Path $evidenceRoot 'tests.log')
    $result = $LASTEXITCODE
    $testExit = $result
}
catch {
    $result = 1
    $_ | Out-String | Set-Content (Join-Path $evidenceRoot 'runner-error.log')
    Write-Warning $_
}
finally {
    [Environment]::SetEnvironmentVariable('M2_TEST_ADMIN_DSN',$oldDSN)
    $cleanupStatus = 'not_initialized'
    if (Test-Path -LiteralPath (Join-Path $dataPath 'PG_VERSION')) {
        & (Join-Path $pgBin 'pg_ctl.exe') -D $dataPath status *>> (Join-Path $evidenceRoot 'lifecycle.log')
        if ($LASTEXITCODE -eq 0) {
            & (Join-Path $pgBin 'pg_ctl.exe') -D $dataPath -m fast -w stop *>> (Join-Path $evidenceRoot 'lifecycle.log')
            if ($LASTEXITCODE -ne 0) { $result = 1 }
        }
        & (Join-Path $pgBin 'pg_ctl.exe') -D $dataPath status *>> (Join-Path $evidenceRoot 'lifecycle.log')
        if ($LASTEXITCODE -eq 3 -and -not (Test-Path -LiteralPath (Join-Path $dataPath 'postmaster.pid'))) { $cleanupStatus = 'stopped' }
        else { $cleanupStatus = 'retained_shutdown_unverified'; $result = 1 }
    }
    elseif (Test-Path -LiteralPath (Join-Path $dataPath 'postmaster.pid')) {
        $cleanupStatus = 'retained_shutdown_unverified'
        $result = 1
    }
    foreach ($name in @('init.log','server.log')) {
        $logPath = Join-Path $runRoot $name
        if (Test-Path -LiteralPath $logPath) { Copy-Item -LiteralPath $logPath -Destination (Join-Path $evidenceRoot $name) }
    }
    if ($cleanupStatus -in @('stopped','not_initialized')) {
        if ($KeepCluster) { $cleanupStatus = 'kept_stopped' }
        else {
            # Verify the resolved absolute target and reject links before recursive deletion.
            $resolvedRun = (Resolve-Path -LiteralPath $runRoot).ProviderPath
            $expectedParent = [IO.Path]::GetFullPath($binRoot)
            $entry = Get-Item -LiteralPath $resolvedRun
            if ((Split-Path $resolvedRun -Parent) -ne $expectedParent -or $entry.Name -notmatch '^m2-postgres-[a-f0-9]{32}$' -or ($entry.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
                $cleanupStatus = 'retained_unsafe_path'; $result = 1
            }
            else {
                try {
                    Remove-Item -LiteralPath $resolvedRun -Recurse -Force
                    $cleanupStatus = 'removed'
                }
                catch { $cleanupStatus = 'retained_delete_failed'; $result = 1; Write-Warning $_ }
            }
        }
    }
    Pop-Location
    @{ run_id = $runID; runner = 'powershell'; command = @('go') + $testArgs; test_exit_code = $testExit; exit_code = $result; postgres_version = "$pgVersion"; go_version = "$goVersion"; cluster_path = $runRoot; isolation = 'new cluster; loopback only'; cleanup = $cleanupStatus; race = [bool]$Race } | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $evidenceRoot 'result.json')
    Set-Content (Join-Path $evidenceParent 'latest.txt') $runID
    Write-Output "Evidence: $evidenceRoot; cleanup: $cleanupStatus; exit: $result"
}
exit $result
