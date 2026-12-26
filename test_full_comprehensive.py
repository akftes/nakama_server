import asyncio, base64, json, sys, time, urllib.request, websockets

BASE = "http://127.0.0.1:7350"
WS = "ws://127.0.0.1:7350/ws"

MSG_TIMEOUT = 20
MAX_TURNS = 2000
GAME_TIME_LIMIT = 900
SHOW_BOARD = False  # 🔒 خاموش — فقط خلاصه‌ی متنی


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


# ============ Board ============

class Board:
    BAR = 24
    BORNE_OFF = 25

    def __init__(self, points=None):
        self.points = list(points) if points else [0] * 26

    @classmethod
    def from_list(cls, arr):
        return cls(arr)

    def all_in_home(self, player):
        if player == 1:
            if self.points[self.BAR] > 0:
                return False
            return all(self.points[i] <= 0 for i in range(6, 24))
        else:
            if self.points[self.BAR] < 0:
                return False
            return all(self.points[i] >= 0 for i in range(0, 18))

    def can_land(self, player, to):
        return self.points[to] * player >= -1

    def can_bear_off(self, player, frm, die):
        if not self.all_in_home(player):
            return False
        if player == 1 and frm >= 6:
            return False
        if player == -1 and frm < 18:
            return False
        exact = (frm + 1) if player == 1 else (24 - frm)
        if die == exact:
            return True
        if die > exact:
            if player == 1:
                return all(self.points[i] <= 0 for i in range(frm))
            else:
                return all(self.points[i] >= 0 for i in range(frm + 1, 24))
        return False

    def valid_moves(self, player, dice):
        moves = []
        if not dice:
            return moves
        if self.points[self.BAR] * player > 0:
            for die in set(dice):
                to = (24 - die) if player == 1 else (die - 1)
                if 0 <= to < 24 and self.can_land(player, to):
                    moves.append((self.BAR, to, die))
            return moves
        for frm in range(24):
            if self.points[frm] * player <= 0:
                continue
            for die in set(dice):
                to = frm - die * player
                if to == -1:
                    if self.can_bear_off(player, frm, die):
                        moves.append((frm, to, die))
                elif 0 <= to < 24 and self.can_land(player, to):
                    moves.append((frm, to, die))
        return moves


def pick_move(board, player, dice):
    """Smart AI: prioritize bear-off, avoid unnecessary hits in end-game."""
    moves = board.valid_moves(player, dice)
    if not moves:
        return None

    # 🔒 همه‌ی متغیرها در سطح بالا — هیچ‌گاه UnboundLocalError نمی‌دهند
    my_all_home = board.all_in_home(player)
    opp_bar_count = board.points[24] * (-player)
    opp_on_bar = opp_bar_count > 0

    def score(m):
        frm, to, die = m
        s = 0

        if to == -1:
            return 100_000
        if frm == 24:
            s += 50_000

        # Hit logic
        if 0 <= to < 24 and board.points[to] * player == -1:
            if my_all_home:
                s += 20
            elif opp_on_bar:
                s += 100
            elif opp_bar_count >= 2:
                s += 50
            else:
                s += 4000

        # Progress toward home
        if to >= 0:
            if player == 1:
                progress = (24 - to) * 15
                if to < 6:
                    progress *= 3
            else:
                progress = (to + 1) * 15
                if to >= 18:
                    progress *= 3
            s += progress

        # Stacking
        if to >= 0 and board.points[to] * player > 0:
            s += 300

        # Bonus if in home
        if my_all_home and to >= 0:
            if player == 1 and to < 6:
                s += 2000
            if player == -1 and to >= 18:
                s += 2000

        return s

    return max(moves, key=score)


def board_summary(board):
    w_home = sum(p for p in board.points[:6] if p > 0)
    b_home = sum(-p for p in board.points[18:] if p < 0)
    ow = board.points[25]
    ob = -board.points[25]
    return f"W:home{w_home}+off{ow} B:home{b_home}+off{ob}"


