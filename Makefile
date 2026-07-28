.PHONY: migrate-up migrate-up-one migrate-up-to migrate-status migrate-version migrate-validate migrate-down migrate-down-to migrate-redo migrate-create

migrate-up:
	go run ./cmd/migrate up

migrate-up-one:
	go run ./cmd/migrate up-by-one

migrate-up-to:
	@test -n "$(version)" || (echo "usage: make migrate-up-to version=78" >&2; exit 2)
	go run ./cmd/migrate up-to "$(version)"

migrate-status:
	go run ./cmd/migrate status

migrate-version:
	go run ./cmd/migrate version

migrate-validate:
	go run ./cmd/migrate validate

migrate-down:
	go run ./cmd/migrate down

migrate-down-to:
	@test -n "$(version)" || (echo "usage: make migrate-down-to version=77" >&2; exit 2)
	go run ./cmd/migrate down-to "$(version)"

migrate-redo:
	go run ./cmd/migrate redo

migrate-create:
	@test -n "$(name)" || (echo "usage: make migrate-create name=add_example" >&2; exit 2)
	go run ./cmd/migrate create "$(name)"
