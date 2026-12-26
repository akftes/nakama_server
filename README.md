# Nakama Backgammon Server

سرور بازی آنلاین تخته نرد با **Nakama** و **Go**.

## راه‌اندازی

```bash
cp .env.example .env
# 🔒 رمزها را در .env تنظیم کنید (openssl rand -hex 32)
make build
make docker-up