def render_board(board):
    """(اختیاری) نمایش بصری تخته — با SHOW_BOARD=False استفاده نمی‌شود."""
    return "(board display disabled)"


def show_board(name, board):
    """با SHOW_BOARD=False، هیچ‌چیز چاپ نمی‌کند."""
    if SHOW_BOARD:
        print(render_board(board), flush=True)


# ============ Rules ============

class Rules:
    ALL = [
        "roll_dice", "move_piece", "hit", "bar_entry", "bearoff",
        "doubles", "undo", "auto_pass",
        "double_offer", "double_accept", "double_drop",
        "forfeit", "grace_disconnect", "free_play",
        "win_bearoff", "win_forfeit", "win_drop",
    ]

    def __init__(self):
        self.counts = {r: 0 for r in self.ALL}

    def hit(self, r):
        if r in self.counts:
            self.counts[r] += 1

    def summary(self):
        print("\n" + "=" * 60, flush=True)
        print("RULE COVERAGE SUMMARY", flush=True)
        print("=" * 60, flush=True)
        for r in self.ALL:
            c = self.counts[r]
            mark = "✅" if c > 0 else "❌"
            print(f"  {mark} {r:20s} : {c}", flush=True)
        cov = sum(1 for v in self.counts.values() if v > 0)
        print("=" * 60, flush=True)
        print(f"Covered: {cov}/{len(self.ALL)}", flush=True)
        print("=" * 60, flush=True)


def log(name, msg):
    print(f"[{name}] {msg}", flush=True)


async def send(ws, match_id, action):
    await ws.send(json.dumps({
        "match_data_send": {
            "match_id": match_id,
            "op_code": 0,
            "data": base64.b64encode(json.dumps(action).encode()).decode(),
        }
    }))


async def recv_with_dots(ws, name, timeout=MSG_TIMEOUT):
    dots = 0
    try:
        while True:
            try:
                raw = await asyncio.wait_for(ws.recv(), timeout=2)
                if dots > 0:
                    print("", flush=True)
                return json.loads(raw)
            except asyncio.TimeoutError:
                dots += 1
                print(".", end="", flush=True)
                if dots * 2 >= timeout:
                    print("", flush=True)
                    return None
    except Exception:
        if dots > 0:
            print("", flush=True)
        raise


async def connect_session(name, email, pwd):
    token = login(email, pwd)
    acct = get_account(token)
    my_id = acct["user"]["id"]
    ws = await websockets.connect(f"{WS}?token={token}&status=true&format=json")
    coins = json.loads(acct["wallet"])["coins"]
    log(name, f"connected id={my_id[:8]}... wallet={coins}")
    return {"ws": ws, "my_id": my_id, "email": email, "pwd": pwd, "name": name}


