APP := cs2-demo-reviewer

.PHONY: run build test vet fmt-check check docker-up docker-watch docker-down clean

run:
	go run ./cmd/server

build:
	mkdir -p bin
	go build -buildvcs=false -trimpath -o bin/$(APP) ./cmd/server
	go build -buildvcs=false -trimpath -o bin/cs2-analyze ./cmd/analyze
	go build -buildvcs=false -trimpath -o bin/cs2-evaluate ./cmd/evaluate
	go build -buildvcs=false -trimpath -o bin/cs2-regression ./cmd/regression

test:
	go test ./...

vet:
	go vet ./...

fmt-check:
	@test -z "$$(gofmt -l .)" || (echo "Run gofmt on:"; gofmt -l .; exit 1)

check: fmt-check test vet
	docker version >/dev/null 2>&1 || true
	node --check web/static/app.js

docker-up:
	docker compose up --build

docker-watch:
	docker compose -f docker-compose.yml -f docker-compose.watch.yml up --build

docker-down:
	docker compose down

clean:
	rm -rf bin coverage.out
