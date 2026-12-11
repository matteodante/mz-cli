BINARY := mz

.PHONY: build test fmt clean

build:
	go build -trimpath -ldflags="-s -w" -o $(BINARY) ./cmd/mz

test:
	go test -v ./...

fmt:
	gofmt -w .

clean:
	rm -f $(BINARY) $(BINARY).exe
