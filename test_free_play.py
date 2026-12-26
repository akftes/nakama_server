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


def get_account(token):
    req = urllib.request.Request(BASE + "/v2/account",
        headers={"Authorization": f"Bearer {token}"})
    with urllib.request.urlopen(req) as r:
        return json.loads(r.read())


def login(email, pwd):
    b = base64.b64encode(f"{SERVER_KEY}:".encode()).decode()
    return post("/v2/account/authenticate/email",
        {"email": email, "password": pwd}, auth=f"Basic {b}")["token"]


async def send_action(ws, match_id, action):
    await ws.send(json.dumps({
        "match_data_send": {
            "match_id": match_id,
            "op_code": 0,
            "data": base64.b64encode(json.dumps(action).encode()).decode(),
        }
    }))


async def session(name, email, pwd, bet):
    token = login(email, pwd)
    acct = get_account(token)
    my_id = acct["user"]["id"]
    before_coins = json.loads(acct["wallet"])["coins"]
    print(f"[{name}] id={my_id[:8]}... wallet BEFORE={acct['wallet']}")

    async with websockets.connect(f"{WS}?token={token}&status=true&format=json") as ws:
        await ws.send(json.dumps({"matchmaker_add": {
            "min_count": 2, "max_count": 2,
            "query": f"+properties.bet_amount:{bet}",
            "string_properties": {"bet_amount": str(bet)},
            "numeric_properties": {"bet_amount": bet},
        }}))
        print(f"[{name}] joined matchmaker with bet={bet}")

        match_id = None
        for _ in range(60):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=30))
                if "matchmaker_matched" in msg:
                    match_id = msg["matchmaker_matched"]["match_id"]
                    print(f"[{name}] matched: {match_id[:20]}...")
                    break
            except asyncio.TimeoutError:
                print(f"[{name}] timeout waiting for match")
                return

        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
        print(f"[{name}] joining")

        forfeited = False
        try:
            while True:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=30))
                if "match_data" not in msg:
                    continue
                payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                ptype = payload.get("type")

                if ptype == "game_start":
                    d = payload["data"]
                    print(f"[{name}] game_start bet_amount={d['bet_amount']}")
                    if d["current_turn"] == my_id:
                        await send_action(ws, match_id, {"action": "roll_dice"})

                elif ptype == "dice_rolled":
                    d = payload["data"]
                    print(f"[{name}] dice={d['dice']}")
                    if d["roller"] == my_id and not forfeited:
                        print(f"[{name}] forfeiting...")
                        await send_action(ws, match_id, {"action": "forfeit"})
                        forfeited = True

                elif ptype == "game_ended":
                    print(f"[{name}] ENDED winner={payload['data']['winner'][:8]}... reason={payload['data']['reason']}")
                    break

        except asyncio.TimeoutError:
            print(f"[{name}] listening timeout")

    await asyncio.sleep(2)
    try:
        acct2 = get_account(token)
        after_coins = json.loads(acct2["wallet"])["coins"]
        print(f"[{name}] wallet AFTER={acct2['wallet']}")
        if before_coins == after_coins:
            print(f"[{name}] ✅ FREE PLAY: wallet unchanged ({before_coins} → {after_coins})")
        else:
            print(f"[{name}] ❌ wallet CHANGED: {before_coins} → {after_coins}")
    except Exception as e:
        print(f"[{name}] wallet check failed: {e}")


async def main():
    print("=== FREE PLAY TEST ===")
    print("Both players bet=0. No coins should be deducted or paid out.")
    print()
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 0),
        session("P2", "player2@test.com", "TestPass123!", 0),
    )


asyncio.run(main())
