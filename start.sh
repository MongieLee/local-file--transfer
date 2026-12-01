#!/bin/bash
set -e

DIR="$( cd "$( dirname "${BASH_SOURCE[0]}" )" >/dev/null 2>&1 && pwd )"
cd "$DIR"

echo "=========================================="
echo "        局域网文件床 (Local Drop)         "
echo "=========================================="

# 源码更新后也要重新构建，避免继续提供旧版公共文件接口。
if [ ! -f frontend/dist/index.html ] || [ -n "$(find frontend/src frontend/public frontend/index.html frontend/vite.config.ts frontend/package.json frontend/pnpm-lock.yaml -newer frontend/dist/index.html -print -quit)" ]; then
    cd frontend
    pnpm install
    pnpm build
    cd "$DIR"
fi

if [ ! -x backend/server ] || [ -n "$(find backend -maxdepth 1 \( -name '*.go' -o -name go.mod -o -name go.sum \) -newer backend/server -print -quit)" ]; then
    (cd backend && go build -o server .)
fi

echo "正在启动文件床服务..."
cd backend
exec ./server
