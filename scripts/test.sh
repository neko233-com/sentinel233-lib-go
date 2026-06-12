#!/usr/bin/env sh
set -eu

gofmt -w .
go vet ./...
go test ./... -count=1 -cover
if [ "$(go env CGO_ENABLED)" = "1" ]; then
  go test ./... -count=1 -race
else
  echo "CGO is disabled; skipping race test"
fi
