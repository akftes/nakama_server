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


async def session(name, email, pwd, bet, response_mode):
    """response_mode: 'accept' or 'drop'"""
    token = login(email, pwd)
    acct = get_account(token)
    my_id = acct["user"]["id"]
    before = json.loads(acct["wallet"])["coins"]
    print(f"[{name}] id={my_id[:8]} before={before}")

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
                print(f"[{name}] timeout waiting match")
                return before, before

        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))

        try:
            while True:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=60))
                if "match_data" not in msg:
                    continue
                payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                ptype = payload.get("type")
                print(f"[{name}] {ptype}")

                if ptype == "game_start":
                    d = payload["data"]
                    print(f"[{name}] cube={d['cube_value']}, owner={d['cube_owner'][:8] if d['cube_owner'] else '(centered)'}")
                    if d["current_turn"] == my_id:
                        print(f"[{name}] → offer double")
                        await send_action(ws, match_id, {"action": "offer_double"})

                elif ptype == "double_offered":
                    d = payload["data"]
                    print(f"[{name}] double_offered by {d['offered_by'][:8]} cube={d['cube_value']}→{d['new_value']}")
                    if d["offered_by"] != my_id:
                        if response_mode == "accept":
                            print(f"[{name}] → accept")
                            await send_action(ws, match_id, {"action": "accept_double"})
                        else:
                            print(f"[{name}] → drop")
                            await send_action(ws, match_id, {"action": "drop_double"})

                elif ptype == "double_accepted":
                    d = payload["data"]
                    print(f"[{name}] accepted by {d['accepted_by'][:8]} cube={d['cube_value']} owner={d['cube_owner'][:8]}")
                    if d["accepted_by"] != my_id:
                        # We're the offeror - forfeit to settle at cube=2
                        print(f"[{name}] → forfeit (to settle)")
                        await send_action(ws, match_id, {"action": "forfeit"})

                elif ptype == "game_ended":
                    d = payload["data"]
                    print(f"[{name}] ENDED winner={d['winner'][:8]} reason={d['reason']} cube={d.get('cube_value', 1)}")
                    break

        except asyncio.TimeoutError:
            print(f"[{name}] listening timeout")

    await asyncio.sleep(2)
    acct2 = get_account(token)
    after = json.loads(acct2["wallet"])["coins"]
    print(f"[{name}] wallet: {before} → {after} (net {after-before:+d})")
    return before, after


async def test_accept():
    print("\n" + "="*60)
    print("TEST 1: ACCEPT DOUBLE → settle at cube=2")
    print("Expected: offeror -20, acceptor +20 (for bet=10)")
    print("="*60)
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10, "accept"),
        session("P2", "player2@test.com", "TestPass123!", 10, "accept"),
    )


async def test_drop():
    print("\n" + "="*60)
    print("TEST 2: DROP DOUBLE → settle at cube=1")
    print("Expected: offeror +10, dropper -10 (for bet=10)")
    print("="*60)
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10, "drop"),
        session("P2", "player2@test.com", "TestPass123!", 10, "drop"),
    )


async def main():
    await test_accept()
    await test_drop()


asyncio.run(main())
