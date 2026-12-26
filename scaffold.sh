#!/usr/bin/env bash
# =============================================================
#  Backgammon Server — Scaffold (existing nakama-server root)
# =============================================================
#  استفاده:
#     cd nakama-server
#     bash scaffold.sh
#
#  یا با مسیر صریح:
#     bash scaffold.sh /path/to/nakama-server
#
#  ویژگی‌ها:
#   ✅ در پوشه موجود کار می‌کند (پوشه نمی‌سازد)
#   ✅ idempotent — هیچ فایل موجودی را بازنویسی نمی‌کند
#   ✅ ایمن برای اجرای چندباره
# =============================================================

set -euo pipefail

# ----------------------------------------------------------------
# تعیین ریشه پروژه
# ----------------------------------------------------------------
PROJECT_DIR="${1:-.}"

if [ ! -d "$PROJECT_DIR" ]; then
    echo "❌ خطا: پوشه '$PROJECT_DIR' وجود ندارد."
    echo "   ابتدا آن را بسازید یا مسیر درست را به اسکریپت بدهید."
    exit 1
fi

cd "$PROJECT_DIR"
PROJECT_ROOT="$(pwd)"

MODULE_PATH="${MODULE_PATH:-github.com/yourusername/nakama-server}"

echo "═══════════════════════════════════════════════════════════════"
echo "  🎲 Backgammon Server Scaffold (existing root)"
echo "═══════════════════════════════════════════════════════════════"
echo "  Project root : $PROJECT_ROOT"
echo "  Go module    : $MODULE_PATH"
echo ""

# ----------------------------------------------------------------
# هشدار اگر ریشه به نظر نامرتبط باشد
# ----------------------------------------------------------------
if [ "$(basename "$PROJECT_ROOT")" != "nakama-server" ]; then
    echo "  ⚠️  نام پوشه 'nakama-server' نیست."
    echo "  این فقط یک هشدار است؛ در صورت اطمینان ادامه دهید."
    echo ""
fi

# ----------------------------------------------------------------
# ساخت پوشه‌ها (mkdir -p هرگز خطا نمی‌دهد)
# ----------------------------------------------------------------
echo "🗂️  Creating directories (existing are left untouched)..."
dirs=(
    internal/bootstrap
    internal/config
    internal/transport
    internal/domain/backgammon
    internal/domain/wallet
    internal/match
    internal/matchmaking
    internal/rpc
    internal/security
    internal/observability
    tests/unit/domain
    tests/unit/transport
    tests/integration
    docs
)
for d in "${dirs[@]}"; do
    mkdir -p "$d"
done
echo "   ✅ ${#dirs[@]} directories ready (created or already existed)"
echo ""

# ----------------------------------------------------------------
# تابع کمکی: نوشتن فایل فقط اگر وجود نداشته باشد
# ----------------------------------------------------------------
write_file() {
    local path="$1"
    if [ -f "$path" ]; then
        echo "  ⏭️   skip (exists): $path"
        cat > /dev/null  # مصرف stdin
        return 0
    fi
    mkdir -p "$(dirname "$path")"
    cat > "$path"
    echo "  ✅  created: $path"
}

# ================================================================
# فایل‌های ریشه
# ================================================================
echo "📝 Root files..."

# ---------- .gitignore ----------
write_file .gitignore << 'EOF'
# Go build artifacts
*.so
*.test
*.out
vendor/

# Nakama runtime
data/
modules/

# Local secrets — هرگز کامیت نشوند
.env
local.yml
docker-compose.override.yml

# IDE / OS
.vscode/
.idea/
*.swp
.DS_Store

# Test artifacts
coverage.txt
coverage.html
EOF

# ---------- .dockerignore ----------
write_file .dockerignore << 'EOF'
.git/
.gitignore
.env
*.md
tests/
docs/
node_modules/
EOF

# ---------- .editorconfig ----------
write_file .editorconfig << 'EOF'
root = true

[*]
charset = utf-8
end_of_line = lf
insert_final_newline = true
trim_trailing_whitespace = true
indent_style = tab
indent_size = 4

[*.{yml,yaml,md}]
indent_style = space
indent_size = 2

[Makefile]
indent_style = tab
EOF

# ---------- .env.example ----------
write_file .env.example << 'EOF'
# ============================================================
#  کپی کنید به .env و مقادیر را تغییر دهید.
#  🔒 هرگز فایل .env را در git کامیت نکنید.
# ============================================================

POSTGRES_DB=nakama
POSTGRES_PASSWORD=REPLACE_WITH_STRONG_RANDOM_32_CHARS

# کلید سرور Nakama — باید حداقل 32 کاراکتر تصادفی باشد.
# مثال تولید: openssl rand -hex 32
NAKAMA_SERVER_KEY=REPLACE_WITH_STRONG_RANDOM_32_CHARS

# کلید HTTP برای RPCهای سمت سرور (فقط استفاده داخلی)
NAKAMA_HTTP_KEY=REPLACE_WITH_STRONG_RANDOM_32_CHARS

