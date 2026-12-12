.PHONY: run build test cover fmt vet check swagger

run: swagger
	go run ./cmd/api

swagger:
	go run ./cmd/swagger

build:
	go build ./...

test:
	go test ./...

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out

fmt:
	gofmt -w .

vet:
	go vet ./...

check: swagger fmt vet test build
