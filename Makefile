# Comandi di sviluppo di Regia. Richiede Go, pnpm e i binari di Postgres (>= 16; il pacchetto usa la 18).
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo sconosciuto)
LDFLAGS := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT)
DATA    ?= ./data
GO_LICENSES ?= github.com/google/go-licenses/v2@v2.0.1
# Linter Go: go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
GOLANGCI_VERSION ?= v2.16.0
GOLANGCI ?= golangci-lint
# Lunghezza e complessità delle funzioni si controllano solo sul codice cambiato da questo riferimento.
LINT_BASE ?= origin/main

.PHONY: all web build build-dev e2e test test-race vet lint fmt-check check run seed licenses licenses-report docker doctor backup ci clean schema schema-check openapi openapi-check docs

all: web build

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

# Binario di produzione: senza gli strumenti di sviluppo e di misura (internal/devtools, internal/bench).
build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/regia ./cmd/regia

# Binario di sviluppo: con il tag devtools ha i finti connettori, il fornitore AI finto e i comandi
# «regia dev» e «regia bench». Serve a e2e, dati di prova e misure; non va mai in produzione.
build-dev:
	CGO_ENABLED=0 go build -tags devtools -trimpath -ldflags "$(LDFLAGS)" -o bin/regia-dev ./cmd/regia

# Test end-to-end: ricompila il frontend e il binario di sviluppo (make build-dev da solo non ricompila
# il frontend: test contro un'interfaccia vecchia danno falsi errori) e poi esegue Playwright.
# Porta del server di prova: E2E_PORT (8140-8149).
e2e: web build-dev
	cd web && E2E_BIN=bin/regia-dev pnpm e2e

# Catalogo dello schema su un cluster PostgreSQL 16 temporaneo.
schema:
	go run ./scripts/schema

schema-check:
	go run ./scripts/schema -check

# Descrizione OpenAPI generata dal codice dei gestori, un file per area di internal/api.
openapi:
	go run ./scripts/openapi

openapi-check:
	go run ./scripts/openapi -check

# Documentazione navigabile dei pacchetti Go in bin/docs/index.html (solo parsing, qualche secondo).
docs:
	go run ./scripts/godocs

vet:
	go test -count=1 -run ^TestEnvironmentAccess$$ ./internal/platform/config
	go test -count=1 -run ^TestConfigurationManual$$ ./internal/platform/config/internal/gendoc
	go vet ./...
	go vet -tags devtools ./...
	cd web && pnpm typecheck
	node scripts/check-contrast.mjs --quiet
	node scripts/check-comments.mjs
	node scripts/check-migrations.mjs

# Formattazione: gofmt per Go, Prettier per web/ e scripts/.
fmt-check:
	@out=$$(gofmt -l ./cmd ./internal ./migrations ./scripts/structure ./scripts/schema ./scripts/openapi ./scripts/godocs); if [ -n "$$out" ]; then echo "Da formattare con gofmt:"; echo "$$out"; exit 1; fi
	cd web && pnpm -s format:check

# Linter: tutto il codice Go per i difetti (golangci-lint), il codice cambiato per lunghezza e complessità
# delle funzioni, il web con oxlint (gli avvisi hanno una soglia che può solo scendere); niente SQL nuovo
# in internal/api (scripts/check-api-sql.mjs, con l'elenco dei file lasciati e il loro massimo).
lint:
	go run ./scripts/structure -check -base "$(LINT_BASE)"
	node scripts/check-api-sql.mjs --quiet
	$(GOLANGCI) run --build-tags devtools --disable funlen,gocyclo ./...
	$(GOLANGCI) run --build-tags devtools --enable-only funlen,gocyclo --new-from-rev=$(LINT_BASE) ./...
	cd web && pnpm -s lint

# Prima di ogni commit (AGENTS.md): formattazione, linter, tipi, contrasti, prove unitarie del web e cataloghi.
check: fmt-check lint vet
	cd web && pnpm test

# Le prove usano i finti connettori e il fornitore AI finto: servono sempre -tags devtools.
# In locale le prove d'integrazione (internal/itest) girano senza -race: con il controllo delle
# corse sono circa 7 volte più lente. Il controllo completo lo fa la CI (make test-race).
test:
	go test -tags devtools -race -count=1 $$(go list ./... | grep -v '/internal/itest$$')
	go test -tags devtools -count=1 -timeout 30m ./internal/itest
	cd web && pnpm test

# Tutti i test Go con il controllo delle corse, come in CI.
test-race:
	go test -tags devtools -race -count=1 -timeout 30m ./...
	cd web && pnpm test

run: build-dev
	./bin/regia-dev serve --data $(DATA) --dev --http 127.0.0.1:8080

# Crea i tenant di prova (vedi scripts/dev-seed.sh).
seed: build-dev
	DATA=$(DATA) M=./bin/regia-dev ./scripts/dev-seed.sh

licenses:
	go run $(GO_LICENSES) check ./... --ignore regia --disallowed_types=forbidden,restricted,unknown
	cd web && node ../scripts/check-npm-licenses.mjs

# Elenco delle dipendenze con le licenze (docs/license.md).
licenses-report:
	GO_LICENSES=$(GO_LICENSES) node scripts/licenses-report.mjs > docs/dependency-licenses.md

# Controlli e backup dell'istanza locale (docs/operations.md).
doctor: build
	./bin/regia doctor --data $(DATA)

backup: build
	./bin/regia backup --data $(DATA)

# Gli stessi passi della CI (.github/workflows/ci.yml), tranne l'immagine Docker.
ci: web fmt-check lint vet test-race build licenses

docker:
	docker build -f deploy/Dockerfile --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) -t regia:$(VERSION) .

clean:
	rm -rf bin internal/webui/dist/app
