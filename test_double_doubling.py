import asyncio, base64, json, sys, urllib.request, websockets

BASE = "http://127.0.0.1:7350"
WS = "ws://127.0.0.1:7350/ws"
MAX_AUTOPASS = 15  # 🔒 اگر ۱۵ no_moves پشت سر هم → deadlock → forfeit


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


def get_coins(email, pwd):
    tok = login(email, pwd)
    acct = get_account(tok)
    return json.loads(acct["wallet"])["coins"]


def log(name, msg):
    print(f"[{name}] {msg}", flush=True)


# --- Board AI ---

class Board:
    BAR = 24
    def __init__(self, points=None):
        self.points = list(points) if points else [0] * 26

    @classmethod
    def from_list(cls, arr):
        return cls(arr)

    def all_in_home(self, player):
        if player == 1:
            if self.points[24] > 0: return False
            return all(self.points[i] <= 0 for i in range(6, 24))
        else:
            if self.points[24] < 0: return False
            return all(self.points[i] >= 0 for i in range(0, 18))

    def can_land(self, player, to):
        return self.points[to] * player >= -1

    def can_bear_off(self, player, frm, die):
        if not self.all_in_home(player): return False
        if player == 1 and frm >= 6: return False
        if player == -1 and frm < 18: return False
        exact = (frm + 1) if player == 1 else (24 - frm)
        if die == exact: return True
        if die > exact:
            if player == 1:
                return all(self.points[i] <= 0 for i in range(frm))
            else:
                return all(self.points[i] >= 0 for i in range(frm + 1, 24))
        return False

    def valid_moves(self, player, dice):
        moves = []
        if not dice: return moves
        if self.points[24] * player > 0:
            for die in set(dice):
                to = (24 - die) if player == 1 else (die - 1)
                if 0 <= to < 24 and self.can_land(player, to):
                    moves.append((24, to, die))
            return moves
        all_in_home = self.all_in_home(player)
        for frm in range(24):
            if self.points[frm] * player <= 0: continue
            for die in set(dice):
                if all_in_home:
                    in_home = (player == 1 and frm < 6) or (player == -1 and frm >= 18)
                    if in_home and self.can_bear_off(player, frm, die):
                        moves.append((frm, -1, die))
                to = frm - die * player
                if 0 <= to < 24 and self.can_land(player, to):
                    moves.append((frm, to, die))
        return moves


def pick_move(board, player, dice):
    moves = board.valid_moves(player, dice)
    if not moves: return None
    def score(m):
        frm, to, die = m
        if to == -1: return 100_000
        s = 0
        if frm == 24: s += 50_000
        if 0 <= to < 24 and board.points[to] * player == -1: s += 4000
        if to >= 0: s += (24-to)*15 if player == 1 else (to+1)*15
        return s
    return max(moves, key=score)


