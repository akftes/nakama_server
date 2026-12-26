import asyncio, base64, json, sys, time, urllib.request, websockets

BASE = "http://127.0.0.1:7350"
WS = "ws://127.0.0.1:7350/ws"
NUM_MATCHES = 10
PLAYERS_PER_MATCH = 2
TOTAL_PLAYERS = NUM_MATCHES * PLAYERS_PER_MATCH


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


def log(msg):
    print(f"[LOAD] {msg}", flush=True)


async def player_session(idx, email, pwd):
    """یک بازیکن — matchmaker → join → forfeit."""
    try:
        token = login(email, pwd)
    except Exception as e:
        return (idx, False, f"login failed: {e}")

    try:
        ws = await websockets.connect(
            f"{WS}?token={token}&status=true&format=json",
            open_timeout=10)
    except Exception as e:
        return (idx, False, f"ws connect failed: {e}")

    try:
        # 1. Matchmaker
        await ws.send(json.dumps({"matchmaker_add": {
            "min_count": 2, "max_count": 2,
            "query": "+properties.bet_amount:0",
            "string_properties": {"bet_amount": "0"},
            "numeric_properties": {"bet_amount": 0},
        }}))

        # 2. Wait for match
        match_id = None
        for _ in range(120):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
                if "matchmaker_matched" in msg:
                    match_id = msg["matchmaker_matched"]["match_id"]
                    break
            except asyncio.TimeoutError:
                break

        if not match_id:
            return (idx, False, "matchmaker timeout")

        # 3. Join match
        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))

        # 4. Wait for game_start, then forfeit
        got_start = False
        for _ in range(30):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
                if "match_data" in msg:
                    payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                    if payload.get("type") == "game_start":
                        got_start = True
                        await ws.send(json.dumps({
                            "match_data_send": {
                                "match_id": match_id,
                                "op_code": 0,
                                "data": base64.b64encode(json.dumps({"action": "forfeit"}).encode()).decode(),
                            }
                        }))
                        break
            except asyncio.TimeoutError:
                break

        if not got_start:
            return (idx, False, "game_start timeout")

        # 5. Wait for game_ended
        for _ in range(30):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
                if "match_data" in msg:
                    payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                    if payload.get("type") == "game_ended":
                        return (idx, True, match_id)
            except asyncio.TimeoutError:
                break

        return (idx, False, "game_ended timeout")

    except Exception as e:
        return (idx, False, f"exception: {e}")
    finally:
        try:
            await ws.close()
        except Exception:
            pass


async def main():
    log(f"=== MULTI-MATCH LOAD TEST ({NUM_MATCHES} matches, {TOTAL_PLAYERS} players) ===")
    log(f"All matches use free_play (bet=0) → no coin verification needed")
    log(f"Starting {TOTAL_PLAYERS} players concurrently...")

    t0 = time.time()

    # Spawn all players
    tasks = []
    for i in range(TOTAL_PLAYERS):
        email = f"loadtest{i}@test.com"
        tasks.append(player_session(i, email, "TestPass123!"))

    # Wait for all
    results = await asyncio.gather(*tasks, return_exceptions=True)
    elapsed = time.time() - t0

    # Analyze
    succeeded = [r for r in results if isinstance(r, tuple) and r[1] is True]
    failed = [r for r in results if isinstance(r, tuple) and r[1] is False]

    log("")
    log("=" * 60)
    log(f"RESULTS (in {elapsed:.1f}s)")
    log("=" * 60)
    log(f"  Succeeded: {len(succeeded)}/{TOTAL_PLAYERS}")
    log(f"  Failed:    {len(failed)}/{TOTAL_PLAYERS}")

    if failed:
        log("")
        log("Failures:")
        for idx, ok, msg in failed[:5]:
            log(f"  player {idx}: {msg}")

    # Verify unique matches
    unique_matches = set()
    for r in succeeded:
        if isinstance(r, tuple) and r[1] is True:
            unique_matches.add(r[2])

    log(f"  Unique matches: {len(unique_matches)}")

    if len(succeeded) == TOTAL_PLAYERS and len(unique_matches) == NUM_MATCHES:
        log("")
        log("✅ ALL PLAYERS SUCCEEDED, ALL MATCHES UNIQUE")
        return True
    else:
        log("")
        log("⚠️  SOME FAILURES — see above")
        return False


if __name__ == "__main__":
    ok = asyncio.run(main())
    sys.exit(0 if ok else 1)
