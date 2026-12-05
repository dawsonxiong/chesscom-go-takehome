#!/usr/bin/env bash
# End-to-end API check: drives a full game over HTTP and asserts the server
# enforces every rule at the HTTP boundary. Requires curl and jq.
#   ./scripts/smoke.sh [base-url]    (default http://localhost:8080)
set -euo pipefail
BASE="${1:-http://localhost:8080}"
pass=0
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT

# req METHOD PATH [TOKEN] [JSON] -> sets $STATUS and $BODY
req() {
  local method=$1 path=$2 token=${3:-} data=${4:-}
  local args=(-s -o $TMP/body -w '%{http_code}' -X "$method" "$BASE$path" -H 'Content-Type: application/json')
  [[ -n $token ]] && args+=(-H "Authorization: Bearer $token")
  [[ -n $data ]] && args+=(-d "$data")
  STATUS=$(curl "${args[@]}")
  BODY=$(cat $TMP/body)
}
expect() { # expect STATUS [error-code]
  if [[ $STATUS != "$1" ]]; then echo "FAIL: expected $1 got $STATUS: $BODY"; exit 1; fi
  if [[ -n ${2:-} && $(jq -r .error.code <<<"$BODY") != "$2" ]]; then
    echo "FAIL: expected error $2 got $BODY"; exit 1
  fi
  pass=$((pass + 1))
}
num() { jq -r .moveNumber <<<"$BODY"; }
play() { # play TOKEN X Y
  req GET "/api/games/$ID"; local n; n=$(num)
  req POST "/api/games/$ID/moves" "$1" "{\"kind\":\"play\",\"x\":$2,\"y\":$3,\"moveNumber\":$n}"
}

echo "→ create / join"
req POST /api/games "" '{"size":7}';  expect 400 bad_request
req POST /api/games "" '{"size":9}';  expect 201
ID=$(jq -r .state.id <<<"$BODY"); B=$(jq -r .token <<<"$BODY")
[[ $(jq -r .state.status <<<"$BODY") == waiting ]] || { echo "FAIL: not waiting"; exit 1; }
req GET /api/games/nope;               expect 404 not_found
play "$B" 4 4;                         expect 409 waiting_for_opponent
req POST "/api/games/$ID/join";        expect 200
W=$(jq -r .token <<<"$BODY")
req POST "/api/games/$ID/join";        expect 409 seat_taken

echo "→ SSE subscriber"
curl -sN "$BASE/api/games/$ID/events" > $TMP/sse & SSE=$!
sleep 0.5

echo "→ auth, turn order, staleness"
req POST "/api/games/$ID/moves" "" '{"kind":"pass","moveNumber":0}';        expect 401 unauthorized
req POST "/api/games/$ID/moves" "bogus" '{"kind":"pass","moveNumber":0}';   expect 401 unauthorized
play "$W" 4 4;                                                              expect 403 not_your_turn
req POST "/api/games/$ID/moves" "$B" '{"kind":"play","x":4,"y":4,"moveNumber":5}'; expect 409 stale
play "$B" 9 0;                                                              expect 422 out_of_bounds

echo "→ build a ko and try to retake"
play "$B" 1 0; expect 200;  play "$W" 2 0; expect 200
play "$B" 0 1; expect 200;  play "$W" 1 1; expect 200
play "$B" 1 2; expect 200;  play "$W" 3 1; expect 200
play "$B" 8 8; expect 200;  play "$W" 2 2; expect 200
jq -e '.illegal | length == 0' <<<"$BODY" >/dev/null
play "$B" 2 1; expect 200   # captures (1,1)
[[ $(jq -r .captures.black <<<"$BODY") == 1 ]] || { echo "FAIL: capture"; exit 1; }
jq -e '.illegal[] | select(.point.x==1 and .point.y==1 and .reason=="ko")' <<<"$BODY" >/dev/null \
  || { echo "FAIL: ko point not advertised"; exit 1; }
play "$W" 1 1; expect 422 ko
play "$W" 2 1; expect 422 occupied

echo "→ pass, pass, score"
req GET "/api/games/$ID"; n=$(num)
req POST "/api/games/$ID/moves" "$W" "{\"kind\":\"pass\",\"moveNumber\":$n}"; expect 200
req POST "/api/games/$ID/moves" "$B" "{\"kind\":\"pass\",\"moveNumber\":$((n+1))}"; expect 200
[[ $(jq -r .status <<<"$BODY") == scoring ]] || { echo "FAIL: not scoring"; exit 1; }
play "$W" 5 5;                                          expect 409 game_not_active
req POST "/api/games/$ID/dead" "$W" '{"x":8,"y":8}';    expect 200
jq -e '.dead | length == 1' <<<"$BODY" >/dev/null
req POST "/api/games/$ID/dead" "$W" '{"x":5,"y":5}';    expect 422 no_stone
req POST "/api/games/$ID/accept" "$B";                  expect 200
req POST "/api/games/$ID/accept" "$W";                  expect 200
[[ $(jq -r .status <<<"$BODY") == finished ]] || { echo "FAIL: not finished"; exit 1; }
echo "   result: $(jq -r .result <<<"$BODY")"

