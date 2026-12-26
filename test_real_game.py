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
        headers={"Content-Type": "application/json", **({"Authorization": auth} if auth else {})},
        method="POST")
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

async def roll(ws, match_id, name):
    print(f"[{name}] 🎲 roll")
    await send_action(ws, match_id, {"action": "roll_dice"})

async def forfeit(ws, match_id, name):
    print(f"[{name}] 🏳 forfeit")
    await send_action(ws, match_id, {"action": "forfeit"})

async def try_move(ws, match_id, state, name):
    if not state["board"] or not state["my_dice"]:
        return
    
    board = state["board"]
    player = state["my_player"]
    dice = state["my_dice"]
    
    # If bar has our checkers, must enter first
    bar = board[24] * player
    if bar > 0:
        for die_idx, die in enumerate(dice):
            to = (24 - die) if player == 1 else (die - 1)
            if 0 <= to < 24 and board[to] * player >= -1:
                print(f"[{name}] ♟ bar → {to} (die={die})")
                await send_action(ws, match_id, {"action": "move_piece", "data": {"from": 24, "to": to}})
                dice.pop(die_idx)
                return
        return
    
    # Normal moves
    for die_idx, die in enumerate(dice):
        for from_idx in range(24):
            if board[from_idx] * player <= 0:
                continue
            to = from_idx - die if player == 1 else from_idx + die
            if not (0 <= to < 24):
                continue
            if board[to] * player < -1:
                continue
            print(f"[{name}] ♟ {from_idx}→{to} (die={die})")
            await send_action(ws, match_id, {"action": "move_piece", "data": {"from": from_idx, "to": to}})
            dice.pop(die_idx)
            return
    
    # Bear off (simplified)
    all_in_home = (bar == 0) and all(
        board[i] * player <= 0
        for i in (range(6, 24) if player == 1 else range(0, 18))
    )
    if all_in_home:
        for die_idx, die in enumerate(dice):
            for from_idx in (range(0, 6) if player == 1 else range(18, 24)):
                if board[from_idx] * player <= 0:
                    continue
                exact = (from_idx + 1) if player == 1 else (24 - from_idx)
                can_bear = False
                if die == exact:
                    can_bear = True
                elif die > exact:
                    is_highest = True
                    if player == 1:
                        for i in range(0, from_idx):
                            if board[i] > 0:
                                is_highest = False
                                break
                    else:
                        for i in range(from_idx + 1, 24):
                            if board[i] < 0:
                                is_highest = False
                                break
                    if is_highest:
                        can_bear = True
                if can_bear:
                    print(f"[{name}] ♟ bear off {from_idx} (die={die})")
                    await send_action(ws, match_id, {"action": "move_piece", "data": {"from": from_idx, "to": -1}})
                    dice.pop(die_idx)
                    return
    
    print(f"[{name}] no valid moves (dice={dice})")
    state["my_dice"] = []

async def session(name, email, pwd, bet, max_rolls=20):
    token = login(email, pwd)
    acct = get_account(token)
    my_id = acct["user"]["id"]
    print(f"[{name}] logged in, wallet={acct['wallet']}")
    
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
                print(f"[{name}] matchmaker timeout")
                return
        
        print(f"[{name}] matched")
        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
        print(f"[{name}] joined match")
        
        state = {
            "board": None,
            "my_id": my_id,
            "my_player": None,
            "my_dice": [],
            "roll_count": 0,
            "game_over": False,
            "forfeit_sent": False,
        }
        
        try:
            while not state["game_over"]:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=60))
                if "match_data" not in msg:
                    continue
                
                payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                ptype = payload.get("type")
                
                if ptype == "game_start":
                    d = payload["data"]
                    state["board"] = list(d["board"])
                    state["my_player"] = 1 if d["player_ids"][0] == my_id else -1
                    print(f"[{name}] 🎯 game_start — I am {'WHITE ⚪' if state['my_player']==1 else 'BLACK ⚫'}")
                    if d["current_turn"] == my_id:
                        await roll(ws, match_id, name)
                
                elif ptype == "dice_rolled":
                    d = payload["data"]
                    state["roll_count"] += 1
                    i_rolled = d["roller"] == my_id
                    no_moves = d.get("no_moves", False)
                    print(f"[{name}] dice={d['dice']} roll#{state['roll_count']} no_moves={no_moves}")
                    
                    if state["roll_count"] >= max_rolls and not state["forfeit_sent"]:
                        print(f"[{name}] ⏱ {max_rolls} rolls done — forfeiting")
                        state["forfeit_sent"] = True
                        await forfeit(ws, match_id, name)
                        continue
                    
                    if i_rolled and not no_moves:
                        state["my_dice"] = list(d["dice"])
                        await try_move(ws, match_id, state, name)
                    elif not i_rolled and no_moves and d["next_turn"] == my_id:
                        await roll(ws, match_id, name)
                
                elif ptype == "move_applied":
                    d = payload["data"]
                    state["board"] = list(d["board"])
                    if d["next_turn"] == my_id:
                        if state["my_dice"]:
                            await asyncio.sleep(0.3)
                            await try_move(ws, match_id, state, name)
                        else:
                            await roll(ws, match_id, name)
                    else:
                        state["my_dice"] = []
                
                elif ptype == "turn_timed_out":
                    d = payload["data"]
                    print(f"[{name}] ⏰ turn timed out for {d['timed_out_user'][:8]}... (streak {d['auto_pass_streak']}/{d['max_auto_pass']})")
                    if d["next_turn"] == my_id:
                        await roll(ws, match_id, name)
                
                elif ptype == "game_ended":
                    d = payload["data"]
                    winner_is_me = d["winner"] == my_id
                    marker = "🏆 I WON" if winner_is_me else "😢 I LOST"
                    print(f"[{name}] {marker} — reason={d['reason']}, cube={d['cube_value']}, gammon={d['gammon_type']}")
                    state["game_over"] = True
                
                elif ptype == "error":
                    print(f"[{name}] ⚠️ error: {payload['data']}")
                    state["my_dice"] = []
        
        except asyncio.TimeoutError:
            print(f"[{name}] ⏱ listening timeout")
    
    await asyncio.sleep(1)
    acct2 = get_account(token)
    print(f"[{name}] wallet AFTER: {acct2['wallet']}")

async def main():
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10, max_rolls=20),
        session("P2", "player2@test.com", "TestPass123!", 10, max_rolls=20),
    )

asyncio.run(main())
