APP_NAME    := sacrament_program
BINARY_PATH := bin/$(APP_NAME)
IMAGE       := sacrament-program:latest
REMOTE_USER := cdp
REMOTE_HOST := rosie
REMOTE_DIR  := /home/cdp/docker/$(APP_NAME)

.PHONY: run build test generate deploy ui scan

run: ui
	go run .

build: ui
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o $(BINARY_PATH) .

ui:
	cd web && npm ci && npm run build

test:
	go test ./...

generate:
	go generate ./...

deploy:
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "mkdir -p $(REMOTE_DIR)"
	rsync -avz --exclude '.git' --exclude 'bin' ./ $(REMOTE_USER)@$(REMOTE_HOST):$(REMOTE_DIR)/
	ssh $(REMOTE_USER)@$(REMOTE_HOST) "cd $(REMOTE_DIR) && docker compose up -d --build"

scan:
	docker compose build
	grype $(IMAGE)