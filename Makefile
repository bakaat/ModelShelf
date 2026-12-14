.PHONY: test-api test-web lint gates

TEST_DATABASE_URL ?= postgres://modelshelf:modelshelf@localhost:5432/modelshelf_test?sslmode=disable
export TEST_DATABASE_URL

test-api:
	cd api && go test ./...

test-web:
	@[ -d web ] || exit 0; cd web && npm test -- --run

lint:
	cd api && test -z "$$(gofmt -l .)" || { gofmt -l .; exit 1; }
	cd api && go vet ./... && gosec -quiet ./... && govulncheck ./...
	@[ -d web ] || exit 0; cd web && npm run typecheck && npm run lint

gates: lint test-api test-web
