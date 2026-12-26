import asyncio, base64, json, urllib.request, websockets

SERVER_KEY = "c59e02a3c351263ccffbbf376344eba9da740957104facec1b617b206b85c070"

def login():
    req = urllib.request.Request("http://127.0.0.1:7350/v2/account/authenticate/email",
        data=json.dumps({"email":"player2@test.com","password":"TestPass123!"}).encode(),
        headers={"Content-Type":"application/json","Authorization":"Basic "+base64.b64encode(f"{SERVER_KEY}:".encode()).decode()},
        method="POST")
    with urllib.request.urlopen(req) as r: return json.loads(r.read())["token"]

async def main():
    tok = login()
    print("player2 logged in, joining queue for bet=10...")
    async with websockets.connect(f"ws://127.0.0.1:7350/ws?token={tok}&status=true&format=json") as ws:
        await ws.send(json.dumps({"matchmaker_add":{
            "min_count":2,"max_count":2,"query":"+properties.bet_amount:10",
            "string_properties":{"bet_amount":"10"},"numeric_properties":{"bet_amount":10}
        }}))
        match_id = None
        while match_id is None:
            msg = json.loads(await ws.recv())
            if "matchmaker_matched" in msg:
                match_id = msg["matchmaker_matched"].get("match_id")
                print("✅ player2 MATCHED! match_id=", match_id)
        
        # 🔑 این خط حیاتی است: پیوستن به match!
        await ws.send(json.dumps({"match_join": {"match_id": match_id}}))
        print("player2 joined match — waiting for game events...")
        
        try:
            while True:
                msg = json.loads(await ws.recv())
                if "match_data" in msg:
                    md = msg["match_data"]
                    payload = json.loads(base64.b64decode(md["data"]))
                    print(f"player2 got op={md['op_code']} type={payload.get('type')}")
        except (asyncio.TimeoutError, KeyboardInterrupt):
            pass

asyncio.run(main())
