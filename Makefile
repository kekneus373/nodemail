all: test build

test:
	nix-shell -p go --run 'go test ./...'

build:
	nix-shell -p go --run 'CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/nodemail ./cmd/nodemail'

build-linux:
	nix-shell -p go --run 'mkdir -p dist && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/nodemail-linux-amd64 ./cmd/nodemail'

build-windows:
	nix-shell -p go --run 'mkdir -p dist && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/nodemail-windows-amd64.exe ./cmd/nodemail'

release: test build-linux build-windows
