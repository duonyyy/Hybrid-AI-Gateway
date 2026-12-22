# Reproducible, per-run frontend evidence. Never prints runtime credentials.
[CmdletBinding()]
param()
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$false
$webRoot=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$runID=[DateTime]::UtcNow.ToString('yyyyMMddTHHmmssZ')
$evidenceRoot=[IO.Path]::GetFullPath((Join-Path $webRoot "../evidence/frontend/$runID"))
New-Item -ItemType Directory -Force $evidenceRoot | Out-Null
$results=@()
$oldEvidence=$env:HGW_EVIDENCE_DIR
Push-Location $webRoot
try {
  $env:HGW_EVIDENCE_DIR=$evidenceRoot
  $environment=@{node=(& node --version);npm=(& npm --version);go=(& go version);postgres=(& postgres --version);os=[Environment]::OSVersion.ToString();head=(& git rev-parse HEAD);branch=(& git branch --show-current);isolation='fresh native PostgreSQL cluster per browser run; gateway disabled; fixed loopback listeners'}
  $environment | ConvertTo-Json | Set-Content (Join-Path $evidenceRoot 'environment.json')
  foreach($check in @('ci','lint','typecheck','test','build','test:e2e')) {
    [string[]]$npmArgs=if($check -eq 'ci'){@('ci')}else{@('run',$check)}
    $started=[DateTime]::UtcNow.ToString('o')
    & npm @npmArgs 2>&1 | Tee-Object (Join-Path $evidenceRoot ($check.Replace(':','-')+'.log'))
    $code=$LASTEXITCODE
    $results+=@{command='npm '+($npmArgs -join ' ');exit_code=$code;started_utc=$started;ended_utc=[DateTime]::UtcNow.ToString('o');scope=if($check -eq 'test:e2e'){'real gateway/PostgreSQL and separately labeled HTTP failure fixtures'}else{'frontend'}}
    $results | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $evidenceRoot 'commands.json')
    if($code -ne 0){throw "Check failed: $check (exit $code); evidence retained at $evidenceRoot"}
  }
  Write-Output "Evidence: $evidenceRoot"
}
finally {
  $env:HGW_EVIDENCE_DIR=$oldEvidence
  Pop-Location
}