async def play_game(session, bet, scenario, rules):
    ws = session["ws"]
    my_id = session["my_id"]
    name = session["name"]
    mode = scenario["mode"]
    game_start_time = time.time()

    log(name, f"joining matchmaker (bet={bet})...")
    await ws.send(json.dumps({"matchmaker_add": {
        "min_count": 2, "max_count": 2,
        "query": f"+properties.bet_amount:{bet}",
        "string_properties": {"bet_amount": str(bet)},
        "numeric_properties": {"bet_amount": bet},
    }}))

    match_id = None
    for _ in range(15):
        try:
            msg = await recv_with_dots(ws, name, timeout=2)
            if msg and "matchmaker_matched" in msg:
                match_id = msg["matchmaker_matched"]["match_id"]
                log(name, f"matched: {match_id[:8]}")
                break
        except Exception:
            break

    if not match_id:
        log(name, "MATCHMAKER TIMEOUT")
        return False

    await ws.send(json.dumps({"match_join": {"match_id": match_id}}))

    board = None
    dice = []
    my_player = None
    pending_move = None
    undo_used = False
    double_offered_by_me = False
    turn_counter = 0
    moves_counter = 0
    autopass_streak = 0
    MAX_AUTOPASS = 15

    try:
        while True:
            elapsed = time.time() - game_start_time
            if elapsed > GAME_TIME_LIMIT:
                log(name, f"⚠️ GAME TIME LIMIT ({GAME_TIME_LIMIT}s), forfeiting")
                await send(ws, match_id, {"action": "forfeit"})
                return False

            turn_counter += 1
            if turn_counter > MAX_TURNS * 100:
                log(name, f"⚠️ TOO MANY EVENTS ({turn_counter}), forfeiting")
                await send(ws, match_id, {"action": "forfeit"})
                return False

            msg = await recv_with_dots(ws, name, timeout=MSG_TIMEOUT)
            if msg is None:
                log(name, f"⚠️ NO EVENT for {MSG_TIMEOUT}s — forfeiting")
                await send(ws, match_id, {"action": "forfeit"})
                return False

            if "match_data" not in msg:
                continue

            payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
            ptype = payload.get("type")
            d = payload.get("data", {})

            # ========== game_start ==========
            if ptype == "game_start":
                my_player = 1 if d["player_ids"][0] == my_id else -1
                board = Board.from_list(d["board"])
                my_turn = d["current_turn"] == my_id
                role = "WHITE" if my_player == 1 else "BLACK"
                log(name, f"🎮 GAME START — I am {role}, cube={d['cube_value']}")

                if bet == 0:
                    rules.hit("free_play")

                if my_turn:
                    if mode == "forfeit":
                        log(name, "→ forfeiting")
                        await send(ws, match_id, {"action": "forfeit"})
                        rules.hit("forfeit")
                    elif mode in ("double_accept", "double_drop"):
                        log(name, "→ offering double")
                        await send(ws, match_id, {"action": "offer_double"})
                        double_offered_by_me = True
                        rules.hit("double_offer")
                    else:
                        log(name, "→ my turn, rolling")
                        await send(ws, match_id, {"action": "roll_dice"})
                        rules.hit("roll_dice")

            # ========== dice_rolled ==========
            elif ptype == "dice_rolled":
                dice = list(d.get("dice", []))
                roller = d.get("roller", "")
                roller_name = "ME" if roller == my_id else "OPP"
                next_me = d.get("next_turn") == my_id
                no_moves = d.get("no_moves", False)

                if len(dice) == 4:
                    rules.hit("doubles")

                if no_moves:
                    rules.hit("auto_pass")
                    autopass_streak += 1
                    if autopass_streak >= MAX_AUTOPASS:
                        log(name, f"⚠️ DEADLOCK DETECTED ({autopass_streak} auto-passes) — forfeiting")
                        await send(ws, match_id, {"action": "forfeit"})
                        return False
                else:
                    autopass_streak = 0

                log(name, f"🎲 {roller_name} rolled {dice}"
                    + (f" [NO MOVES → auto-pass] (streak={autopass_streak})" if no_moves else ""))

                if no_moves:
                    if next_me and mode != "forfeit":
                        log(name, "→ auto-passed to me, rolling")
                        await send(ws, match_id, {"action": "roll_dice"})
                        rules.hit("roll_dice")
                elif next_me and mode != "forfeit":
                    mv = pick_move(board, my_player, dice)
                    if mv:
                        frm, to, die = mv
                        log(name, f"→ move {frm}→{to} (die={die}) [move #{moves_counter+1}]")
                        await send(ws, match_id, {
                            "action": "move_piece",
                            "data": {"from": frm, "to": to},
                        })
                        pending_move = mv
                        moves_counter += 1
                    else:
                        log(name, "⚠️ NO MOVE FOUND — forfeiting")
                        await send(ws, match_id, {"action": "forfeit"})

            # ========== move_applied ==========
            elif ptype == "move_applied":
                if pending_move:
                    frm, to, die = pending_move

                    tags = []
                    if frm == 24:
                        tags.append("BAR-ENTRY")
                        rules.hit("bar_entry")
                    if 0 <= to < 24 and board.points[to] * my_player == -1:
                        tags.append("HIT")
                        rules.hit("hit")
                    if to == -1:
                        tags.append("BEAROFF")
                        rules.hit("bearoff")

                    board = Board.from_list(d["board"])
                    if die in dice:
                        dice.remove(die)
                    pending_move = None
                    rules.hit("move_piece")

                    tag_str = " ".join(f"[{t}]" for t in tags)
                    log(name, f"  ✓ move applied {tag_str} | {board_summary(board)} | dice_left={dice}")

                    # Undo test (یک بار)
                    if (mode == "play" and not undo_used
                            and d.get("can_undo")
                            and d.get("next_turn") == my_id
                            and dice):
                        undo_used = True
                        log(name, "↩️  testing UNDO...")
                        rules.hit("undo")
                        await send(ws, match_id, {"action": "undo_move"})
                        continue

                    # ادامه‌ی نوبت
                    if d.get("next_turn") == my_id and dice and mode != "forfeit":
                        mv = pick_move(board, my_player, dice)
                        if mv:
                            frm2, to2, die2 = mv
                            log(name, f"→ move {frm2}→{to2} (die={die2}) [move #{moves_counter+1}]")
                            await send(ws, match_id, {
                                "action": "move_piece",
                                "data": {"from": frm2, "to": to2},
                            })
                            pending_move = mv
                            moves_counter += 1
                else:
                    # حرکت حریف — فقط board update
                    board = Board.from_list(d["board"])
                    if d.get("next_turn") == my_id and mode != "forfeit":
                        log(name, f"→ opponent done, my turn — rolling")
                        await send(ws, match_id, {"action": "roll_dice"})
                        rules.hit("roll_dice")

            # ========== move_undone ==========
            elif ptype == "move_undone":
                board = Board.from_list(d["board"])
                dice = list(d.get("dice", []))
                pending_move = None
                log(name, f"↩️  UNDONE: {d['from']}→{d['to']}, dice={dice}")
                if d.get("next_turn") == my_id and dice:
                    mv = pick_move(board, my_player, dice)
                    if mv:
                        frm, to, die = mv
                        log(name, f"→ move again {frm}→{to} (die={die})")
                        await send(ws, match_id, {
                            "action": "move_piece",
                            "data": {"from": frm, "to": to},
                        })
                        pending_move = mv
                        moves_counter += 1

            # ========== double_offered ==========
            elif ptype == "double_offered":
                offered_by_me = d.get("offered_by") == my_id
                who = "ME" if offered_by_me else "OPP"
                log(name, f"💊 double offered by {who} (cube={d['cube_value']}→{d['new_value']})")
                rules.hit("double_offer")
                if not offered_by_me:
                    if mode == "double_accept":
                        log(name, "→ accepting double")
                        await send(ws, match_id, {"action": "accept_double"})
                        rules.hit("double_accept")
                    elif mode == "double_drop":
                        log(name, "→ dropping double")
                        await send(ws, match_id, {"action": "drop_double"})
                        rules.hit("double_drop")

            # ========== double_accepted ==========
            elif ptype == "double_accepted":
                who = "ME" if d.get("accepted_by") == my_id else "OPP"
                log(name, f"💊 double ACCEPTED by {who} → cube={d['cube_value']}, owner={d['cube_owner'][:8]}")
                if double_offered_by_me:
                    log(name, "→ forfeiting to settle at cube=2")
                    await send(ws, match_id, {"action": "forfeit"})

            # ========== error ==========
            elif ptype == "error":
                code = d.get("code", "?")
                msg_txt = d.get("message", "")
                log(name, f"❌ ERROR {code}: {msg_txt}")
                pending_move = None
                if mode not in ("double_accept", "double_drop"):
                    log(name, "→ forfeiting after error")
                    await send(ws, match_id, {"action": "forfeit"})

            # ========== player_disconnected ==========
            elif ptype == "player_disconnected":
                log(name, f"⚡ peer disconnected (grace={d.get('grace_seconds')}s)")
                rules.hit("grace_disconnect")

            # ========== game_ended ==========
            elif ptype == "game_ended":
                reason = d.get("reason", "?")
                winner = d.get("winner", "")
                cube = d.get("cube_value", 1)
                elapsed = time.time() - game_start_time

                if reason == "forfeit":
                    rules.hit("forfeit")
                    rules.hit("win_forfeit")
                elif reason == "backgammon":
                    rules.hit("win_bearoff")
                elif reason == "double_drop":
                    rules.hit("double_drop")
                    rules.hit("win_drop")
                elif reason == "disconnect":
                    rules.hit("grace_disconnect")

                i_won = winner == my_id
                log(name, f"🏆 GAME ENDED — reason={reason} winner={'ME' if i_won else 'OPP'}"
                    f" cube={cube} moves={moves_counter} time={elapsed:.1f}s")
                return True

    except asyncio.TimeoutError:
        log(name, f"⏱️  TIMEOUT (moves={moves_counter})")
        return False
    except Exception as e:
        log(name, f"💥 EXCEPTION: {type(e).__name__}: {e}")
        return False


