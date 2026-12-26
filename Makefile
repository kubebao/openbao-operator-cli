.PHONY: install lint lint-fix test check build dist release-dist release-check verify-dist verify-homebrew vulncheck licenses check-licenses secret-scan check-workflows check-terminal

GOLANGCI_LINT = go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0
GITLEAKS = go run github.com/zricethezav/gitleaks/v8@v8.30.1

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT ?= $(shell git rev-parse --verify HEAD 2>/dev/null || echo unknown)
BUILDINFO = github.com/kubebao/openbao-operator-cli/internal/buildinfo
LDFLAGS = -s -w -X $(BUILDINFO).Version=$(VERSION) -X $(BUILDINFO).Commit=$(COMMIT)
DIST_VERSION ?= 0.0.0-dev
DIST_DIR ?= dist

install:
	go mod download

lint:
	$(GOLANGCI_LINT) run ./...

secret-scan:
	$(GITLEAKS) git --no-banner --redact=100 --log-opts="--all" --gitleaks-ignore-path=.gitleaksignore .

check-workflows:
	go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12

lint-fix:
	$(GOLANGCI_LINT) fmt ./...
	$(GOLANGCI_LINT) run --fix ./...

test:
	go test -race ./...

check: lint test check-terminal check-workflows check-reference

.PHONY: generate-reference check-reference
REFERENCE = go test ./internal/cli -run '^TestCommandReference$$' -count=1 -args -reference-output

generate-reference:
	$(REFERENCE) "$(CURDIR)/docs/commands.md"

check-reference:
	@scratch=$$(mktemp) && trap 'rm -f "$$scratch"' EXIT && \
		$(REFERENCE) "$$scratch" && diff -u docs/commands.md "$$scratch"

.PHONY: check-consumer
check-consumer: export GOWORK = off
check-consumer: build check-licenses
	go mod tidy -diff
	go mod verify
	python3 -B scripts/check_consumer.py bin/kubebao

check-terminal: build
	python3 scripts/check_terminal.py bin/kubebao

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/kubebao ./cmd/kubebao

dist:
	./scripts/dist.sh snapshot "$(DIST_VERSION)"

release-dist:
	./scripts/dist.sh release

release-check:
	./scripts/release-tool.sh goreleaser check
	python3 -m unittest discover -s scripts -p 'test_*.py'

verify-dist:
	python3 scripts/verify_dist.py "$(DIST_DIR)" --smoke --krew --source-build

verify-homebrew:
	python3 scripts/verify_homebrew.py "$(DIST_DIR)"

vulncheck:
	go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...

licenses:
	./scripts/third-party-licenses.sh

check-licenses:
	@scratch=$$(mktemp) && trap 'rm -f "$$scratch"' EXIT && \
		./scripts/third-party-licenses.sh "$$scratch" && \
		diff -u THIRD_PARTY_LICENSES "$$scratch"
