.PHONY: build run clean test install

build:
	go build -ldflags="-s -w" -o microclaw ./cmd/

run: build
	./microclaw gateway

clean:
	rm -f microclaw

test:
	go test ./...

install: build
	cp microclaw /usr/local/bin/

size: build
	@echo "Binary size: $$(ls -lh microclaw | awk '{print $$5}')"
	@echo "Source lines: $$(find . -name '*.go' | xargs wc -l | tail -1)"