async def send(ws, match_id, action):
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
    log(name, f"connected wallet={acct['wallet']}")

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
        log(name, "joined")

        board = None
        dice = []
        my_player = None
        pending = None
        autopass_streak = 0  # 🔒 deadlock detection

        try:
            while True:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=60))
                if "match_data" not in msg:
                    continue
                payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                ptype = payload.get("type")
                d = payload.get("data", {})

                if ptype == "game_start":
                    my_player = 1 if d["player_ids"][0] == my_id else -1
                    board = Board.from_list(d["board"])
                    my_turn = d["current_turn"] == my_id
                    log(name, f"GAME START turn={'ME' if my_turn else 'OPP'} cube={d['cube_value']}")

                    if my_turn:
                        log(name, "→ offer double (cube=1→2)")
                        await send(ws, match_id, {"action": "offer_double"})

                elif ptype == "double_offered":
                    offered_by = d["offered_by"]
                    offered_by_me = offered_by == my_id
                    log(name, f"double offered by {'ME' if offered_by_me else 'OPP'} cube={d['cube_value']}→{d['new_value']}")
                    if not offered_by_me:
                        log(name, "→ accept double")
                        await send(ws, match_id, {"action": "accept_double"})

                elif ptype == "double_accepted":
                    log(name, f"double accepted by {d['accepted_by'][:8]}... cube={d['cube_value']} owner={d['cube_owner'][:8]}...")
                    if d["next_turn"] == my_id:
                        log(name, "→ my turn after accept, rolling")
                        await send(ws, match_id, {"action": "roll_dice"})

                elif ptype == "dice_rolled":
                    dice = list(d["dice"])
                    next_me = d["next_turn"] == my_id
                    no_moves = d.get("no_moves", False)
                    log(name, f"rolled {dice} next={'ME' if next_me else 'OPP'} no_moves={no_moves}")

                    # 🔒 Deadlock detection
                    if no_moves:
                        autopass_streak += 1
                        if autopass_streak >= MAX_AUTOPASS:
                            log(name, f"⚠️ DEADLOCK DETECTED ({autopass_streak} no_moves) — forfeiting")
                            await send(ws, match_id, {"action": "forfeit"})
                            break
                        if next_me:
                            log(name, f"→ auto-passed to me (streak={autopass_streak}), rolling")
                            await send(ws, match_id, {"action": "roll_dice"})
                    else:
                        autopass_streak = 0  # 🔒 successful roll resets
                        if next_me and pending is None:
                            mv = pick_move(board, my_player, dice)
                            if mv:
                                frm, to, die = mv
                                log(name, f"→ move {frm}→{to}")
                                await send(ws, match_id, {"action": "move_piece", "data": {"from": frm, "to": to}})
                                pending = (frm, to, die)
                            else:
                                log(name, "⚠️ no valid move found, forfeiting")
                                await send(ws, match_id, {"action": "forfeit"})

                elif ptype == "move_applied":
                    board = Board.from_list(d["board"])
                    if pending:
                        frm, to, die = pending
                        if die in dice: dice.remove(die)
                        pending = None
                        log(name, f"move {frm}→{to} applied, dice_left={dice}")
                        if d["next_turn"] == my_id and dice:
                            mv = pick_move(board, my_player, dice)
                            if mv:
                                frm2, to2, die2 = mv
                                log(name, f"→ move {frm2}→{to2}")
                                await send(ws, match_id, {"action": "move_piece", "data": {"from": frm2, "to": to2}})
                                pending = (frm2, to2, die2)
                        elif d["next_turn"] == my_id and not dice:
                            log(name, "turn ended, waiting")
                        elif d["next_turn"] != my_id:
                            log(name, "turn passed to opponent")
                    else:
                        if d.get("next_turn") == my_id:
                            log(name, "→ opponent turn ended, MY turn — rolling")
                            await send(ws, match_id, {"action": "roll_dice"})

                elif ptype == "error":
                    log(name, f"ERROR: {d.get('code')} — {d.get('message','')}")
                    pending = None

                elif ptype == "game_ended":
                    winner = d["winner"]
                    i_won = winner == my_id
                    log(name, f"🏆 ENDED winner={'ME' if i_won else 'OPP'} reason={d['reason']} cube={d.get('cube_value', 1)}")
                    break

        except asyncio.TimeoutError:
            log(name, "timeout")

    await asyncio.sleep(2)
    try:
        new_token = login(email, pwd)
        acct2 = get_account(new_token)
        log(name, f"wallet AFTER={acct2['wallet']}")
    except Exception as e:
        log(name, f"wallet check failed: {e}")


async def main():
    c1_before = get_coins("player1@test.com", "TestPass123!")
    c2_before = get_coins("player2@test.com", "TestPass123!")

    print("=" * 60, flush=True)
    print("DOUBLE DOUBLING TEST — cube=4", flush=True)
    print("=" * 60, flush=True)
    print(f"💰 Initial: P1={c1_before} P2={c2_before} sum={c1_before+c2_before}", flush=True)
    print("=" * 60, flush=True)

    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10),
        session("P2", "player2@test.com", "TestPass123!", 10),
    )

    await asyncio.sleep(2)
    c1_after = get_coins("player1@test.com", "TestPass123!")
    c2_after = get_coins("player2@test.com", "TestPass123!")
    print("=" * 60, flush=True)
    print(f"💰 Final: P1={c1_after} P2={c2_after} sum={c1_after+c2_after}", flush=True)
    print(f"   Delta: P1={c1_after-c1_before:+d}, P2={c2_after-c2_before:+d}", flush=True)
    print("=" * 60, flush=True)

    if c1_after + c2_after == c1_before + c2_before:
        print("✅ SUM CONSERVED", flush=True)
    else:
        print(f"❌ SUM MISMATCH: {c1_after+c2_after} != {c1_before+c2_before}", flush=True)


if __name__ == "__main__":
    asyncio.run(main())
