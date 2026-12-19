MYGO_CMD := go tool mygo
GO_FLAGS := -tags=mygo_nowebview
WINDOWS_PLATFORMS := windows/amd64,windows/arm64
MACOS_PLATFORMS := darwin/arm64

SKIP_INSTALLER := $(if $(shell command -v makensis 2>/dev/null),,-skip-installer)

.PHONY: test vet build-macos build-windows build-all

test:
	go test ./...

vet:
	go vet $(GO_FLAGS) ./...
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet $(GO_FLAGS) ./...
	GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go vet $(GO_FLAGS) ./...
	$(MYGO_CMD) vet .

build-macos:
	GOFLAGS="$(GO_FLAGS)" $(MYGO_CMD) build -platform $(MACOS_PLATFORMS)

build-windows:
	GOFLAGS="$(GO_FLAGS)" CGO_ENABLED=0 $(MYGO_CMD) build -platform $(WINDOWS_PLATFORMS) $(SKIP_INSTALLER)

build-all: build-macos build-windows
