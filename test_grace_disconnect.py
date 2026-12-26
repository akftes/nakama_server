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


async def join_match(name, email, pwd, bet):
    token = login(email, pwd)
    acct = get_account(token)
    my_id = acct["user"]["id"]
    ws = await websockets.connect(f"{WS}?token={token}&status=true&format=json")
    log(name, f"connected id={my_id[:8]}... wallet={acct['wallet']}")

    await ws.send(json.dumps({"matchmaker_add": {
        "min_count": 2, "max_count": 2,
        "query": f"+properties.bet_amount:{bet}",
        "string_properties": {"bet_amount": str(bet)},
        "numeric_properties": {"bet_amount": bet},
    }}))
    log(name, f"joining matchmaker (bet={bet})...")

    match_id = None
    for _ in range(30):
        try:
            msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
            if "matchmaker_matched" in msg:
                match_id = msg["matchmaker_matched"]["match_id"]
                log(name, f"matched: {match_id[:8]}")
                break
        except asyncio.TimeoutError:
            log(name, "matchmaker timeout")
            await ws.close()
            return None

    if not match_id:
        await ws.close()
        return None

    await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
    log(name, "joining match")
    return ws, match_id


async def disconnected_player(email, pwd, bet):
    """Disconnects after game_start without forfeit."""
    result = await join_match("P1", email, pwd, bet)
    if not result:
        return
    ws, match_id = result

    for _ in range(20):
        try:
            msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
            if "match_data" in msg:
                payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                if payload.get("type") == "game_start":
                    log("P1", "🎮 GAME START received")
                    log("P1", "💥 CLOSING WS (no forfeit) — testing grace period")
                    await ws.close()
                    return
        except asyncio.TimeoutError:
            log("P1", "timeout waiting game_start")
            break
    await ws.close()


async def waiting_player(email, pwd, bet):
    """Waits for grace period to expire."""
    result = await join_match("P2", email, pwd, bet)
    if not result:
        return
    ws, match_id = result

    t0 = asyncio.get_event_loop().time()
    try:
        while True:
            msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=90))
            if "match_data" not in msg:
                continue
            payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
            ptype = payload.get("type")
            d = payload.get("data", {})

            if ptype == "game_start":
                log("P2", f"🎮 GAME START received, cube={d.get('cube_value')}")

            elif ptype == "player_disconnected":
                log("P2", f"⚡ peer disconnected: grace={d.get('grace_seconds')}s")
                log("P2", "   waiting for grace period to expire...")

            elif ptype == "game_ended":
                elapsed = asyncio.get_event_loop().time() - t0
                winner = d.get("winner", "")
                reason = d.get("reason", "?")
                log("P2", f"🏆 GAME ENDED: reason={reason} winner={winner[:8]}... time={elapsed:.1f}s")
                break

            elif ptype == "error":
                log("P2", f"❌ ERROR: {d}")
    except asyncio.TimeoutError:
        log("P2", "timeout waiting")
    except Exception as e:
        log("P2", f"💥 exception: {e}")
    finally:
        try:
            await ws.close()
        except Exception:
            pass


async def main():
    c1_before = get_coins("player1@test.com", "TestPass123!")
    c2_before = get_coins("player2@test.com", "TestPass123!")

    print("=" * 60, flush=True)
    print("GRACE DISCONNECT TEST", flush=True)
    print("=" * 60, flush=True)
    print("P1 will disconnect after game_start (no forfeit).", flush=True)
    print("P2 waits ~30s for grace period to expire.", flush=True)
    print("Expected: P2 wins with reason=disconnect", flush=True)
    print(f"💰 Initial wallets: P1={c1_before} P2={c2_before} sum={c1_before+c2_before}", flush=True)
    print("=" * 60, flush=True)

    await asyncio.gather(
        disconnected_player("player1@test.com", "TestPass123!", 10),
        waiting_player("player2@test.com", "TestPass123!", 10),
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
