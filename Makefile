.PHONY: fmt test vet check release

VERSION ?=

fmt:
	gofmt -w .

test:
	go test ./... -count=1 -cover
	@if [ "$$(go env CGO_ENABLED)" = "1" ]; then go test ./... -count=1 -race; else echo "CGO is disabled; skipping race test"; fi

vet:
	go vet ./...

check: fmt vet test

release:
	@if [ -z "$(VERSION)" ]; then echo "VERSION is required, for example: make release VERSION=v0.1.0"; exit 1; fi
	./scripts/release.sh "$(VERSION)"
