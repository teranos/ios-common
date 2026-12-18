.PHONY: test
test:
	go vet ./...
	go test ./...

bootstrap.zip: go.mod go.sum $(wildcard *.go)
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -tags lambda.norpc -trimpath -ldflags=-s -o bootstrap .
	rm -f $@ && zip -q -X $@ bootstrap && rm bootstrap
