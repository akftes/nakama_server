import asyncio, hashlib, hmac, json, sys, time, urllib.parse, urllib.request, websockets

BASE = "http://127.0.0.1:7350"
WS = "ws://127.0.0.1:7350/ws"


def load_env():
    env = {}
    with open(".env") as f:
        for line in f:
            line = line.strip()
            if "=" in line and not line.startswith("#"):
                k, v = line.split("=", 1)
                env[k] = v
    return env


ENV = load_env()
BOT_TOKEN = ENV.get("TELEGRAM_BOT_TOKEN", "")
if not BOT_TOKEN:
    sys.exit("TELEGRAM_BOT_TOKEN not set in .env")


def sign_init_data(bot_token, fields):
    """امضای initData طبق الگوریتم رسمی تلگرام."""
    pairs = sorted(f"{k}={v}" for k, v in fields.items())
    data_check_string = "\n".join(pairs)

    secret_key = hmac.new(b"WebAppData", bot_token.encode(), hashlib.sha256).digest()
    hash_value = hmac.new(secret_key, data_check_string.encode(), hashlib.sha256).hexdigest()

    q = dict(fields)
    q["hash"] = hash_value
    return urllib.parse.urlencode(q)


def post_telegram_auth(init_data):
    body = json.dumps({"init_data": init_data}).encode()
    req = urllib.request.Request(
        BASE + "/telegram_auth",
        data=body,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req) as r:
        return json.loads(r.read())


async def verify_token_ws(token):
    ws = await websockets.connect(f"{WS}?token={token}&status=true&format=json")
    await ws.send(json.dumps({"matchmaker_add": {
        "min_count": 2, "max_count": 2,
        "query": "+properties.bet_amount:0",
        "string_properties": {"bet_amount": "0"},
        "numeric_properties": {"bet_amount": 0},
    }}))
    await asyncio.sleep(1)
    await ws.close()


async def main():
    print("=" * 60)
    print("TELEGRAM AUTH TEST")
    print("=" * 60)

    tg_user_id = 123456789
    user_json = json.dumps({
        "id": tg_user_id,
        "first_name": "Test",
        "last_name": "User",
        "username": "test_tg_user",
        "language_code": "en",
    }, separators=(",", ":"))

    fields = {
        "query_id": "AAHdF6IQAAAAAN0XohDhrOrc",
        "user": user_json,
        "auth_date": str(int(time.time())),
    }
    init_data = sign_init_data(BOT_TOKEN, fields)

    print(f"[1] initData len={len(init_data)}")
    print(f"[2] POST /telegram_auth ...")
    resp = post_telegram_auth(init_data)
    print(json.dumps(resp, indent=2))

    if not resp.get("token"):
        print("❌ NO TOKEN")
        return
    print(f"✅ token acquired  user_id={resp['user_id']} created={resp['created']}")

    print("[3] verify token via WebSocket ...")
    try:
        await verify_token_ws(resp["token"])
        print("✅ WS accepted token + matchmaker_add OK")
    except Exception as e:
        print(f"❌ WS failed: {e}")

    # Re-auth → باید همان user_id برگردد
    print("[4] re-auth same user (created باید False شود) ...")
    fields["auth_date"] = str(int(time.time()))
    resp2 = post_telegram_auth(sign_init_data(BOT_TOKEN, fields))
    if resp2["user_id"] == resp["user_id"] and resp2["created"] is False:
        print("✅ same user_id, created=False (existing user found)")
    else:
        print(f"❌ mismatch: {resp2}")


asyncio.run(main())
