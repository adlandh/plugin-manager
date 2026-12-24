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

# Старая версия не удаляется, а уходит во временную папку: её очистит macOS.
# Если новую поставить не удалось, старая возвращается на место.
install: build-app
	mkdir -p "$(INSTALL_DIR)"
	@set -e; \
	app="$(INSTALL_DIR)/$(APP)"; \
	tmp=$$(mktemp -d); \
	ditto "$(APP)" "$$tmp/new"; \
	codesign --verify --strict "$$tmp/new"; \
	if [ -e "$$app" ]; then mv "$$app" "$$tmp/old"; fi; \
	mv "$$tmp/new" "$$app" || { \
		if [ -e "$$app" ]; then mv "$$app" "$$tmp/failed"; fi; \
		if [ -e "$$tmp/old" ]; then mv "$$tmp/old" "$$app"; fi; \
		exit 1; \
	}; \
	echo "Установлено: $$app"

test:
	go test -race ./...

test-coverage:
	go test -cover ./...

lint:
	golangci-lint run ./...
