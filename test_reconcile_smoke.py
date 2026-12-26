import asyncio, base64, json, sys, urllib.request

BASE = "http://127.0.0.1:7350"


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


def call_rpc(token, rpc_id, payload=""):
    """Call RPC with ?unwrap → get payload directly as JSON."""
    url = f"{BASE}/v2/rpc/{rpc_id}?unwrap"
    body = json.dumps(payload).encode() if payload else b'{}'
    req = urllib.request.Request(url, data=body,
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
        }, method="POST")
    with urllib.request.urlopen(req) as r:
        raw = r.read().decode()
    return json.loads(raw)


def main():
    print("=" * 60)
    print("RECONCILE RPC — SMOKE TEST")
    print("=" * 60)

    token = login("player1@test.com", "TestPass123!")
    print(f"[1] logged in")

    print(f"[2] calling reconcile RPC (expect refunded=0 — no orphans)")
    try:
        result = call_rpc(token, "reconcile", {})
        print(f"    response: {result}")
        if isinstance(result, dict) and "refunded" in result:
            n = result["refunded"]
            print(f"    refunded = {n}")
            if n == 0:
                print("✅ RECONCILE SMOKE TEST PASSED (no orphans, returned 0)")
            else:
                print(f"⚠️  reconcile refunded {n} — there ARE orphans (expected 0 in fresh state)")
        else:
            print(f"❌ unexpected response format: {result}")
    except urllib.error.HTTPError as e:
        body = e.read().decode() if hasattr(e, 'read') else ''
        print(f"❌ HTTP {e.code}: {body}")
    except Exception as e:
        print(f"❌ exception: {e}")


if __name__ == "__main__":
    main()
