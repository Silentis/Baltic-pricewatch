.PHONY: test build build-windows build-linux vet

test:
	go test ./...

vet:
	go vet ./...

build:
	go build -trimpath -ldflags='-s -w' -o pricewatch ./cmd/pricewatch

build-windows:
	GOOS=windows GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o pricewatch.exe ./cmd/pricewatch

build-linux:
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o pricewatch-linux ./cmd/pricewatch