async def run_scenarios(scenarios):
    rules = Rules()

    print("=" * 60, flush=True)
    print("COMPREHENSIVE BACKGAMMON RULE TEST", flush=True)
    print("=" * 60, flush=True)
    for i, s in enumerate(scenarios, 1):
        print(f"  {i}. {s['name']:20s} (bet={s['bet']}, mode={s['mode']})", flush=True)
    print("=" * 60, flush=True)

    p1 = await connect_session("P1", "player1@test.com", "TestPass123!")
    p2 = await connect_session("P2", "player2@test.com", "TestPass123!")

    c1_before = get_coins("player1@test.com", "TestPass123!")
    c2_before = get_coins("player2@test.com", "TestPass123!")
    print(f"\n💰 Initial wallets: P1={c1_before} P2={c2_before} sum={c1_before+c2_before}\n", flush=True)

    try:
        for scenario in scenarios:
            print(f"\n{'=' * 60}", flush=True)
            print(f"SCENARIO: {scenario['name']} (bet={scenario['bet']}, mode={scenario['mode']})", flush=True)
            print(f"{'=' * 60}", flush=True)

            t0 = time.time()
            result = await asyncio.gather(
                play_game(p1, scenario["bet"], scenario, rules),
                play_game(p2, scenario["bet"], scenario, rules),
                return_exceptions=True,
            )
            elapsed = time.time() - t0
            await asyncio.sleep(2)

            if all(r is True for r in result):
                print(f"\n✅ Scenario {scenario['name']} complete in {elapsed:.1f}s", flush=True)
            else:
                print(f"\n⚠️ Scenario {scenario['name']} INCOMPLETE in {elapsed:.1f}s", flush=True)

            try:
                c1 = get_coins("player1@test.com", "TestPass123!")
                c2 = get_coins("player2@test.com", "TestPass123!")
                print(f"💰 Wallets: P1={c1} P2={c2} sum={c1+c2}", flush=True)
            except Exception as e:
                print(f"⚠️ Wallet check failed: {e}", flush=True)
    finally:
        try:
            await p1["ws"].close()
        except Exception:
            pass
        try:
            await p2["ws"].close()
        except Exception:
            pass

    rules.summary()


async def main():
    scenarios = [
        {"name": "free_play", "bet": 0, "mode": "play"},
    ]
    await run_scenarios(scenarios)


if __name__ == "__main__":
    asyncio.run(main())
