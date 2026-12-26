import asyncio, base64, json, sys, urllib.request, websockets

BASE = "http://127.0.0.1:7350"
WS = "ws://127.0.0.1:7350/ws"


def load_key():
    with open(".env") as f:
        for line in f.read().splitlines():
            if line.strip().startswith("NAKAMA_SOCKET_SERVER_KEY="):
                return line.split("=", 1)[1].strip()
    sys.exit("key not found")


SERVER_KEY = load_key()


def post(path, body, auth=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(body).encode(),
        headers={"Content-Type": "application/json",
                 **({"Authorization": auth} if auth else {})}, method="POST")
    with urllib.request.urlopen(req) as r:
        return json.loads(r.read())


def login(email, pwd):
    b = base64.b64encode(f"{SERVER_KEY}:".encode()).decode()
    return post("/v2/account/authenticate/email",
        {"email": email, "password": pwd}, auth=f"Basic {b}")["token"]


def call_rpc(token, rpc_id, payload=""):
    url = f"{BASE}/v2/rpc/{rpc_id}?unwrap"
    body = json.dumps(payload).encode() if payload else b'{}'
    req = urllib.request.Request(url, data=body,
        headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"},
        method="POST")
    with urllib.request.urlopen(req) as r:
        return json.loads(r.read())


async def play_forfeit(email, pwd, bet):
    token = login(email, pwd)
    async with websockets.connect(f"{WS}?token={token}&status=true&format=json") as ws:
        await ws.send(json.dumps({"matchmaker_add": {
            "min_count": 2, "max_count": 2,
            "query": f"+properties.bet_amount:{bet}",
            "string_properties": {"bet_amount": str(bet)},
            "numeric_properties": {"bet_amount": bet},
        }}))
        match_id = None
        for _ in range(60):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=30))
                if "matchmaker_matched" in msg:
                    match_id = msg["matchmaker_matched"]["match_id"]
                    break
            except asyncio.TimeoutError:
                return
        if not match_id:
            return
        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
        for _ in range(30):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
                if "match_data" in msg:
                    payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                    if payload.get("type") == "game_start":
                        await ws.send(json.dumps({
                            "match_data_send": {
                                "match_id": match_id, "op_code": 0,
                                "data": base64.b64encode(json.dumps({"action": "forfeit"}).encode()).decode(),
                            }
                        }))
                        break
            except asyncio.TimeoutError:
                break
        for _ in range(10):
            try:
                await asyncio.wait_for(ws.recv(), timeout=5)
            except asyncio.TimeoutError:
                break


async def main():
    print("=" * 60)
    print("HISTORY + LEADERBOARD TEST")
    print("=" * 60)

    p1_token = login("player1@test.com", "TestPass123!")
    p2_token = login("player2@test.com", "TestPass123!")
    h1_before = call_rpc(p1_token, "match_history", {"limit": 20})
    h2_before = call_rpc(p2_token, "match_history", {"limit": 20})
    print(f"P1 history BEFORE: count={h1_before['count']}")
    print(f"P2 history BEFORE: count={h2_before['count']}")

    print("\nPlaying 1 forfeit match...")
    await asyncio.gather(
        play_forfeit("player1@test.com", "TestPass123!", 10),
        play_forfeit("player2@test.com", "TestPass123!", 10),
    )
    await asyncio.sleep(3)

    p1_token = login("player1@test.com", "TestPass123!")
    p2_token = login("player2@test.com", "TestPass123!")
    h1_after = call_rpc(p1_token, "match_history", {"limit": 20})
    h2_after = call_rpc(p2_token, "match_history", {"limit": 20})
    print(f"\nP1 history AFTER: count={h1_after['count']}")
    print(f"P2 history AFTER: count={h2_after['count']}")

    if h1_after["count"] > h1_before["count"]:
        print("✅ P1 history has new record")
        print(json.dumps(h1_after["records"][0], indent=2))
    else:
        print("❌ P1 history NOT updated")

    if h2_after["count"] > h2_before["count"]:
        print("✅ P2 history has new record")
        print(json.dumps(h2_after["records"][0], indent=2))
    else:
        print("❌ P2 history NOT updated")

    lb = call_rpc(p1_token, "leaderboard", {"leaderboard_id": "backgammon_wins", "limit": 10})
    print(f"\nLeaderboard: count={lb['count']}")
    print(json.dumps(lb, indent=2))

    if lb["count"] > 0:
        print("✅ Leaderboard has entries")
    else:
        print("⚠️ Leaderboard is empty")


asyncio.run(main())
