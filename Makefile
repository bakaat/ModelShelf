.PHONY: tools test-api test-web lint versions gates release-prep

TEST_DATABASE_URL ?= postgres://modelshelf:modelshelf@localhost:5432/modelshelf_test?sslmode=disable
export TEST_DATABASE_URL

# Single source for the Go security tool versions (CI runs `make tools`).
GOSEC_VERSION := v2.30.0
GOVULNCHECK_VERSION := v1.11.0

tools:
	go install github.com/securego/gosec/v2/cmd/gosec@$(GOSEC_VERSION)
	go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

test-api:
	cd api && go test ./...

test-web:
	@[ -d web ] || exit 0; cd web && npm test -- --run

lint:
	cd api && test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	cd api && go vet ./... && gosec -quiet ./... && govulncheck ./...
	@[ -d web ] || exit 0; cd web && npm run typecheck && npm run lint && npm audit --omit=dev

versions:
	./scripts/check-version.sh

release-prep:
	./scripts/release-prep.sh

gates: versions lint test-api test-web
