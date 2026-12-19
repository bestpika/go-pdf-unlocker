#requires -Version 7.0
$ErrorActionPreference = 'Stop'
$dist = Join-Path $PSScriptRoot 'dist'
Write-Host "輸出目錄：$dist"
if (!(Test-Path -LiteralPath $dist -PathType Container)) {
    New-Item -ItemType Directory -Path $dist | Out-Null
}

$oldOS, $oldArch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
try {
    $env:CGO_ENABLED = '0'
    foreach ($os in 'windows', 'darwin', 'linux') {
        $env:GOOS = $os
        foreach ($arch in 'amd64', 'arm64') {
            $env:GOARCH = $arch
            $ext = if ($os -eq 'windows') { '.exe' } else { '' }
            $target = Join-Path $dist "go-pdf-unlocker-$os-$arch$ext"
            Write-Host "建置：$target"
            if (Test-Path -LiteralPath $target -PathType Container) {
                throw "輸出位置是目錄：$target"
            }
            go build -C $PSScriptRoot -trimpath -ldflags '-s -w' -o $target .
            if ($LASTEXITCODE -ne 0) {
                throw "建置失敗：$os/$arch"
            }
        }
    }
} finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldOS, $oldArch, $oldCgo
}
