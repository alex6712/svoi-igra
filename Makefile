# Сборка «Своей игры»: фронтенд из web/ собирается в internal/web/dist
# и вшивается в Go-бинарник директивой go:embed.

BINARY := svoi-igra
WEB_DIR := web

.PHONY: build frontend backend run test dev cross clean

## build — собрать фронтенд и бинарник для текущей системы.
build: frontend backend

## frontend — установить зависимости (если нужно) и собрать React-приложение.
frontend: $(WEB_DIR)/node_modules/.package-lock.json
	cd $(WEB_DIR) && npm run build

$(WEB_DIR)/node_modules/.package-lock.json: $(WEB_DIR)/package.json $(WEB_DIR)/package-lock.json
	cd $(WEB_DIR) && npm ci --no-audit --no-fund
	touch $(WEB_DIR)/node_modules/.package-lock.json

## backend — собрать Go-бинарник с уже вшитым фронтендом.
backend:
	go build -o $(BINARY) ./cmd/svoi-igra

## run — собрать и запустить игру.
run: build
	./$(BINARY)

## test — прогнать тесты Go.
test:
	go test ./...

## dev — запустить Vite в режиме разработки (API проксируется на localhost:8080).
dev:
	cd $(WEB_DIR) && npm run dev

## cross — собрать бинарники для Windows, Linux и macOS (cgo не нужен).
cross: frontend
	mkdir -p dist
	GOOS=windows GOARCH=amd64 go build -o dist/$(BINARY)-windows-amd64.exe ./cmd/svoi-igra
	GOOS=linux   GOARCH=amd64 go build -o dist/$(BINARY)-linux-amd64 ./cmd/svoi-igra
	GOOS=darwin  GOARCH=arm64 go build -o dist/$(BINARY)-darwin-arm64 ./cmd/svoi-igra
	GOOS=darwin  GOARCH=amd64 go build -o dist/$(BINARY)-darwin-amd64 ./cmd/svoi-igra

## clean — удалить результаты сборки (кроме заглушки .gitkeep во встроенном фронтенде).
clean:
	rm -rf dist $(BINARY) $(BINARY).exe
	find internal/web/dist -mindepth 1 ! -name .gitkeep -delete
