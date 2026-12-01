.PHONY: build test docker e2e up down

build:
	cd frontend && npm ci && npm run build
	go build -o ../bin/billsplit .
	go build -o ../bin/seed ./cmd/seed/
	go build -o ../bin/e2e-test ./cmd/e2e-test/

test:
	go test ./...

docker:
	cd .. && docker build -t billsplit -f billsplit/Dockerfile .

e2e: docker
	go test -tags e2e -v -count=1 ./e2e/

up:
	docker compose up --build -d
	@echo "Run 'docker compose logs seed' to retrieve the admin invite code."

down:
	docker compose down --remove-orphans --volumes
