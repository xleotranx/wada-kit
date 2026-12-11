# The gate for a change to the kit: lifetime vet, lint, then the tests under
# the race detector and once more without cgo.
.PHONY: check vet lint test test-nocgo consumer

check: vet lint test test-nocgo consumer

vet:
	go tool mygo vet .

lint:
	GOTOOLCHAIN=$$(go env GOVERSION) go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run

test:
	go test -race ./...

test-nocgo:
	CGO_ENABLED=0 go test ./...

consumer:
	bash scripts/check-new-app.sh
	bash scripts/check-consumer.sh
