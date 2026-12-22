# Own gateway/Valkey containers only; no user database or credentials.
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$false
$root=$PSScriptRoot
$image='hgw-acceptance-smoke-final-20261220-gateway'
$name='hgw-acceptance-runtime'
$results=[Collections.Generic.List[object]]::new()
$client=[Net.Http.HttpClient]::new()
$client.Timeout=[TimeSpan]::FromSeconds(4)
function Probe($base,$path,$expected) {
    $response=$client.GetAsync($base+$path).GetAwaiter().GetResult()
    $status=[int]$response.StatusCode
    $body=$response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
    $response.Dispose()
    $results.Add(@{path=$path;status=$status;expected=$expected;body=$body})
    if($status -ne $expected){throw "Unexpected HTTP status for $path : $status"}
}
try {
    & docker run -d --name $name --network hgw-acceptance-20261220 -p 127.0.0.1:18982:8081 -p 127.0.0.1:18983:8080 -e GATEWAY_MODE=disabled -e GATEWAY_ADDR=0.0.0.0:8080 -e GATEWAY_MANAGEMENT_ADDR=0.0.0.0:8081 -e GATEWAY_VALKEY_URL=redis://valkey:6379/0 $image | Out-Null
    if($LASTEXITCODE -ne 0){throw 'runtime creation failed'}
    Start-Sleep -Milliseconds 700
    Probe 'http://127.0.0.1:18982' '/readyz' 200
    Probe 'http://127.0.0.1:18983' '/admin/v1/tenant' 404
    Probe 'http://127.0.0.1:18983' '/metrics' 404
    & docker pause hgw-acceptance-valkey | Out-Null
    if($LASTEXITCODE -ne 0){throw 'pause failed'}
    Probe 'http://127.0.0.1:18982' '/readyz' 503
    Probe 'http://127.0.0.1:18982' '/healthz' 200
    & docker unpause hgw-acceptance-valkey | Out-Null
    if($LASTEXITCODE -ne 0){throw 'recovery failed'}
    Start-Sleep -Milliseconds 700
    Probe 'http://127.0.0.1:18982' '/readyz' 200
    & docker stop --time 15 $name | Out-Null
    if($LASTEXITCODE -ne 0){throw 'gateway stop failed'}
    $exitCode=& docker inspect --format '{{.State.ExitCode}}' $name
    if($LASTEXITCODE -ne 0 -or $exitCode -ne '0'){throw 'gateway did not exit cleanly'}
    $results.Add(@{scenario='SIGTERM graceful process shutdown';exit_code=$exitCode})
    & docker run --rm --name hgw-acceptance-startup-failure --network hgw-acceptance-20261220 -e GATEWAY_MODE=disabled -e GATEWAY_VALKEY_URL=redis://127.0.0.1:1/0 $image *> (Join-Path $root 'startup-failure.log')
    $startupExit=$LASTEXITCODE
    if($startupExit -ne 1){throw "bad dependency startup exit=$startupExit"}
    $results.Add(@{scenario='unavailable required cache startup rejected';exit_code=$startupExit})
    $results | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $root 'runtime.json')
}
finally {
    $paused=& docker inspect --format '{{.State.Paused}}' hgw-acceptance-valkey
    if($paused -eq 'true'){ & docker unpause hgw-acceptance-valkey | Out-Null }
    & docker logs $name *> (Join-Path $root 'runtime.log')
    $running=& docker inspect --format '{{.State.Running}}' $name
    if($running -eq 'true'){ & docker stop --time 15 $name | Out-Null }
    $running=& docker inspect --format '{{.State.Running}}' $name
    if($LASTEXITCODE -eq 0 -and $running -eq 'false'){ & docker rm $name | Out-Null }
    else { Write-Warning 'Runtime container retained: shutdown not verified' }
    $client.Dispose()
}
