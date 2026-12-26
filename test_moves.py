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


def find_move(board, player, dice):
    """پیدا کردن یک حرکت معتبر ساده برای تست."""
    if not dice:
        return None
    die = dice[0]
    # سفید: Player1, از بالا به پایین (index کاهش)
    # سیاه: Player2, از پایین به بالا (index افزایش)
    if player == 1:
        # مهره‌های سفید در خانه‌های 0,11,16,18
        for frm in [18, 16, 11, 0]:
            if board[frm] > 0:
                to = frm - die
                if to >= 0 and board[to] > -2:
                    return (frm, to)
    else:
        # مهره‌های سیاه در خانه‌های 5,7,12,23
        for frm in [5, 7, 12, 23]:
            if board[frm] < 0:
                to = frm + die
                if to < 24 and board[to] < 2:
                    return (frm, to)
    return None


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

        my_player = None
        board = None
        dice = []
        moves_done = 0
        turn_id = None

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
                    board = d["board"]
                    turn_id = d["current_turn"]
                    print(f"[{name}] player={my_player}, turn={turn_id[:8]}...")
                    if turn_id == my_id:
                        print(f"[{name}] my turn → roll")
                        await send_action(ws, match_id, {"action": "roll_dice"})

                elif ptype == "dice_rolled":
                    d = payload["data"]
                    dice = list(d["dice"])
                    turn_id = d["next_turn"]
                    moves_done = 0
                    print(f"[{name}] dice={dice}, turn={turn_id[:8]}...")
                    if turn_id == my_id:
                        mv = find_move(board, my_player, dice)
                        if mv:
                            frm, to = mv
                            print(f"[{name}] move {frm}→{to} (die={dice[0]})")
                            await send_action(ws, match_id, {
                                "action": "move_piece",
                                "data": {"from": frm, "to": to},
                            })

                elif ptype == "move_applied":
                    d = payload["data"]
                    board = d["board"]
                    turn_id = d["next_turn"]
                    moves_done += 1
                    print(f"[{name}] move OK, next_turn={turn_id[:8]}..., moves={moves_done}")
                    # اگر هنوز تاس داریم و نوبت من است، حرکت بعد
                    if turn_id == my_id and dice:
                        # تاس مصرف‌شده را حذف کن (تقریبی)
                        dice = dice[1:]
                        mv = find_move(board, my_player, dice)
                        if mv:
                            await asyncio.sleep(0.3)
                            frm, to = mv
                            print(f"[{name}] move2 {frm}→{to}")
                            await send_action(ws, match_id, {
                                "action": "move_piece",
                                "data": {"from": frm, "to": to},
                            })

                elif ptype == "game_ended":
                    print(f"[{name}] ENDED winner={payload['data']['winner'][:8]}... reason={payload['data']['reason']}")
                    break

                elif ptype == "error":
                    print(f"[{name}] ERROR: {payload['data']}")

        except asyncio.TimeoutError:
            print(f"[{name}] timeout")

    await asyncio.sleep(1)
    acct2 = get_account(token)
    print(f"[{name}] wallet AFTER: {acct2['wallet']}")


async def main():
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10),
        session("P2", "player2@test.com", "TestPass123!", 10),
    )


asyncio.run(main())
