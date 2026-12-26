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


def login(email, pwd):
    b = base64.b64encode(f"{SERVER_KEY}:".encode()).decode()
    return post("/v2/account/authenticate/email",
        {"email": email, "password": pwd}, auth=f"Basic {b}")["token"]


async def send(ws, match_id, action):
    await ws.send(json.dumps({
        "match_data_send": {
            "match_id": match_id, "op_code": 0,
            "data": base64.b64encode(json.dumps(action).encode()).decode(),
        }
    }))


async def chat_player(name, email, pwd):
    token = login(email, pwd)
    async with websockets.connect(f"{WS}?token={token}&status=true&format=json") as ws:
        await ws.send(json.dumps({"matchmaker_add": {
            "min_count": 2, "max_count": 2,
            "query": "+properties.bet_amount:0",
            "string_properties": {"bet_amount": "0"},
            "numeric_properties": {"bet_amount": 0},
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
        for _ in range(30):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=15))
                if "match_data" in msg:
                    payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                    if payload.get("type") == "game_start":
                        break
            except asyncio.TimeoutError:
                break

        if name == "P1":
            await asyncio.sleep(1)
            print(f"[{name}] SENDING: 'hello world'")
            await send(ws, match_id, {"action": "chat", "data": {"text": "hello world"}})

        for _ in range(10):
            try:
                msg = json.loads(await asyncio.wait_for(ws.recv(), timeout=5))
                if "match_data" in msg:
                    payload = json.loads(base64.b64decode(msg["match_data"]["data"]))
                    if payload.get("type") == "chat_message":
                        print(f"[{name}] RECEIVED: sender={payload['data']['sender_name']!r} text={payload['data']['text']!r}")
                        return
            except asyncio.TimeoutError:
                break


async def main():
    print("=" * 60)
    print("CHAT TEST")
    print("=" * 60)
    await asyncio.gather(
        chat_player("P1", "player1@test.com", "TestPass123!"),
        chat_player("P2", "player2@test.com", "TestPass123!"),
    )


asyncio.run(main())
