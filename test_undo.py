# test_undo.py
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
    print(f"[{name}] id={my_id[:8]}... wallet={acct['wallet']}")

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
                    print(f"[{name}] matched: {match_id[:20]}...")
                    break
            except asyncio.TimeoutError:
                return

        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
        print(f"[{name}] joining")

        # player_number: 1 = سفید, -1 = سیاه
        my_player = None
        undo_done = False
        all_dice_used_test = False

        try:
            while True:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=30))
                if "match_data" not in msg:
                    continue
                md = msg["match_data"]
                op = md["op_code"]
                payload = json.loads(base64.b64decode(md["data"]))
                ptype = payload.get("type")
                print(f"[{name}] op={op} {ptype}")

                if ptype == "game_start":
                    d = payload["data"]
                    my_player = 1 if d["player_ids"][0] == my_id else -1
                    print(f"[{name}] player={my_player}")
                    if d["current_turn"] == my_id:
                        await send_action(ws, match_id, {"action": "roll_dice"})

                elif ptype == "dice_rolled":
                    d = payload["data"]
                    dice = list(d["dice"])
                    print(f"[{name}] dice={dice}, turn={d['next_turn'][:8]}...")
                    if d["next_turn"] == my_id:
                        # حرکت اول: یک حرکت ساده
                        if my_player == 1:
                            # سفید: 18→15 با die=3 (اگر ۳ در تاس‌ها باشد)
                            die = 3 if 3 in dice else (5 if 5 in dice else dice[0])
                            frm = 18 if my_player == 1 else 5
                            to = frm - die if my_player == 1 else frm + die
                        else:
                            die = 3 if 3 in dice else (5 if 5 in dice else dice[0])
                            frm = 5
                            to = frm + die
                        print(f"[{name}] move1 {frm}→{to} (die={die})")
                        await send_action(ws, match_id, {
                            "action": "move_piece",
                            "data": {"from": frm, "to": to},
                        })

                elif ptype == "move_applied":
                    d = payload["data"]
                    can_undo = d.get("can_undo", False)
                    print(f"[{name}] move OK, can_undo={can_undo}, next_turn={d['next_turn'][:8]}...")

                    if not undo_done and can_undo and d["next_turn"] == my_id:
                        # Undo حرکت اول
                        print(f"[{name}] sending undo...")
                        await send_action(ws, match_id, {"action": "undo_move"})
                        undo_done = True

                elif ptype == "move_undone":
                    d = payload["data"]
                    print(f"[{name}] UNDONE: {d['from']}→{d['to']}, dice={d['dice']}")
                    # حالا دو حرکت پشت سر هم بزنیم تا هر دو تاس مصرف شود
                    if d["dice"] and not all_dice_used_test:
                        dice = list(d["dice"])
                        print(f"[{name}] after undo, dice={dice}. Attempting to use both dice...")
                        # حرکت ۱
                        die1 = dice[0]
                        frm1 = 18 if my_player == 1 else 5
                        to1 = frm1 - die1 if my_player == 1 else frm1 + die1
                        print(f"[{name}] move2a {frm1}→{to1} (die={die1})")
                        await send_action(ws, match_id, {
                            "action": "move_piece",
                            "data": {"from": frm1, "to": to1},
                        })
                        all_dice_used_test = True

                elif ptype == "error":
                    print(f"[{name}] ERROR: {payload['data']}")

                elif ptype == "game_ended":
                    print(f"[{name}] ENDED")
                    break

        except asyncio.TimeoutError:
            print(f"[{name}] timeout")

    try:
        await asyncio.sleep(1)
        acct2 = get_account(token)
        print(f"[{name}] wallet AFTER: {acct2['wallet']}")
    except Exception as e:
        print(f"[{name}] wallet check failed: {e}")


async def main():
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10),
        session("P2", "player2@test.com", "TestPass123!", 10),
    )


asyncio.run(main())
