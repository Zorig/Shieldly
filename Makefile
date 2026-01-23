.PHONY: up down migrate sqlc test build clean e2e seed loadtest

up:
	docker compose up -d

down:
	docker compose down

migrate:
	@for f in db/migrations/*.sql; do \
		docker compose exec -T postgres psql -U dlp -d dlp -v ON_ERROR_STOP=1 -f - < $$f; \
	done

sqlc:
	sqlc generate

test:
	go test ./...

build:
	go build -o bin/dlpapi ./cmd/dlpapi

clean:
	rm -rf bin

e2e:
	./scripts/e2e.sh

seed:
	./scripts/seed_local.sh

loadtest:
	k6 run ./scripts/loadtest.js
