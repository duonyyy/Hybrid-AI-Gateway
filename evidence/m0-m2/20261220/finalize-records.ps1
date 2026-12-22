# Integration-owner metadata update, gated on completed verification commands.
$ErrorActionPreference='Stop'
$base='evidence/m0-m2/20261220'
$required=@('linux-environment','linux-format','linux-make-check','linux-unit','linux-race','linux-integration-serial','linux-vuln')
$commands=@()
foreach($name in $required){
 $code=[int](Get-Content "$base/verified/$name.exit" -Raw)
 if($code -ne 0){throw "Cannot finalize: $name exit $code"}
 $raw=(Get-Content "$base/verified/$name.command" -Raw).Trim()
 $argv=if($name -eq 'linux-environment'){@('sh','-c','go version; gcc --version; uname -a; go env CGO_ENABLED; cat /etc/os-release')}elseif($name -eq 'linux-format'){@('sh','-c','test -z "$(gofmt -l cmd internal tests migrations)"')}else{@($raw -split ' ')}
 $commands+=@{command=$argv;reproduce_script='linux-checks.sh';exit_code=$code;environment='Linux amd64; Go 1.26.12; GCC/CGO; PostgreSQL 16.15; Valkey 8.1.3';start_utc=(Get-Content "$base/verified/$name.started" -Raw).Trim();end_utc=(Get-Content "$base/verified/$name.finished" -Raw).Trim();log="verified/$name.log"}
}
$native=@(Get-Content "$base/verified-native/commands.json" -Raw|ConvertFrom-Json)
foreach($record in $native){if($record.exit_code -ne 0){throw 'Native checks not successful'};$commands+=@{command=$record.command;exit_code=$record.exit_code;environment='Windows amd64; Go 1.26.12';start_utc=$record.start_utc;end_utc=$record.end_utc;log='verified-native/'+$record.log}}
if($native.Count -ne 4){throw 'Native checks incomplete'}
foreach($name in @('compose-final','runtime-check','postgres-final')){if([int](Get-Content "$base/$name.exit" -Raw) -ne 0){throw "$name failed"}}
$pgRun=(Get-Content evidence/local/postgres/latest.txt -Raw).Trim()
$pg=Get-Content "evidence/local/postgres/$pgRun/result.json" -Raw|ConvertFrom-Json
if($pg.exit_code -ne 0 -or $pg.cleanup -ne 'removed'){throw 'PostgreSQL runner/cleanup not verified'}
Copy-Item "evidence/local/postgres/$pgRun/result.json" "$base/postgres-result.json"
$commands+=@{command='pwsh -NoProfile -File tests/integration/run-m2-postgres.ps1';exit_code=0;environment='Windows amd64; PostgreSQL 18.6; Go 1.26.12';log='postgres-final.log';runner_evidence="evidence/local/postgres/$pgRun"}
$commands+=@{command='COMPOSE_PROJECT_NAME=hgw-acceptance-smoke-final-20261220 GATEWAY_PORT=18980 GATEWAY_MANAGEMENT_PORT=18981 bash deploy/docker/smoke.sh';exit_code=0;environment='Docker Desktop 24.0.7; Compose 2.23.3; Go 1.26.12 image';log='compose-final.log'}
$commands+=@{command='pwsh -NoProfile -File evidence/m0-m2/20261220/runtime-check.ps1';exit_code=0;environment='Docker isolated network; final gateway image; Valkey 8.1.3';log='runtime-check.log';observations='runtime.json'}
$hashes=@();foreach($p in (& rg --files cmd internal tests migrations queries api deploy .github -g '!**/testdata/*.py')){if(Test-Path -LiteralPath $p -PathType Leaf){$hashes+=@{path=$p.Replace('\','/');sha256=(Get-FileHash -LiteralPath $p -Algorithm SHA256).Hash}}};foreach($p in @('go.mod','go.sum','Dockerfile','compose.yaml','Makefile')){$hashes+=@{path=$p;sha256=(Get-FileHash -LiteralPath $p -Algorithm SHA256).Hash}}
$hashes|ConvertTo-Json -Depth 4|Set-Content "$base/source-hashes.json"
@{head=(& git rev-parse HEAD);branch=(& git branch --show-current);scope='M0-M2 working patch; baseline FRONTEND_PLAN.md untouched';commands=$commands;native_race=@{exit_code=2;reason='CGO disabled/no native compiler; Linux race and full integration race passed';log='native-race.log'};hosted_ci='NOT_RUN; no commit/push authorized';independent_review='BLOCKED; self-review is not independent';source_hashes='source-hashes.json'}|ConvertTo-Json -Depth 8|Set-Content "$base/commands.json"
& "$PSScriptRoot/map-requirements.ps1"
$records=Get-Content "$base/requirements.json" -Raw|ConvertFrom-Json
$matrix=Get-Content TRACEABILITY_MATRIX.json -Raw|ConvertFrom-Json
foreach($r in $matrix.requirements|Where-Object milestone -in M0,M1,M2){
 $record=$records|Where-Object id -eq $r.id
 $flags=@('VERIFIED_SOURCE','VERIFIED_TEST');if($r.task -notin @('M0-T04','M1-T01')){$flags+='VERIFIED_RUNTIME'}
 $record.verification=$flags
 $r|Add-Member -Force NoteProperty current_verification $flags
 $r|Add-Member -Force NoteProperty current_evidence @("$base/REPORT.md","$base/commands.json","$base/requirements.json")
 $r|Add-Member -Force NoteProperty remaining_gate $record.remaining_gate
 if($r.milestone -eq 'M0'){$r.implementation_locations=$record.source_and_callers;$r.tests=$record.tests;$r.evidence=@("$base/commands.json");$r.status=if($r.task -eq 'M0-T04'){'BLOCKED'}else{'IMPLEMENTED_UNVERIFIED'}}
}
foreach($task in $matrix.tasks|Where-Object milestone -in M0,M1,M2){if($task.milestone -eq 'M0'){$task.status=if($task.id -eq 'M0-T04'){'BLOCKED'}else{'IMPLEMENTED_UNVERIFIED'}};$task|Add-Member -Force NoteProperty current_evidence "$base/REPORT.md"}
$records|ConvertTo-Json -Depth 10|Set-Content "$base/requirements.json"
$matrix.artifact_type='IMPLEMENTED_M0_M2_WITH_PRESERVED_FUTURE_SPECIFICATIONS'
$matrix|ConvertTo-Json -Depth 100|Set-Content TRACEABILITY_MATRIX.json
$manifest=Get-Content FILE_MANIFEST.json -Raw|ConvertFrom-Json
foreach($entry in $manifest.files|Where-Object path -eq 'migrations/migrations.go'){$entry.purpose='Embed implemented M0-M2 migrations, including foundation backfill';$entry.task_requirement_context=@('GW-M0-T02-R02','GW-M2-T01-R02')}
$paths=@('api/openapi/admin-m2.yaml','tests/contract/admin/contract_test.go','tests/contract/admin/generate.go','internal/platform/cache/bounds_test.go','tests/integration/quickstart_test.go','evidence/m0/REPORT.md',"$base/changes.json")
$paths+=@(Get-ChildItem -LiteralPath $base -File|Where-Object Extension -in '.md','.json','.ps1','.sh'|ForEach-Object {$base+'/'+$_.Name})
foreach($path in $paths|Select-Object -Unique){if($manifest.files.path -contains $path){continue};$isM2=$path -like '*admin*';$manifest.files+=@{path=$path;planned_owner=if($isM2){'M2-T03'}elseif($path -like '*platform/cache/*'){'M0-T02'}else{'M0-T04'};status='IMPLEMENTED_UNVERIFIED';empty=$false;ownership='PROPOSED';level='L2_STANDARD';milestone=if($isM2){'M2'}else{'M0'};purpose=if($isM2){'M2-only HTTP contract generation, validation and redaction fixtures'}else{'M0-M2 acceptance implementation, regression or scoped evidence'};scaffold_only=$false;implementation_status_source='TRACEABILITY_MATRIX.json';verification_expectations='See evidence/m0-m2/20261220/REPORT.md and commands.json; no independent acceptance implied'}}
$manifest|ConvertTo-Json -Depth 100|Set-Content FILE_MANIFEST.json
$changes=@();foreach($p in (& git diff --name-only)){$changes+=@{path=$p;action='modified'}};foreach($p in (& git ls-files --others --exclude-standard)){if($p -ne 'FRONTEND_PLAN.md'){$changes+=@{path=$p;action='added'}}};if($changes.path -notcontains "$base/changes.json"){$changes+=@{path="$base/changes.json";action='added'}};@{baseline_preserved=@('FRONTEND_PLAN.md');deleted=@();files=$changes}|ConvertTo-Json -Depth 5|Set-Content "$base/changes.json"
Write-Output "Finalized $($records.Count) requirements; no COMPLETED_VERIFIED promotion."
