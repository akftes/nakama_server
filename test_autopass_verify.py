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
    print(f"[{name}] id={my_id[:8]}...")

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

        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))

        found_no_moves = False
        found_dice_rolled = False

        try:
            while True:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=30))
                if "match_data" not in msg:
                    continue
                payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                ptype = payload.get("type")

                if ptype == "game_start":
                    if payload["data"]["current_turn"] == my_id:
                        await send_action(ws, match_id, {"action": "roll_dice"})

                elif ptype == "dice_rolled":
                    found_dice_rolled = True
                    d = payload["data"]
                    has_no_moves = "no_moves" in d
                    no_moves_val = d.get("no_moves", False)
                    print(f"[{name}] dice_rolled: has_no_moves_field={has_no_moves}, no_moves={no_moves_val}")

                    if no_moves_val:
                        found_no_moves = True

                    # اگر نوبت من است و حرکت داریم (no_moves=false)
                    if d["next_turn"] == my_id and not no_moves_val:
                        # یک حرکت ساده بزن
                        board = d.get("board", [])
                        # ... (به سادگی forfeit می‌زنیم)
                        await send_action(ws, match_id, {"action": "forfeit"})

                    # اگر auto-pass شد و نوبت من است، roll بزن
                    elif d["next_turn"] == my_id and no_moves_val:
                        print(f"[{name}] AUTO-PASSED to me! Rolling...")
                        await send_action(ws, match_id, {"action": "roll_dice"})

                elif ptype == "game_ended":
                    print(f"[{name}] ENDED")
                    break

        except asyncio.TimeoutError:
            pass

        print(f"[{name}] SUMMARY: dice_rolled_seen={found_dice_rolled}, no_moves_seen={found_no_moves}")


async def main():
    print("=== AUTO-PASS VERIFY ===")
    print("Verifying no_moves field exists in dice_rolled message.")
    print()
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10),
        session("P2", "player2@test.com", "TestPass123!", 10),
    )


asyncio.run(main())
