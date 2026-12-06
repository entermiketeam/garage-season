#!/usr/bin/env bash
# Запуск «Гаражного сезона» (3D, Go + raylib)
set -e
cd "$(dirname "$0")"
if ! command -v go >/dev/null 2>&1; then
  echo "Нужен Go (https://go.dev/dl/). На macOS: brew install go"
  exit 1
fi
if [ ! -x bin/garage-season ]; then
  echo "Первая сборка (компилируется 3D-движок raylib, займёт 1–2 минуты)..."
else
  echo "Сборка..."
fi
CGO_ENABLED=1 go build -o bin/garage-season .
exec ./bin/garage-season
