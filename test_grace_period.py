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


async def session(name, email, pwd, bet, disconnect_after_roll=False):
    token = login(email, pwd)
    acct = get_account(token)
    my_id = acct["user"]["id"]
    print(f"[{name}] id={my_id[:8]}... wallet={acct['wallet']}")

    ws = await websockets.connect(f"{WS}?token={token}&status=true&format=json")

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
            await ws.close()
            return

    await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
    print(f"[{name}] joining")

    rolled = False
    try:
        while True:
            msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=120))
            if "match_data" not in msg:
                continue
            md = msg["match_data"]
            payload = json.loads(base64.b64decode(md["data"]))
            ptype = payload.get("type")
            print(f"[{name}] {ptype}")

            if ptype == "game_start":
                if payload["data"]["current_turn"] == my_id:
                    print(f"[{name}] my turn → roll")
                    await send_action(ws, match_id, {"action": "roll_dice"})

            elif ptype == "dice_rolled":
                if payload["data"]["roller"] == my_id and not rolled:
                    rolled = True
                    if disconnect_after_roll:
                        print(f"[{name}] rolled → DISCONNECTING (grace test)")
                        await ws.close()
                        return
                    else:
                        print(f"[{name}] rolled → forfeiting")
                        await send_action(ws, match_id, {"action": "forfeit"})

            elif ptype == "player_disconnected":
                print(f"[{name}] peer disconnected: {payload['data']}")

            elif ptype == "game_ended":
                print(f"[{name}] ENDED winner={payload['data']['winner'][:8]}... reason={payload['data']['reason']}")
                break

    except asyncio.TimeoutError:
        print(f"[{name}] listening timeout")
    finally:
        try:
            await ws.close()
        except:
            pass

    await asyncio.sleep(1)
    acct2 = get_account(token)
    print(f"[{name}] wallet AFTER: {acct2['wallet']}")


async def main():
    print("=== GRACE PERIOD TEST ===")
    print("P1 will roll then DISCONNECT without forfeit.")
    print("P2 will wait ~35 seconds for grace period to expire.")
    print("Expected: P2 wins after ~30s, P1 loses bet.")
    print()
    await asyncio.gather(
        session("P1", "player1@test.com", "TestPass123!", 10, disconnect_after_roll=True),
        session("P2", "player2@test.com", "TestPass123!", 10, disconnect_after_roll=False),
    )


asyncio.run(main())
