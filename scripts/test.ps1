$ErrorActionPreference = "Stop"

gofmt -w .
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

go vet ./...
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

go test ./... -count=1 -cover
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$cgo = go env CGO_ENABLED
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
if ($cgo -eq "1") {
    go test ./... -count=1 -race
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} else {
    Write-Host "CGO is disabled; skipping race test"
}