LOG_LEVEL=WARN
EOF

# ---------- go.mod ----------
if [ ! -f go.mod ]; then
    if command -v go >/dev/null 2>&1; then
        echo "  🔧 initializing go module..."
        go mod init "$MODULE_PATH" >/dev/null 2>&1 || true
        echo "  ✅  created: go.mod"
    else
        echo "  ⚠️   Go not found — creating go.mod manually"
        cat > go.mod << EOF
module $MODULE_PATH

go 1.21
EOF
        echo "  ✅  created: go.mod (manual)"
    fi
else
    echo "  ⏭️   skip (exists): go.mod"
fi

# ---------- Makefile ----------
write_file Makefile << 'EOF'
.PHONY: help build test lint clean docker-up docker-down docker-logs

GOOS   ?= linux
GOARCH ?= amd64

help:
	@echo "Targets:"
	@echo "  build        Build backgammon.so for Nakama"
	@echo "  test         Run unit tests with race detector"
	@echo "  lint         Run golangci-lint"
	@echo "  clean        Remove build artifacts"
	@echo "  docker-up    Start Nakama + Postgres"
	@echo "  docker-down  Stop stack"
	@echo "  docker-logs  Follow Nakama logs"

build:
	GOOS=$(GOOS) GOARCH=$(GOARCH) CGO_ENABLED=1 \
		go build -trimpath -buildmode=plugin -o backgammon.so .
	@echo "✅ Built backgammon.so"

test:
	go test -race -cover ./internal/...

lint:
	golangci-lint run ./...

clean:
	rm -f backgammon.so coverage.txt coverage.html

docker-up:
	docker compose up -d
	docker compose logs -f nakama

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f nakama
EOF

# ---------- docker-compose.yml ----------
# اگر از قبل وجود دارد، دست نمی‌زنیم (کاربر احتمالاً کانفیگ خودش را دارد).
if [ -f docker-compose.yml ]; then
    echo "  ⏭️   skip (exists): docker-compose.yml"
    echo "        (اگر می‌خواهید نسخه امن‌شده را داشته باشید، خودتان جایگزین کنید)"
else
    write_file docker-compose.yml << 'EOF'
version: '3.8'

services:
  postgres:
    image: postgres:15.4-alpine
    environment:
      POSTGRES_DB:       ${POSTGRES_DB:-nakama}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?POSTGRES_PASSWORD required in .env}
    volumes:
      - data:/var/lib/postgresql/data
    ports:
      - "127.0.0.1:5432:5432"
    restart: unless-stopped
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U postgres"]
      interval: 5s
      timeout: 5s
      retries: 5

  nakama:
    image: heroiclabs/nakama:3.22.0
    depends_on:
      postgres:
        condition: service_healthy
    entrypoint:
      - "/bin/sh"
      - "-ecx"
      - >
        /nakama/nakama migrate up
        --database.address "postgres:${POSTGRES_PASSWORD}@postgres:5432/${POSTGRES_DB:-nakama}" &&
        exec /nakama/nakama
        --name nakama1
        --database.address "postgres:${POSTGRES_PASSWORD}@postgres:5432/${POSTGRES_DB:-nakama}"
        --server-key "${NAKAMA_SERVER_KEY:?NAKAMA_SERVER_KEY required in .env}"
        --config /nakama/data/local.yml
        --logger.level ${LOG_LEVEL:-WARN}
    volumes:
      - ./backgammon.so:/nakama/data/modules/backgammon.so:ro
      - ./local.yml:/nakama/data/local.yml:ro
    ports:
      - "127.0.0.1:7349:7349"
      - "0.0.0.0:7350:7350"
      - "127.0.0.1:7351:7351"
    restart: unless-stopped

volumes:
  data:
EOF
fi

# ---------- local.yml ----------
if [ -f local.yml ]; then
    echo "  ⏭️   skip (exists): local.yml"
else
    write_file local.yml << 'EOF'
# ============================================================
#  Nakama local configuration
#  ⚠️  در .gitignore هست.
#  🔒 server_key از docker-compose (env var) تزریق می‌شود.
# ============================================================

session:
  token_expiry_sec: 3600
  refresh_token_expiry_sec: 86400
  single_session: true

socket:
  max_message_size_bytes: 4096
  max_request_size_bytes: 4096
  outgoing_queue_size: 64
  max_message_rate_limit: 10

auth:
  email:
    username_password: true
  device:
    autocreate: false
  signup:
    min_password_length: 8
    max_password_length: 64

runtime:
  path: /nakama/data/modules

logger:
  level: WARN

console:
  max_message_size_bytes: 4096
EOF
fi

# ---------- README.md ----------
write_file README.md << 'EOF'
# Nakama Backgammon Server

سرور بازی آنلاین تخته نرد با **Nakama** و **Go**.

## راه‌اندازی

```bash
cp .env.example .env
# 🔒 رمزها را در .env تنظیم کنید (openssl rand -hex 32)
make build
make docker-up
