APP := Plugin Manager.app
INSTALL_DIR := /Applications

.PHONY: build build-app install test test-coverage lint

build:
	go build -o plugin-manager .

build-app: build
	mkdir -p "$(APP)/Contents/MacOS"
	cp Info.plist "$(APP)/Contents/"
	install plugin-manager "$(APP)/Contents/MacOS/"
	test -f "$(APP)/Contents/MacOS/$$(plutil -extract CFBundleExecutable raw Info.plist)"
	codesign --force --sign - "$(APP)"
	codesign --verify --strict "$(APP)"

install: build-app
	ditto "$(APP)" "$(INSTALL_DIR)/$(APP)"
	codesign --verify --strict "$(INSTALL_DIR)/$(APP)"

test:
	go test -race ./...

test-coverage:
	go test -cover ./...

lint:
	golangci-lint run ./...
