.PHONY: build run test slt
build:
	go build -o bin/infergate-chat .
run: build
	./bin/infergate-chat
test:
	go test -race -count=1 ./...
slt:
	cd slt && GOPRIVATE=go.versusclub.in go test -count=1 -v ./...
