.PHONY: env proto run build test cover fmt vet check swagger integration

run: swagger
	go run ./cmd/api

swagger:
	go run ./cmd/swagger

build:
	go build ./...

test:
	go test ./...

integration:
	@test -n "$$TEST_DATABASE_URL" || (echo "Set TEST_DATABASE_URL"; exit 1)
	go test -count=1 -v ./internal/repository/postgres

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out

fmt:
	gofmt -w .

vet:
	go vet ./...

check: swagger fmt vet test build

proto:
	protoc -I. --go_out=. --go_opt=module=example.com/order-service --go-grpc_out=. --go-grpc_opt=module=example.com/order-service proto/shop.proto
	for f in internal/pb/*.pb.go; do sed -E 's@[[:space:]]*//.*$$@@' "$$f" > "$$f.tmp" && mv "$$f.tmp" "$$f"; done
	gofmt -w internal/pb

env:
	@umask 077; if [ ! -f .env ]; then \
		password=$$(openssl rand -hex 16) && sed -e "s/replace_me/$$password/" -e '/^JWT_SECRET=/d' -e '/^DEMO_USERS=/d' .env.example > .env || exit 1; \
	fi
	@grep -q '^JWT_SECRET=' .env || (key=$$(openssl rand -hex 32) && printf '\nJWT_SECRET=%s\n' "$$key" >> .env)
	@grep -q '^DEMO_USERS=' .env || printf '\nDEMO_USERS=alice:demo1,bob:demo2\n' >> .env
