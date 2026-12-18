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

.PHONY: all web build e2e test test-race vet lint fmt-check check run seed licenses licenses-report docker doctor backup ci clean

all: web build

web:
	cd web && pnpm install --frozen-lockfile && pnpm build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/regia ./cmd/regia

# Test end-to-end: ricompila il frontend e il binario (make build da solo non ricompila il frontend:
# test contro un'interfaccia vecchia danno falsi errori) e poi esegue Playwright.
# Porta del server di prova: E2E_PORT (8140-8149).
e2e: web build
	cd web && pnpm e2e

vet:
	go vet ./...
	cd web && pnpm typecheck
	node scripts/check-contrast.mjs --quiet

# Formattazione: gofmt per Go, Prettier per web/ e scripts/.
fmt-check:
	@out=$$(gofmt -l ./cmd ./internal ./migrations); if [ -n "$$out" ]; then echo "Da formattare con gofmt:"; echo "$$out"; exit 1; fi
	cd web && pnpm -s format:check

# Linter: tutto il codice Go per i difetti (golangci-lint), il codice cambiato per lunghezza e complessità
# delle funzioni, il web con oxlint (gli avvisi hanno una soglia che può solo scendere); niente SQL nuovo
# in internal/api (scripts/check-api-sql.mjs, con l'elenco dei file lasciati e il loro massimo).
lint:
	node scripts/check-api-sql.mjs --quiet
	$(GOLANGCI) run --disable funlen,gocyclo ./...
	$(GOLANGCI) run --enable-only funlen,gocyclo --new-from-rev=$(LINT_BASE) ./...
	cd web && pnpm -s lint

# Prima di ogni commit (AGENTS.md): formattazione, linter, tipi, contrasti, prove unitarie del web e cataloghi.
check: fmt-check lint vet
	cd web && pnpm test

# In locale le prove d'integrazione (internal/itest) girano senza -race: con il controllo delle
# corse sono circa 7 volte più lente. Il controllo completo lo fa la CI (make test-race).
test:
	go test -race -count=1 $$(go list ./... | grep -v '/internal/itest$$')
	go test -count=1 -timeout 30m ./internal/itest
	cd web && pnpm test

# Tutti i test Go con il controllo delle corse, come in CI.
test-race:
	go test -race -count=1 -timeout 30m ./...
	cd web && pnpm test

run: build
	./bin/regia serve --data $(DATA) --dev --http 127.0.0.1:8080

# Crea i tenant di prova (vedi scripts/dev-seed.sh).
seed: build
	DATA=$(DATA) ./scripts/dev-seed.sh

licenses:
	go run $(GO_LICENSES) check ./... --ignore regia --disallowed_types=forbidden,restricted,unknown
	cd web && node ../scripts/check-npm-licenses.mjs

# Elenco delle dipendenze con le licenze (docs/licenza.md).
licenses-report:
	GO_LICENSES=$(GO_LICENSES) node scripts/licenses-report.mjs > docs/licenze-dipendenze.md

# Controlli e backup dell'istanza locale (docs/operativo.md).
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
