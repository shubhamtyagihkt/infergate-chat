.PHONY: build run
build:
	go build -o bin/infergate-chat .
run: build
	./bin/infergate-chat
