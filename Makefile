GO ?= go
GOFLAGS := -mod=mod
BACKEND_DIR := backend
BIN_DIR := .bin
SERVER_BIN := $(BIN_DIR)/pathshala-server
PID_FILE := $(BIN_DIR)/pathshala-server.pid
LOG_FILE := $(BIN_DIR)/pathshala-server.log
CONTRACTS_DIR := contracts
GO_SOURCES := $(shell find $(BACKEND_DIR) -name '*.go')
PORT ?= 8080
ADDR ?= :$(PORT)

.PHONY: build test run-server stop-server restart-server

build: $(SERVER_BIN)

$(SERVER_BIN): $(GO_SOURCES) $(BACKEND_DIR)/go.mod $(BACKEND_DIR)/go.sum
	mkdir -p $(BIN_DIR)
	cd $(BACKEND_DIR) && GOFLAGS=$(GOFLAGS) $(GO) build -o ../$(SERVER_BIN) ./cmd/server

test:
	cd $(BACKEND_DIR) && GOFLAGS=$(GOFLAGS) $(GO) test ./...

run-server: build
	@if [ -f $(PID_FILE) ] && kill -0 $$(cat $(PID_FILE)) 2>/dev/null; then \
		echo "server already running (pid $$(cat $(PID_FILE)))"; exit 1; \
	fi
	$(SERVER_BIN) -contracts $(CONTRACTS_DIR) -addr $(ADDR) > $(LOG_FILE) 2>&1 </dev/null & echo $$! > $(PID_FILE)
	@if command -v curl >/dev/null 2>&1; then \
		for i in $$(seq 1 40); do \
			curl -sf http://127.0.0.1:$(PORT)/api/health >/dev/null 2>&1 && break; \
			sleep 0.1; \
		done; \
	else \
		sleep 1; \
	fi
	@echo "server started (pid $$(cat $(PID_FILE))), log: $(LOG_FILE)"

stop-server:
	@if [ -f $(PID_FILE) ]; then \
		pid=$$(cat $(PID_FILE)); \
		if kill -0 $$pid 2>/dev/null; then \
			case "$$(ps -p $$pid -o args=)" in \
				*pathshala-server*) kill $$pid ;; \
				*) echo "pid $$pid is not pathshala-server" ;; \
			esac; \
			for i in $$(seq 1 40); do kill -0 $$pid 2>/dev/null || break; sleep 0.1; done; \
			kill -9 $$pid 2>/dev/null || true; \
		fi; \
		rm -f $(PID_FILE); \
		echo "server stopped"; \
	else \
		echo "server not running"; \
	fi

restart-server:
	@$(MAKE) stop-server
	@$(MAKE) run-server PORT=$(PORT) ADDR=$(ADDR)
