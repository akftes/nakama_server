
============================================================
TEST 1: ACCEPT DOUBLE → settle at cube=2
Expected: offeror -20, acceptor +20 (for bet=10)
============================================================
[P1] id=17b59152 before=990
[P2] id=337c75bc before=1010
[P1] game_start
[P1] cube=1, owner=(centered)
[P2] game_start
[P2] cube=1, owner=(centered)
[P2] → offer double
[P2] double_offered
[P2] double_offered by 337c75bc cube=1→2
[P1] double_offered
[P1] double_offered by 337c75bc cube=1→2
[P1] → accept
[P1] double_accepted
[P1] accepted by 17b59152 cube=2 owner=17b59152
[P2] double_accepted
[P2] accepted by 17b59152 cube=2 owner=17b59152
[P2] → forfeit (to settle)
[P1] game_ended
[P1] ENDED winner=17b59152 reason=forfeit cube=2
[P2] game_ended
[P2] ENDED winner=17b59152 reason=forfeit cube=2
[P1] wallet: 990 → 1010 (net +20)
[P2] wallet: 1010 → 990 (net -20)

============================================================
TEST 2: DROP DOUBLE → settle at cube=1
Expected: offeror +10, dropper -10 (for bet=10)
============================================================
[P1] id=17b59152 before=1010
[P2] id=337c75bc before=990
[P1] game_start
[P1] cube=1, owner=(centered)
[P2] game_start
[P2] cube=1, owner=(centered)
[P2] → offer double
[P1] double_offered
[P1] double_offered by 337c75bc cube=1→2
[P1] → drop
[P2] double_offered
[P2] double_offered by 337c75bc cube=1→2
[P2] game_ended
[P2] ENDED winner=337c75bc reason=double_drop cube=1
[P1] game_ended
[P1] ENDED winner=337c75bc reason=double_drop cube=1
[P2] wallet: 990 → 1000 (net +10)
[P1] wallet: 1010 → 1000 (net -10)
