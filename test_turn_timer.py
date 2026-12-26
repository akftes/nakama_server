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


def get_coins(email, pwd):
    tok = login(email, pwd)
    acct = get_account(tok)
    return json.loads(acct["wallet"])["coins"]


def log(name, msg):
    print(f"[{name}] {msg}", flush=True)


async def afk_player(name, email, pwd, bet):
    token = login(email, pwd)
    acct = get_account(token)
    my_id = acct["user"]["id"]
    ws = await websockets.connect(f"{WS}?token={token}&status=true&format=json")
    log(name, f"connected id={my_id[:8]}... (AFK mode)")

    await ws.send(json.dumps({"matchmaker_add": {
        "min_count": 2, "max_count": 2,
        "query": f"+properties.bet_amount:{bet}",
        "string_properties": {"bet_amount": str(bet)},
        "numeric_properties": {"bet_amount": bet},
    }}))

    match_id = None
    for _ in range(30):
        try:
            msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
            if "matchmaker_matched" in msg:
                match_id = msg["matchmaker_matched"]["match_id"]
                log(name, f"matched: {match_id[:8]}")
                break
        except asyncio.TimeoutError:
            return

    await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
    log(name, "joining match (will NOT act)")

    try:
        while True:
            msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=240))
            if "match_data" not in msg:
                continue
            payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
            ptype = payload.get("type")
            d = payload.get("data", {})

            if ptype == "game_start":
                log(name, "🎮 GAME START (AFK)")

            elif ptype == "turn_timed_out":
                log(name, f"⏰ turn_timed_out: user={d.get('timed_out_user','')[:8]}... "
                          f"streak={d.get('auto_pass_streak')}/{d.get('max_auto_pass')} "
                          f"next_turn={d.get('next_turn','')[:8]}...")

            elif ptype == "game_ended":
                winner = d.get("winner", "")
                reason = d.get("reason", "?")
                log(name, f"🏆 GAME ENDED: reason={reason} winner={winner[:8]}...")
                break
    except asyncio.TimeoutError:
        log(name, "timeout")
    finally:
        try:
            await ws.close()
        except Exception:
            pass


async def main():
    c1_before = get_coins("player1@test.com", "TestPass123!")
    c2_before = get_coins("player2@test.com", "TestPass123!")

    print("=" * 60, flush=True)
    print("TURN TIMER TEST — both players AFK", flush=True)
    print("=" * 60, flush=True)
    print("Both players will NOT roll. After 3 consecutive timeouts, one forfeits.", flush=True)
    print(f"💰 Initial wallets: P1={c1_before} P2={c2_before} sum={c1_before+c2_before}", flush=True)
    print("=" * 60, flush=True)

    await asyncio.gather(
        afk_player("P1", "player1@test.com", "TestPass123!", 10),
        afk_player("P2", "player2@test.com", "TestPass123!", 10),
    )

    await asyncio.sleep(2)
    c1_after = get_coins("player1@test.com", "TestPass123!")
    c2_after = get_coins("player2@test.com", "TestPass123!")
    print("=" * 60, flush=True)
    print(f"💰 Final wallets: P1={c1_after} P2={c2_after} sum={c1_after+c2_after}", flush=True)
    print(f"   Delta: P1={c1_after-c1_before:+d}, P2={c2_after-c2_before:+d}", flush=True)
    print("=" * 60, flush=True)


if __name__ == "__main__":
    asyncio.run(main())
