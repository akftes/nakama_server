import asyncio
import base64
import json
import sys
import urllib.request
import websockets

BASE = "http://127.0.0.1:7350"
WS = "ws://127.0.0.1:7350/ws"


def load_server_key():
    """خواندن NAKAMA_SOCKET_SERVER_KEY از .env با مقاومت در برابر whitespace."""
    with open(".env", "r") as f:
        for line in f.read().splitlines():
            line = line.strip()
            if line.startswith("NAKAMA_SOCKET_SERVER_KEY="):
                return line.split("=", 1)[1].strip().strip('"').strip("'")
    sys.exit("NAKAMA_SOCKET_SERVER_KEY not found in .env")


SERVER_KEY = load_server_key()
print(f"Loaded server key: {SERVER_KEY[:10]}...{SERVER_KEY[-10:]}")


def http_post(path, body, auth=None):
    req = urllib.request.Request(
        BASE + path,
        data=json.dumps(body).encode(),
        headers={
            "Content-Type": "application/json",
            **({"Authorization": auth} if auth else {}),
        },
        method="POST",
    )
    with urllib.request.urlopen(req) as resp:
        return json.loads(resp.read())


def login(email, password):
    basic = base64.b64encode(f"{SERVER_KEY}:".encode()).decode()
    return http_post(
        "/v2/account/authenticate/email",
        {"email": email, "password": password},
        auth=f"Basic {basic}",
    )["token"]


async def player_session(name, email, password, bet_amount):
    token = login(email, password)
    print(f"[{name}] logged in")

    async with websockets.connect(f"{WS}?token={token}&status=true&format=json") as ws:
        # 1. اضافه شدن به matchmaker
        add_msg = {
            "matchmaker_add": {
                "min_count": 2,
                "max_count": 2,
                "query": f"+properties.bet_amount:{bet_amount}",
                "string_properties": {"bet_amount": str(bet_amount)},
                "numeric_properties": {"bet_amount": bet_amount},
            }
        }
        await ws.send(json.dumps(add_msg))
        print(f"[{name}] joined matchmaker")

        # 2. منتظر matchmaker_matched (حداکثر ۳۰ ثانیه)
        match_id = None
        try:
            for _ in range(60):
                raw = await asyncio.wait_for(ws.recv(), timeout=30)
                try:
                    msg = json.loads(raw)
                except Exception:
                    print(f"[{name}] non-JSON frame: {raw[:80]}")
                    continue

                if "matchmaker_matched" in msg:
                    m = msg["matchmaker_matched"]
                    match_id = m.get("match_id")
                    print(f"[{name}] matched! match_id={match_id}")
                    break
        except asyncio.TimeoutError:
            print(f"[{name}] timeout waiting for match")
            return

        if not match_id:
            print(f"[{name}] no match_id in matched response")
            return

        # 3. پیوستن به match
        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
        print(f"[{name}] joining match")

        # 4. گوش دادن به پیام‌های match
        try:
            while True:
                raw = await asyncio.wait_for(ws.recv(), timeout=15)
                try:
                    msg = json.loads(raw)
                except Exception:
                    print(f"[{name}] non-JSON: {raw[:80]}")
                    continue

                if "match_data" in msg:
                    md = msg["match_data"]
                    op_code = md.get("op_code")
                    # data به صورت base64 است
                    try:
                        raw_bytes = base64.b64decode(md["data"])
                        payload = json.loads(raw_bytes)
                    except Exception:
                        payload = md.get("data")
                    print(f"[{name}] match_data op={op_code} data={payload}")

                elif "match_presence_event" in msg:
                    ev = msg["match_presence_event"]
                    joins = [p["user_id"] for p in ev.get("joins", [])]
                    leaves = [p["user_id"] for p in ev.get("leaves", [])]
                    print(f"[{name}] presence joins={joins} leaves={leaves}")
        except asyncio.TimeoutError:
            print(f"[{name}] listening done")


async def main():
    bet = 10
    await asyncio.gather(
        player_session("P1", "player1@test.com", "TestPass123!", bet),
        player_session("P2", "player2@test.com", "TestPass123!", bet),
    )


if __name__ == "__main__":
    asyncio.run(main())
