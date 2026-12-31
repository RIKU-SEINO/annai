# macOS に最初から入っている GNU Make 3.81 で動かす。それより新しい Make の機能は使わない

.DEFAULT_GOAL := help
.PHONY: help up down sh build ps logs clean fe-check

help: ## タスクの一覧を出す
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN { FS = ":.*## " } { printf "  make %-8s %s\n", $$1, $$2 }'

up: ## コンテナを立ち上げる
	docker compose up -d

down: ## コンテナを止めて消す
	docker compose down

sh: ## workspace のシェルに入る
	bin/dev

build: ## イメージをビルドし直して立ち上げる（Dockerfile を変えたとき）
	docker compose up -d --build

ps: ## コンテナの状態を出す
	docker compose ps

logs: ## コンテナのログを追う
	docker compose logs -f

clean: ## コンテナを止めて、キャッシュのボリュームも消す
	docker compose down -v

fe-check: ## フロントエンドの lint、型、テストを回す
	bin/dev sh -c 'cd frontend && pnpm install --frozen-lockfile && pnpm lint && pnpm typecheck && pnpm test'
