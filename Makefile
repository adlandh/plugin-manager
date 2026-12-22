APP := Plugin Manager.app

.PHONY: build build-app test test-coverage lint

build:
	go build -o plugin-manager .

build-app: build
	mkdir -p "$(APP)/Contents/MacOS"
	cp Info.plist "$(APP)/Contents/"
	install plugin-manager "$(APP)/Contents/MacOS/"
	codesign --force --sign - "$(APP)"

test:
	go test -race ./...

test-coverage:
	go test -cover ./...

lint:
	golangci-lint run ./...
