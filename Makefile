.PHONY: all build build-ui test clean demo

BINARY_NAME=blindspot

all: build-ui build

build-ui:
	cd ui && npm install && npm run build

build:
	go build -o $(BINARY_NAME) ./cmd/blindspot/

test:
	go test -v ./...

clean:
	rm -f $(BINARY_NAME)
	rm -rf internal/web/dist

demo: build
	./$(BINARY_NAME) analyze --file testdata/order_handler.go --func ProcessOrder --serve

demo-deterministic: build
	./$(BINARY_NAME) analyze --file testdata/order_handler.go --func ProcessOrder --disable-llm --serve