sleep 0.3; kill $SSE 2>/dev/null || true; wait $SSE 2>/dev/null || true
events=$(grep -c '^event: state' $TMP/sse || true)
[[ $events -ge 15 ]] || { echo "FAIL: SSE delivered only $events events"; exit 1; }
echo "→ SSE delivered $events state events"

echo "→ SGF export"
code=$(curl -s -o $TMP/sgf -D $TMP/hdr -w '%{http_code}' "$BASE/api/games/$ID/sgf")
[[ $code == 200 ]] && grep -qi 'content-disposition: attachment' $TMP/hdr && grep -q '^(;GM\[1\]FF\[4\]' $TMP/sgf \
  && grep -q 'RE\[W+4.5\]' $TMP/sgf && grep -q '^;B\[ba\];W\[ca\]' $TMP/sgf || { echo "FAIL: sgf"; cat $TMP/sgf; exit 1; }
pass=$((pass + 1))

echo "→ undo by consent"
req POST /api/games "" '{"size":9}'; ID=$(jq -r .state.id <<<"$BODY"); B=$(jq -r .token <<<"$BODY")
req POST "/api/games/$ID/join"; W=$(jq -r .token <<<"$BODY")
play "$B" 2 2;                                 expect 200
[[ $(jq -r .canUndo <<<"$BODY") == black ]] || { echo "FAIL: canUndo"; exit 1; }
req POST "/api/games/$ID/undo" "$W";           expect 422 nothing_to_undo
req POST "/api/games/$ID/undo" "$B";           expect 200
req POST "/api/games/$ID/undo" "$B";           expect 409 undo_pending
req POST "/api/games/$ID/undo/accept" "$B";    expect 409 no_undo_request
req POST "/api/games/$ID/undo/decline" "$W";   expect 200
req POST "/api/games/$ID/undo" "$B";           expect 409 undo_declined
play "$W" 6 6;                                 expect 200
req POST "/api/games/$ID/undo" "$W";           expect 200
req POST "/api/games/$ID/undo/accept" "$B";    expect 200
jq -e '.moveNumber == 1 and .toMove == "white" and (.moves | length) == 1 and .undoRequest == null' <<<"$BODY" >/dev/null \
  || { echo "FAIL: undo not applied: $BODY"; exit 1; }
play "$W" 6 6;                                 expect 200   # same move is legal again

echo "→ creator picks a colour"
MAIN=$ID
req POST /api/games "" '{"size":9,"color":"purple"}';  expect 400 bad_request
req POST /api/games "" '{"size":9,"color":"white"}';   expect 201
ID=$(jq -r .state.id <<<"$BODY"); W=$(jq -r .token <<<"$BODY")
jq -e '.color == "white" and .state.seats.black == false and .state.seats.white' <<<"$BODY" >/dev/null \
  || { echo "FAIL: creator not seated as white: $BODY"; exit 1; }
play "$W" 4 4;                         expect 409 waiting_for_opponent
req POST "/api/games/$ID/join";        expect 200
[[ $(jq -r .color <<<"$BODY") == black ]] || { echo "FAIL: joiner not given the open black seat"; exit 1; }
B=$(jq -r .token <<<"$BODY")
play "$W" 4 4;                         expect 403 not_your_turn   # Black still moves first
play "$B" 4 4;                         expect 200
req POST /api/games "" '{"size":9,"color":"random"}';  expect 201
c=$(jq -r .color <<<"$BODY")
jq -e --arg c "$c" '($c == "black" or $c == "white") and .state.seats[$c] and .state.status == "waiting"' <<<"$BODY" >/dev/null \
  || { echo "FAIL: random seat: $BODY"; exit 1; }

echo "→ player names"
req POST /api/games "" "{\"size\":9,\"name\":\"$(printf 'a%.0s' {1..25})\"}";  expect 400 bad_request
req POST /api/games "" '{"size":9,"name":"  Ada   Lovelace "}';            expect 201
ID=$(jq -r .state.id <<<"$BODY")
jq -e '.state.names == {"black":"Ada Lovelace","white":null}' <<<"$BODY" >/dev/null || { echo "FAIL: creator name: $BODY"; exit 1; }
req POST "/api/games/$ID/join" "" '{"name":"Lee"}';                      expect 200
jq -e '.state.names == {"black":"Ada Lovelace","white":"Lee"}' <<<"$BODY" >/dev/null || { echo "FAIL: joiner name: $BODY"; exit 1; }

echo "OK: $pass checks passed (game $MAIN)"
