# Creates local Docker secret files once; does not reset passwords or volumes.
[CmdletBinding()]
param()
$ErrorActionPreference='Stop'
$secretRoot=Join-Path $PSScriptRoot '.local'
$names=@('postgres_password','app_password','bootstrap_password','operator_pgpass','app_pgpass','bootstrap_pgpass')
if(Test-Path -LiteralPath $secretRoot){
  foreach($name in $names){if(-not (Test-Path -LiteralPath (Join-Path $secretRoot $name))){throw 'Incomplete existing secret set; preserve it and investigate before reinitializing.'}}
  Write-Output 'Existing secret files preserved.'
  exit 0
}
New-Item -ItemType Directory -Path $secretRoot | Out-Null
if($IsWindows){
  $identity=[Security.Principal.WindowsIdentity]::GetCurrent().Name
  & icacls $secretRoot /inheritance:r /grant:r "${identity}:(OI)(CI)F" 'SYSTEM:(OI)(CI)F' | Out-Null
  if($LASTEXITCODE -ne 0){throw 'Cannot restrict secret directory ACL'}
}
$encoding=[Text.UTF8Encoding]::new($false)
$operatorPass=[Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)).ToLowerInvariant()
$appPass=[Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)).ToLowerInvariant()
$bootstrapPass=[Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32)).ToLowerInvariant()
foreach($entry in @(@('postgres_password',$operatorPass),@('app_password',$appPass),@('bootstrap_password',$bootstrapPass),@('operator_pgpass',"postgres:5432:gateway:postgres:$operatorPass"),@('app_pgpass',"postgres:5432:gateway:gateway_app:$appPass"),@('bootstrap_pgpass',"postgres:5432:gateway:gateway_bootstrap:$bootstrapPass"))){
  [IO.File]::WriteAllText((Join-Path $secretRoot $entry[0]),$entry[1]+"`n",$encoding)
}
[IO.File]::WriteAllText((Join-Path $secretRoot 'catalog-policy.json'),'{"rules":[],"egress_cidrs":[]}',$encoding)
if(-not $IsWindows){
  & chmod 700 $secretRoot
  if($LASTEXITCODE -ne 0){throw 'Cannot restrict secret directory'}
  foreach($file in (Get-ChildItem -LiteralPath $secretRoot -File)){
    # Only the host operator can traverse the directory; mounted files must be
    # readable by distinct non-root service UIDs. Compose grants each file separately.
    & chmod 444 $file.FullName
    if($LASTEXITCODE -ne 0){throw 'Cannot set mounted secret file permissions'}
  }
}
Write-Output 'Docker secret files initialized; no secret values printed.'
