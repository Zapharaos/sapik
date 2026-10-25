# App
APP ?= sapik-backend
GOOS ?=
TAG ?= v0.0.0
BUILD ?= 0
BUILD_DATE = $(shell date +%FT%T)

# Go variables
GO111MODULE ?= on
GOPROXY ?= "https://proxy.golang.org,direct"
GOSUMDB ?= "sum.golang.org"
CGO_ENABLED ?= 0
GOINSECURE ?=
GONOSUMDB ?=
GO_OPT=GOPROXY=$(GOPROXY) GOINSECURE=$(GOINSECURE) GONOSUMDB=$(GONOSUMDB) GOSUMDB=$(GOSUMDB) GO111MODULE=$(GO111MODULE) CGO_ENABLED=$(CGO_ENABLED) GOOS=$(GOOS)

# Docker
DOCKER_COMPOSE = docker compose
DOCKER_FILE = docker-compose.yml
DOCKER_IMAGE ?= $(APP):$(TAG)

# Build the executable
build:
	$(GO_OPT) go build -a -trimpath -ldflags "-X main.Version=$(TAG)-$(BUILD) -X main.BuildDate=$(BUILD_DATE)" -o bin/$(APP)

run: # Run the executable
	bin/$(APP)

test: # Run the tests
	go test ./...

# Build services
docker-build:
ifeq ($(TAG),v0.0.0)
	$(DOCKER_COMPOSE) -f $(DOCKER_FILE) --progress plain build
else
	$(DOCKER_COMPOSE) -f $(DOCKER_FILE) --progress plain build --build-arg TAG=$(TAG)
endif

# Docker commands
docker-up:
	$(DOCKER_COMPOSE) -f $(DOCKER_FILE) up -d

docker-down:
	$(DOCKER_COMPOSE) -f $(DOCKER_FILE) down

docker-logs:
	$(DOCKER_COMPOSE) -f $(DOCKER_FILE) logs -f

docker-restart:
	$(DOCKER_COMPOSE) -f $(DOCKER_FILE) restart

docker-ps:
	$(DOCKER_COMPOSE) -f $(DOCKER_FILE) ps

# Help command to display usage
help:
	@echo "Usage:"
	@echo "  make build               \- Build Go executable"
	@echo "  make run                 \- Run Go executable"
	@echo "  make test                \- Run the tests"
	@echo ""
	@echo "Docker Commands:"
	@echo "  make docker-build        \- Build Docker services"
	@echo "  make docker-up           \- Start services"
	@echo "  make docker-down         \- Stop services"
	@echo "  make docker-logs         \- View logs"
	@echo "  make docker-restart      \- Restart services"
	@echo "  make docker-ps           \- List services"
