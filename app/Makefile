# ---- variables ---------------------------------------------------------------
APP_NAME   := gohnnect
CMD_PATH   := ./cmd/server
BIN_DIR    := ./bin
BIN        := $(BIN_DIR)/$(APP_NAME)
IMAGE      := $(APP_NAME)
IMAGE_TAG  := latest

GO         := go
GOFLAGS    := -trimpath
LDFLAGS    := -s -w

# ---- default -----------------------------------------------------------------
.PHONY: all
all: build

# ---- build -------------------------------------------------------------------
.PHONY: build
build:
	mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 $(GO) build $(GOFLAGS) -ldflags "$(LDFLAGS)" -o $(BIN) $(CMD_PATH)

# ---- run (local, requires .env or exported env vars) -------------------------
.PHONY: run
run: build
	$(BIN)

# ---- test --------------------------------------------------------------------
.PHONY: test
test:
	$(GO) test ./...

.PHONY: test-verbose
test-verbose:
	$(GO) test -v ./...

# ---- lint / vet --------------------------------------------------------------
.PHONY: vet
vet:
	$(GO) vet ./...

.PHONY: lint
lint:
	@command -v golangci-lint >/dev/null 2>&1 || { echo "golangci-lint not found, skipping"; exit 0; }
	golangci-lint run ./...

# ---- docker ------------------------------------------------------------------
.PHONY: docker-build
docker-build:
	docker build -t $(IMAGE):$(IMAGE_TAG) -f Dockerfile .

.PHONY: docker-run
docker-run:
	docker run --rm --env-file .env -p 8080:8080 $(IMAGE):$(IMAGE_TAG)

# ---- compose -----------------------------------------------------------------
.PHONY: up
up:
	docker compose up -d

.PHONY: down
down:
	docker compose down

.PHONY: rebuild
rebuild:
	docker compose down
	docker compose build --no-cache
	docker compose up -d

.PHONY: logs
logs:
	docker compose logs -f app

.PHONY: ps
ps:
	docker compose ps

# ---- proto -------------------------------------------------------------------
.PHONY: proto
proto:
	@command -v protoc >/dev/null 2>&1 || { echo "protoc not found. Install protoc and protoc-gen-go / protoc-gen-go-grpc."; exit 1; }
	mkdir -p internal/executor/pb
	protoc \
		--go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/java_executor.proto

# ---- clean -------------------------------------------------------------------
.PHONY: clean
clean:
	rm -rf $(BIN_DIR)

# ---- tidy --------------------------------------------------------------------
.PHONY: tidy
tidy:
	$(GO) mod tidy
