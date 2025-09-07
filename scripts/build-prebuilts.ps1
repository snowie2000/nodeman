param()

$targets = @(
    @{os='windows'; arch='amd64'},
    @{os='linux'; arch='amd64'},
    @{os='linux'; arch='arm64'}
)

foreach ($t in $targets) {
    $dir = "prebuilt/$($t.os)-$($t.arch)"
    if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
    $out = Join-Path $dir 'nodeman-proxy'
    if ($t.os -eq 'windows') { $out += '.exe' }
    Write-Host "Building $($t.os)/$($t.arch) -> $out"
    $env:GOOS = $t.os
    $env:GOARCH = $t.arch
    go build -o $out ./cmd/nodeman-proxy
    if ($LASTEXITCODE -ne 0) { throw "build failed for $($t.os)/$($t.arch)" }
}
