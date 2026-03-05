BIN=bin/scraper

.PHONY: run build tidy clean

run:
	go run ./cmd/scraper

build:
	go build -o $(BIN) ./cmd/scraper

tidy:
	go mod tidy

clean:
	rm -rf bin data