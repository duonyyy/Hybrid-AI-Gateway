# Runs M2 against a new native PostgreSQL cluster, bound only to loopback.
# Existing PostgreSQL services, databases and credentials are never used.
[CmdletBinding()]
param([switch]$Race)

$ErrorActionPreference = 'Stop'
$repoRoot = [IO.Path]::GetFullPath((Join-Path $PSScriptRoot '../..'))
$runRoot = Join-Path $repoRoot ('bin/m2-postgres-' + [guid]::NewGuid().ToString('N'))
$pgBin = Split-Path (Get-Command initdb -ErrorAction Stop).Source
$evidenceRoot = Join-Path $repoRoot 'evidence/m2/current'
New-Item -ItemType Directory -Force $runRoot,$evidenceRoot | Out-Null
$probe = [Net.Sockets.TcpListener]::new([Net.IPAddress]::Loopback,0)
$probe.Start()
$port = $probe.LocalEndpoint.Port
$probe.Stop()
$dataPath = Join-Path $runRoot 'data'
$oldDSN = [Environment]::GetEnvironmentVariable('M2_TEST_ADMIN_DSN')
$started = $false
$result = 1
Push-Location $repoRoot
try {
    & (Join-Path $pgBin 'initdb.exe') -D $dataPath -U postgres --auth=trust --no-locale --encoding=UTF8 *> (Join-Path $runRoot 'init.log')
    if ($LASTEXITCODE -ne 0) { throw 'Isolated PostgreSQL initialization failed; see bin/m2-postgres-*/init.log' }
    $options = "-h 127.0.0.1 -p $port -c log_statement=none -c log_min_error_statement=panic -c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0"
    & (Join-Path $pgBin 'pg_ctl.exe') -D $dataPath -l (Join-Path $runRoot 'server.log') -o $options -w start
    if ($LASTEXITCODE -ne 0) { throw 'Isolated PostgreSQL startup failed' }
    $started = $true
    $env:M2_TEST_ADMIN_DSN = "postgres://postgres@127.0.0.1:$port/postgres?sslmode=disable"
    # Native gateway builds are included in runtime tests; allow first-link time
    # on Windows without changing request deadlines or assertions in the tests.
    $testArgs = @('test','-tags=integration','-p=1','-count=1','-timeout=5m','-v')
    if ($Race) { $testArgs += '-race' }
    $testArgs += @('./internal/identity','./internal/tenant','./internal/catalog','./internal/governance','./internal/configuration','./internal/audit')
    & go @testArgs 2>&1 | Tee-Object (Join-Path $evidenceRoot 'postgres.log')
    $result = $LASTEXITCODE
    Set-Content (Join-Path $evidenceRoot 'postgres.exit.txt') $result
    $pgVersion = & (Join-Path $pgBin 'postgres.exe') --version
    @{ command = @('go') + $testArgs; exit_code = $result; postgres_version = "$pgVersion"; cluster_path = $runRoot; isolation = 'new cluster; loopback; trust authentication only for this disposable cluster'; race = [bool]$Race } | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $evidenceRoot 'postgres.json')
}
finally {
    [Environment]::SetEnvironmentVariable('M2_TEST_ADMIN_DSN',$oldDSN)
    if ($started) {
        & (Join-Path $pgBin 'pg_ctl.exe') -D $dataPath -m fast -w stop
        if ($LASTEXITCODE -ne 0) { $result = 1; Write-Warning "Failed to stop isolated cluster at $dataPath" }
    }
    Pop-Location
}
exit $result
