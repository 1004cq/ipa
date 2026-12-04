.PHONY: build run clean

build:
	go build -o bin/ipa-server .

run:
	go run .

clean:
	rm -rf bin/
