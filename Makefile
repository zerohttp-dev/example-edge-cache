.DEFAULT_GOAL := help

.PHONY: help dev audit cover cover-html fmt lint pre-commit run run-origin redis test integration bench tidy update-deps docker-build compose-up compose-down

GOTESTSUM := go run gotest.tools/gotestsum@v1.13.0 -f testname -- ./... -race -count=1
TESTFLAGS := -shuffle=on
COVERFLAGS := -covermode=atomic
GOLANGCI_LINT := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK := go run golang.org/x/vuln/cmd/govulncheck@v1.11.0

help:
	@echo "make dev"
	@echo "	setup development environment"
	@echo "make audit"
	@echo "	conduct quality checks"
	@echo "make cover"
	@echo "	generate coverage report"
	@echo "make cover-html"
	@echo "	generate coverage HTML report"
	@echo "make fmt"
	@echo "	fix code format issues"
	@echo "make lint"
	@echo "	run lint checks"
	@echo "make pre-commit"
	@echo "	run pre-commit hooks"
	@echo "make run"
	@echo "	run the edge with config.example.toml"
	@echo "make run-origin"
	@echo "	run the demo origin on :8081"
	@echo "make redis"
	@echo "	run Redis on :6379"
	@echo "make test"
	@echo "	run all tests"
	@echo "make integration"
	@echo "	run integration tests (requires Docker)"
	@echo "make bench"
	@echo "	run all benchmarks"
	@echo "make tidy"
	@echo "	clean and tidy dependencies"
	@echo "make update-deps"
	@echo "	update dependencies"
	@echo "make docker-build"
	@echo "	build docker image"
	@echo "make compose-up"
	@echo "	run the edge, origin, and Redis in Docker"
	@echo "make compose-down"
	@echo "	stop the compose stack"

check-pre-commit:
ifeq (, $(shell which pre-commit))
	$(error "pre-commit not in $(PATH), pre-commit (https://pre-commit.com) is required")
endif

dev: check-pre-commit
	pre-commit install

audit:
	go mod verify
	$(GOVULNCHECK) ./...

cover:
	$(GOTESTSUM) $(TESTFLAGS) $(COVERFLAGS)

cover-html:
	$(GOTESTSUM) $(TESTFLAGS) $(COVERFLAGS) -coverprofile=coverage.out
	go tool cover -html=coverage.out

fmt:
	$(GOLANGCI_LINT) fmt

lint:
	$(GOLANGCI_LINT) run

pre-commit: check-pre-commit
	pre-commit run --all-files

run:
	go run ./cmd/edge --config config.example.toml

run-origin:
	go run ./cmd/origin --bind-addr :8081 --name origin

redis:
	docker run --rm -p 6379:6379 redis:8-alpine

test:
	$(GOTESTSUM) $(TESTFLAGS)

integration:
	TESTCONTAINERS_RYUK_DISABLED=true go test -tags=integration -race -count=1 ./integration/...

bench:
	go test -bench=. -benchmem -run=^$$ ./...

tidy:
	go mod tidy -v

update-deps: tidy
	go get -u ./...

docker-build:
	docker build -t zerohttp-edge-cache .

compose-up:
	docker compose up --build

compose-down:
	docker compose down
