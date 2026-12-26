import asyncio, base64, json, sys, time, urllib.request, websockets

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


async def p2_listener(ws2, events_out):
    """Shared-list listener — mutates events_out as events arrive."""
    try:
        while True:
            msg = json.loads(await asyncio.wait_for(ws2.recv(), timeout=60))
            if "match_data" not in msg:
                continue
            payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
            ptype = payload.get("type")
            events_out.append((time.time(), ptype, payload))
            log("P2", f"received: {ptype}")
            if ptype == "game_ended":
                break
    except asyncio.TimeoutError:
        log("P2", "listener timeout")
    except asyncio.CancelledError:
        log("P2", "listener cancelled")


async def setup_match():
    token1 = login("player1@test.com", "TestPass123!")
    token2 = login("player2@test.com", "TestPass123!")
    id1 = get_account(token1)["user"]["id"]
    id2 = get_account(token2)["user"]["id"]

    ws1 = await websockets.connect(f"{WS}?token={token1}&status=true&format=json")
    ws2 = await websockets.connect(f"{WS}?token={token2}&status=true&format=json")
    log("SETUP", f"P1={id1[:8]}... P2={id2[:8]}...")

    for ws in (ws1, ws2):
        await ws.send(json.dumps({"matchmaker_add": {
            "min_count": 2, "max_count": 2,
            "query": "+properties.bet_amount:0",
            "string_properties": {"bet_amount": "0"},
            "numeric_properties": {"bet_amount": 0},
        }}))

    match_id = None
    for _ in range(30):
        try:
            msg = json.loads(await asyncio.wait_for(ws1.recv(), timeout=15))
            if "matchmaker_matched" in msg:
                match_id = msg["matchmaker_matched"]["match_id"]
                break
        except asyncio.TimeoutError:
            break

    if not match_id:
        raise RuntimeError("matchmaker failed")

    log("SETUP", f"matched: {match_id[:8]}")

    for ws in (ws1, ws2):
        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))

    game_starts = 0
    for ws in (ws1, ws2):
        for _ in range(20):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
                if "match_data" in msg:
                    payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                    if payload.get("type") == "game_start":
                        game_starts += 1
                        log("SETUP", f"game_start (turn: {payload['data']['current_turn'][:8]}...)")
                        break
            except asyncio.TimeoutError:
                break

    if game_starts != 2:
        raise RuntimeError(f"game_start not received on both: {game_starts}")

    return {
        "token1": token1, "token2": token2,
        "id1": id1, "id2": id2,
        "ws1": ws1, "ws2": ws2,
        "match_id": match_id,
    }


async def main():
    log("TEST", "=== RECONNECT TEST ===")
    log("TEST", "1. P1 disconnects WS (no forfeit)")
    log("TEST", "2. P1 reconnects within 3 seconds")
    log("TEST", "3. P1 sends roll_dice → response expected")
    log("TEST", "4. Game continues (no grace_expired, no game_ended)")

    state = await setup_match()
    match_id = state["match_id"]
    ws1 = state["ws1"]
    ws2 = state["ws2"]
    token1 = state["token1"]

    p2_events = []
    p2_task = asyncio.create_task(p2_listener(ws2, p2_events))

    await asyncio.sleep(1)

    log("P1", "disconnecting WS (no forfeit)...")
    await ws1.close()
    await asyncio.sleep(3)

    log("P1", "reconnecting WS...")
    ws1_new = await websockets.connect(f"{WS}?token={token1}&status=true&format=json")
    await ws1_new.send(json.dumps({"match_join": {"match_id": match_id}}))
    log("P1", "rejoined match")
    await asyncio.sleep(2)

    log("P1", "sending roll_dice...")
    await send(ws1_new, match_id, {"action": "roll_dice"})

    got_response = False
    response_type = None
    response_data = None
    for _ in range(20):
        try:
            msg = json.loads(await asyncio.wait_for(ws1_new.recv(), timeout=10))
            if "match_data" not in msg:
                continue
            payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
            ptype = payload.get("type")
            log("P1", f"received: {ptype}")
            response_type = ptype
            response_data = payload.get("data")
            if ptype in ("dice_rolled", "error"):
                got_response = True
                if ptype == "error":
                    log("P1", f"  error detail: {response_data}")
                break
        except asyncio.TimeoutError:
            break

    await asyncio.sleep(1)

    p2_task.cancel()
    try:
        await p2_task
    except asyncio.CancelledError:
        pass

    await ws1_new.close()
    await ws2.close()

    log("TEST", "=" * 60)
    log("TEST", "ANALYSIS")
    log("TEST", "=" * 60)

    p2_event_types = [e[1] for e in p2_events]
    log("TEST", f"P2 events: {p2_event_types}")
    log("TEST", f"P1 got response: {got_response} ({response_type})")

    if "player_disconnected" in p2_event_types:
        log("TEST", "✅ P2 saw player_disconnected")
    else:
        log("TEST", "❌ P2 did NOT see player_disconnected")

    if "game_ended" in p2_event_types:
        log("TEST", "❌ game_ended — grace expired or forfeit")
    else:
        log("TEST", "✅ game continues (no grace_expired)")

    if got_response and response_type in ("dice_rolled", "error"):
        log("TEST", "✅ P1 reconnected and got response")
        if response_type == "error":
            log("TEST", f"   (expected if not P1's turn: {response_data})")
    else:
        log("TEST", "❌ P1 did not get response")

    ok = (
        "player_disconnected" in p2_event_types
        and "game_ended" not in p2_event_types
        and got_response
    )
    log("TEST", "")
    if ok:
        log("TEST", "🎉 RECONNECT TEST PASSED")
    else:
        log("TEST", "⚠️  RECONNECT TEST FAILED")


if __name__ == "__main__":
    asyncio.run(main())
