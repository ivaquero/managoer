#!/usr/bin/env bash
# 冒烟脚本：健康检查、登录、RBAC、M1 需求、M2 周计划（发布快照/漂移/状态机/幂等任务）、SSE。
# 用法：bash scripts/smoke.sh [base_url]
set -euo pipefail
BASE="${1:-http://127.0.0.1:8080}"
USERNAME="${MANCHA_USER:-boss}"
PASSWORD="${MANCHA_PASS:-mancha123}"
TMP="$(pwd)/.smoke-tmp"
mkdir -p "$TMP"
trap 'rm -f "$TMP"/*; rmdir "$TMP" 2>/dev/null || true' EXIT

say() { printf '\n== %s ==\n' "$1"; }
jget() { python -c "import json,sys; d=json.load(open(sys.argv[1])); print(eval(sys.argv[2], {'d': d}))" "$1" "$2"; }

say "healthz"
curl -sf "$BASE/healthz"
echo

say "login ($USERNAME)"
LOGIN_BODY="$(printf '{"username":"%s","password":"%s"}' "$USERNAME" "$PASSWORD")"
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "$LOGIN_BODY" >"$TMP/login.json"
TOKEN="$(jget "$TMP/login.json" 'd["data"]["token"]')"
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("user:", d["user"]["display_name"], d["user"]["role"], "perms:", ",".join(d["user"]["perms"]))' "$TMP/login.json"
AUTH="Authorization: Bearer $TOKEN"

say "me / plots / varieties"
curl -sf "$BASE/api/v1/me" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("me:", d["display_name"], d["role"])'
curl -sf "$BASE/api/v1/plots" -H "$AUTH" | python -c 'import json,sys; [print(" plot", p["id"], p["name"], p["owner_name"]) for p in json.load(sys.stdin)["data"]]'
curl -sf "$BASE/api/v1/varieties" -H "$AUTH" | python -c 'import json,sys; print("varieties:", len(json.load(sys.stdin)["data"]))'

say "M2 plans (current week): supply vs demand"
curl -sf "$BASE/api/v1/plans" -H "$AUTH" >"$TMP/p0.json"
python - "$TMP/p0.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("week:", d["week"], "status:", d["status"], "version:", d["version"], "demand_ref:", d["demand_ref"]["mode"], "has_drift:", d["demand_ref"]["has_drift"])
for r in d["supply"]:
    print("  %-4s 需求%6.1f 可采收%6.1f 安全库存%5.1f 可供应%6.1f 缺口%5.1f => %-8s flags=%s live=%s" % (
        r["variety_name"], r["demand_kg"], r["planned_harvest_kg"], r["safety_stock_kg"], r["supply_kg"], r["shortage_kg"], r["status"], ",".join(r["flags"]), r["live_demand_kg"]))
print("rows:", len(d["rows"]))
PY
WEEK="$(jget "$TMP/p0.json" 'd["data"]["week"]')"
PVER="$(jget "$TMP/p0.json" 'd["data"]["version"]')"
PSTATUS="$(jget "$TMP/p0.json" 'd["data"]["status"]')"

say "M1 -> M2 published week: snapshot frozen + drift detected + refresh"
if [ "$PSTATUS" = "published" ]; then
  SNAP0="$(jget "$TMP/p0.json" 'd["data"]["supply"][0]["demand_kg"]')"
  LIVE0="$(jget "$TMP/p0.json" 'd["data"]["supply"][0]["live_demand_kg"]')"
  V1="$(jget "$TMP/p0.json" 'd["data"]["supply"][0]["variety_id"]')"
  DKEY="smoke-drift-$(date +%s)"
  DBODY="$(python -c 'import json,sys; print(json.dumps({"week":sys.argv[1],"source":"sales","variety_id":int(sys.argv[2]),"quantity_kg":25,"note":"smoke 漂移"}))' "$WEEK" "$V1")"
  curl -sf -X POST "$BASE/api/v1/demands" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $DKEY" -d "$DBODY" >"$TMP/d1.json"
  DID="$(jget "$TMP/d1.json" 'd["data"]["id"]')"
  curl -sf "$BASE/api/v1/plans?week=$WEEK" -H "$AUTH" >"$TMP/p1.json"
  python - "$TMP/p1.json" "$SNAP0" "$LIVE0" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; snap0=float(sys.argv[2]); live0=float(sys.argv[3])
ref=d["demand_ref"]; r0=d["supply"][0]
ov=float(r0["demand_kg"]); lv=float(r0["live_demand_kg"])
print("after M1 write (+25): has_drift=%s drift=%s" % (ref["has_drift"], [(x["variety_name"],x["snapshot_kg"],x["live_kg"],x["delta_kg"]) for x in ref["drift"][:3]]))
print("snapshot frozen: supply.demand_kg=%.1f (before %.1f) live=%.1f (before %.1f) flags=%s" % (ov, snap0, lv, live0, ",".join(r0["flags"])))
assert ref["has_drift"] and "drift" in r0["flags"]
assert abs(ov-snap0)<0.01, "snapshot must stay frozen"
assert abs(lv-live0-25)<0.01, "live demand must follow M1"
ent=[x for x in ref["drift"] if x["variety_id"]==r0["variety_id"]]
assert ent and abs(ent[0]["live_kg"]-lv)<0.01 and abs(ent[0]["snapshot_kg"]-ov)<0.01
assert abs(ent[0]["delta_kg"]-(ent[0]["live_kg"]-ent[0]["snapshot_kg"]))<0.01
PY
  curl -sf "$BASE/api/v1/dashboard/summary?week=$WEEK" -H "$AUTH" >"$TMP/s1.json"
  python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("dashboard warnings:", d["warnings"])' "$TMP/s1.json"
  PVER="$(jget "$TMP/p1.json" 'd["data"]["version"]')"
  RKEY="smoke-refresh-$(date +%s)"
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$WEEK/refresh-demand" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $RKEY" -d "{\"version\":$PVER}" >"$TMP/r1.json"
  NV="$(jget "$TMP/r1.json" 'd["data"]["version"]')"
  python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("refresh-demand: version", d["version"], "has_drift", d["demand_ref"]["has_drift"], "warnings", d["warnings"])' "$TMP/r1.json"
  curl -sf -X DELETE "$BASE/api/v1/demands/$DID" -H "$AUTH" >/dev/null
  RKEY2="smoke-refresh2-$(date +%s)"
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$WEEK/refresh-demand" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $RKEY2" -d "{\"version\":$NV}" >"$TMP/r2.json"
  python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("refresh after cleanup: version", d["version"], "has_drift", d["demand_ref"]["has_drift"])' "$TMP/r2.json"
else
  echo "current week is not published, skip drift test"
fi

say "M2 draft week: live M1 follow (next week)"
NEXTWEEK="$(date -d '+7 day' +%G-W%V)"
curl -sf "$BASE/api/v1/plans?week=$NEXTWEEK" -H "$AUTH" >"$TMP/pn.json"
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("next week:", d["week"], "status:", d["status"], "mode:", d["demand_ref"]["mode"]); [print("  %-4s demand=%.1f supply=%.1f status=%s flags=%s" % (r["variety_name"], r["demand_kg"], r["supply_kg"], r["status"], ",".join(r["flags"]))) for r in d["supply"]]' "$TMP/pn.json"
DKEY="smoke-live-$(date +%s)"
DBODY="$(python -c 'import json,sys; print(json.dumps({"week":sys.argv[1],"source":"dining","variety_id":3,"quantity_kg":15,"note":"smoke 草稿实时"}))' "$NEXTWEEK")"
curl -sf -X POST "$BASE/api/v1/demands" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $DKEY" -d "$DBODY" >"$TMP/dl.json"
DLID="$(jget "$TMP/dl.json" 'd["data"]["id"]')"
curl -sf "$BASE/api/v1/plans?week=$NEXTWEEK" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; r=[x for x in d["supply"] if x["variety_id"]==3][0]; print("draft after M1 write: mode", d["demand_ref"]["mode"], "variety 上海青 demand", r["demand_kg"], "live", r["live_demand_kg"], "flags", r["flags"])'
curl -sf -X DELETE "$BASE/api/v1/demands/$DLID" -H "$AUTH" >/dev/null

say "M2 plan row CRUD + publish/unpublish + idempotent tasks (smoke week)"
SMOKE_WEEK="$(date -d '+21 day' +%G-W%V)"
read -r SOW TRANS HS HE MON <<EOF
$(python - "$SMOKE_WEEK" <<'PY'
import datetime,sys
y,w=sys.argv[1].split('-W'); mon=datetime.date.fromisocalendar(int(y),int(w),1)
f=lambda d: d.isoformat()
print(f(mon-datetime.timedelta(days=20)), f(mon-datetime.timedelta(days=10)), f(mon+datetime.timedelta(days=1)), f(mon+datetime.timedelta(days=2)), f(mon))
PY
)
EOF
echo "smoke week=$SMOKE_WEEK monday=$MON window=$HS~$HE"
curl -sf "$BASE/api/v1/plans?week=$SMOKE_WEEK" -H "$AUTH" >"$TMP/ps0.json"
# 清理历史冒烟残留（若上次异常退出留下草稿态计划行）
OLD_ROWS="$(jget "$TMP/ps0.json" 'len(d["data"]["rows"])')"
if [ "$OLD_ROWS" != "0" ]; then
  python - "$TMP/ps0.json" <<'PY' >"$TMP/old_ids.txt"
import json,sys
for r in json.load(open(sys.argv[1]))["data"]["rows"]:
    print(r["id"])
PY
  for rid in $(cat "$TMP/old_ids.txt"); do curl -sf -X DELETE "$BASE/api/v1/plans/$rid" -H "$AUTH" >/dev/null || true; done
fi
SV0="$(jget "$TMP/ps0.json" 'd["data"]["version"]')"
SS0="$(jget "$TMP/ps0.json" 'd["data"]["status"]')"
if [ "$SS0" = "draft" ]; then
  NEWBODY="$(python - "$SMOKE_WEEK" "$SOW" "$TRANS" "$HS" "$HE" <<'PY'
import json,sys
week,sow,tr,hs,he=sys.argv[1:6]
print(json.dumps({"week":week,"plot_id":1,"variety_id":3,"area_mu":1.0,"sow_date":sow,"transplant_date":tr,"harvest_start":hs,"harvest_end":he,"owner_user_id":3,"expected_harvest_kg":40,"destination":"销售/配送"}))
PY
  )"
  curl -sf -X POST "$BASE/api/v1/plans" -H "$AUTH" -H "Content-Type: application/json" -d "$NEWBODY" >"$TMP/row1.json"
  RID="$(jget "$TMP/row1.json" 'd["data"]["id"]')"
  echo "created plan row #$RID"
  curl -sf "$BASE/api/v1/plans?week=$SMOKE_WEEK" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; r=[x for x in d["supply"] if x["variety_id"]==3][0]; print("after create: planned=%.1f status=%s flags=%s" % (r["planned_harvest_kg"], r["status"], r["flags"]))'
  curl -sf -X PATCH "$BASE/api/v1/plans/$RID" -H "$AUTH" -H "Content-Type: application/json" -d '{"expected_harvest_kg":45}' | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("patched row:", d["id"], "expected", d["expected_harvest_kg"], "version", d["version"])'
  PUBKEY="smoke-pub-$(date +%s)"
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$SMOKE_WEEK/publish" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $PUBKEY" -d "{\"version\":$SV0}" >"$TMP/pub1.json"
  python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("publish#1: status", d["status"], "version", d["version"], "generated", d["generated_task_ids"], "skipped", d["skipped_tasks"]); print("  warnings:", d["warnings"])' "$TMP/pub1.json"
  PV1="$(jget "$TMP/pub1.json" 'd["data"]["version"]')"
  CT="$(curl -s -o "$TMP/c1.json" -w '%{http_code}' -X POST "$BASE/api/v1/plans" -H "$AUTH" -H "Content-Type: application/json" -d "$NEWBODY")"
  echo "create row on published week => http $CT (expect 409)"
  CT2="$(curl -s -o "$TMP/c2.json" -w '%{http_code}' -X PATCH "$BASE/api/v1/plans/$RID" -H "$AUTH" -H "Content-Type: application/json" -d '{"expected_harvest_kg":50}')"
  echo "patch row on published week => http $CT2 (expect 409)"
  CT3="$(curl -s -o "$TMP/c3.json" -w '%{http_code}' -X POST "$BASE/api/v1/plan-weeks/$SMOKE_WEEK/publish" -H "$AUTH" -H "Content-Type: application/json" -d "{\"version\":$PV1}")"
  echo "publish again => http $CT3 (expect 409)"
  CT4="$(curl -s -o "$TMP/c4.json" -w '%{http_code}' -X POST "$BASE/api/v1/plan-weeks/$SMOKE_WEEK/unpublish" -H "$AUTH" -H "Content-Type: application/json" -d "{\"version\":$SV0}")"
  echo "unpublish with stale version => http $CT4 (expect 409)"
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$SMOKE_WEEK/unpublish" -H "$AUTH" -H "Content-Type: application/json" -d "{\"version\":$PV1}" >"$TMP/unpub.json"
  UV="$(jget "$TMP/unpub.json" 'd["data"]["version"]')"
  python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("unpublish: status", d["status"], "version", d["version"])' "$TMP/unpub.json"
  curl -sf -X POST "$BASE/api/v1/plans" -H "$AUTH" -H "Content-Type: application/json" -d "$NEWBODY" >"$TMP/row2.json"
  RID2="$(jget "$TMP/row2.json" 'd["data"]["id"]')"
  PUBKEY2="smoke-pub2-$(date +%s)"
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$SMOKE_WEEK/publish" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $PUBKEY2" -d "{\"version\":$UV}" >"$TMP/pub2.json"
  python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("publish#2: version", d["version"], "generated", d["generated_task_ids"], "skipped", d["skipped_tasks"])' "$TMP/pub2.json"
  PV2="$(jget "$TMP/pub2.json" 'd["data"]["version"]')"
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$SMOKE_WEEK/unpublish" -H "$AUTH" -H "Content-Type: application/json" -d "{\"version\":$PV2}" >"$TMP/unpub2.json"
  curl -sf "$BASE/api/v1/plans?week=$SMOKE_WEEK" -H "$AUTH" >"$TMP/ps9.json"
  python - "$TMP/ps9.json" <<'PY' >"$TMP/end_ids.txt"
import json,sys
for r in json.load(open(sys.argv[1]))["data"]["rows"]:
    print(r["id"])
PY
  for rid in $(cat "$TMP/end_ids.txt"); do curl -sf -X DELETE "$BASE/api/v1/plans/$rid" -H "$AUTH" >/dev/null || true; done
  echo "cleanup: smoke week rows removed, week left as draft"
else
  echo "smoke week $SMOKE_WEEK is $SS0 (not draft), skip state machine test"
fi

say "tasks"
curl -sf "$BASE/api/v1/tasks" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("tasks:", len(d)); [print(" ", t["id"], t["title"], t["assignee_name"], t["due_date"], t["status"], "overdue" if t["overdue"] else "") for t in d[:6]]'

say "dashboard"
curl -sf "$BASE/api/v1/dashboard/summary" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print(json.dumps(d, ensure_ascii=False, indent=2))'

say "M1 demands: list / summary / create / replay / delete (draft week unaffected above)"
curl -sf "$BASE/api/v1/demands" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("entries:", len(d)); [print(" ", e["id"], e["source_label"], e["variety_name"], e["quantity_kg"], "kg", "by", e["created_by_name"]) for e in d[:5]]'
curl -sf "$BASE/api/v1/demands/summary" -H "$AUTH" >"$TMP/ds0.json"
TOTAL0="$(jget "$TMP/ds0.json" 'd["data"]["total_kg"]')"
WEEK0="$(jget "$TMP/ds0.json" 'd["data"]["week"]')"
DKEY="smoke-demand-$(date +%s)"
DBODY="$(printf '{"week":"%s","source":"sales","variety_id":1,"quantity_kg":25,"note":"smoke 需求"}' "$WEEK0")"
curl -sf -X POST "$BASE/api/v1/demands" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $DKEY" -d "$DBODY" >"$TMP/d1.json"
curl -sf -X POST "$BASE/api/v1/demands" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $DKEY" -d "$DBODY" >"$TMP/d2.json"
DID1="$(jget "$TMP/d1.json" 'd["data"]["id"]')"
DID2="$(jget "$TMP/d2.json" 'd["data"]["id"]')"
echo "demand id first=$DID1 replay=$DID2 idempotent=$([ "$DID1" = "$DID2" ] && echo yes || echo NO)"
curl -sf -X PATCH "$BASE/api/v1/demands/$DID1" -H "$AUTH" -H "Content-Type: application/json" -d '{"quantity_kg":35}' | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("patched:", d["id"], d["quantity_kg"], "kg")'
curl -sf -X DELETE "$BASE/api/v1/demands/$DID1" -H "$AUTH" | python -c 'import json,sys; print("deleted:", json.load(sys.stdin)["data"])'
curl -sf "$BASE/api/v1/demands/summary" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("summary after cleanup: total", d["total_kg"], "entries", d["entry_count"])'

say "SSE + idempotent task create"
SUBJECT="$(date +%Y-%m-%d)"
DUE="$(date -d "+2 day" +%Y-%m-%d 2>/dev/null || date -v+2d +%Y-%m-%d)"
timeout 6 curl -sN "$BASE/api/v1/events?topics=warning,task,rectification" -H "$AUTH" >"$TMP/sse.txt" &
SSE_PID=$!
sleep 1
KEY="smoke-$(date +%s)"
BODY="$(printf '{"title":"冒烟测试任务 %s","task_type":"田管","assignee_id":3,"checker_id":2,"due_date":"%s","note":"smoke"}' "$SUBJECT" "$DUE")"
curl -sf -X POST "$BASE/api/v1/tasks" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $KEY" -d "$BODY" >"$TMP/t1.json"
curl -sf -X POST "$BASE/api/v1/tasks" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $KEY" -d "$BODY" >"$TMP/t2.json"
ID1="$(jget "$TMP/t1.json" 'd["data"]["id"]')"
ID2="$(jget "$TMP/t2.json" 'd["data"]["id"]')"
echo "task id first=$ID1 replay=$ID2 idempotent=$([ "$ID1" = "$ID2" ] && echo yes || echo NO)"
wait $SSE_PID || true
say "SSE stream captured"
head -12 "$TMP/sse.txt"

say "RBAC (worker: read plans ok, manage plans / create task / demand expecting 403)"
LOGIN_W="$(printf '{"username":"worker","password":"%s"}' "$PASSWORD")"
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "$LOGIN_W" >"$TMP/login_w.json"
TOKEN_W="$(jget "$TMP/login_w.json" 'd["data"]["token"]')"
CODE_PLAN="$(curl -s -o "$TMP/w0.json" -w '%{http_code}' "$BASE/api/v1/plans" -H "Authorization: Bearer $TOKEN_W")"
echo "worker GET plans http=$CODE_PLAN (expect 200)"
CODE="$(curl -s -o "$TMP/w.json" -w '%{http_code}' -X POST "$BASE/api/v1/tasks" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d "$BODY")"
echo "task http=$CODE body=$(cat "$TMP/w.json")"
CODE2="$(curl -s -o "$TMP/w2.json" -w '%{http_code}' -X POST "$BASE/api/v1/demands" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"week":"2026-W52","source":"sales","variety_id":1,"quantity_kg":5}')"
echo "demand http=$CODE2 body=$(cat "$TMP/w2.json")"
CODE3="$(curl -s -o "$TMP/w3.json" -w '%{http_code}' -X POST "$BASE/api/v1/plan-weeks/$NEXTWEEK/publish" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"version":1}')"
echo "publish plan http=$CODE3 body=$(cat "$TMP/w3.json")"

say "M3 upload image (multipart) + static access + sha256 dedup + invalid reject"
python - ".smoke-tmp/field.png" <<'PY'
import base64,sys
# 1x1 PNG
open(sys.argv[1],'wb').write(base64.b64decode('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=='))
PY
UPCODE="$(curl -s -o "$TMP/up1.json" -w '%{http_code}' -X POST "$BASE/api/v1/uploads" -H "$AUTH" -F "file=@.smoke-tmp/field.png;type=image/png")"
echo "upload http=$UPCODE (expect 201)"
UPURL="$(jget "$TMP/up1.json" 'd["data"]["url"]')"
UPSHA="$(jget "$TMP/up1.json" 'd["data"]["sha256"]')"
echo "uploaded url=$UPURL sha256=$UPSHA"
UPSTAT="$(curl -s -o /dev/null -w '%{http_code}' "$BASE$UPURL")"
echo "static GET $UPURL => http $UPSTAT (expect 200)"
test "$UPSTAT" = "200"
curl -sf -X POST "$BASE/api/v1/uploads" -H "$AUTH" -F "file=@.smoke-tmp/field.png;type=image/png" >"$TMP/up2.json"
UPSHA2="$(jget "$TMP/up2.json" 'd["data"]["sha256"]')"
UPURL2="$(jget "$TMP/up2.json" 'd["data"]["url"]')"
echo "dedup same url=$([ "$UPURL" = "$UPURL2" ] && echo yes || echo NO) sha=$([ "$UPSHA" = "$UPSHA2" ] && echo yes || echo NO)"
echo "not an image" >"$TMP/not.txt"
UPBAD="$(curl -s -o "$TMP/upbad.json" -w '%{http_code}' -X POST "$BASE/api/v1/uploads" -H "$AUTH" -F "file=@.smoke-tmp/not.txt")"
echo "upload txt http=$UPBAD (expect 400) body=$(cat "$TMP/upbad.json")"

say "M3 execution record: auto batch code + photo + duplicate batch 409 + edit/delete"
TODAY="$(date +%Y-%m-%d)"
SKEY="smoke-m3-task-$(date +%s)"
SBODY="$(printf '{"title":"冒烟执行任务 %s","task_type":"田管","assignee_id":3,"due_date":"%s","note":"smoke-m3"}' "$(date +%s)" "$TODAY")"
curl -sf -X POST "$BASE/api/v1/tasks" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: $SKEY" -d "$SBODY" >"$TMP/m3task.json"
M3TID="$(jget "$TMP/m3task.json" 'd["data"]["id"]')"
echo "smoke task #$M3TID"
EBODY="$(python - "$TODAY" "${UPURL#/}" <<'PY'
import json,sys
print(json.dumps({"batch_code":"","input_items":"复合肥 2kg","photos":["/"+sys.argv[2]],"work_date":sys.argv[1],"quantity_kg":3.5}))
PY
)"
EKEY="smoke-m3-exec-$(date +%s)"
curl -sf -X POST "$BASE/api/v1/tasks/$M3TID/executions" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -H "Idempotency-Key: $EKEY" -d "$EBODY" >"$TMP/ex1.json"
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("execution:", d["id"], "batch", d["batch_code"], "date", d["work_date"], "qty", d["quantity_kg"], "photos", len(d["photos"]), "by", d["recorded_by_name"]); assert d["batch_code"].startswith("SC-")' "$TMP/ex1.json"
EXID="$(jget "$TMP/ex1.json" 'd["data"]["id"]')"
BATCH1="$(jget "$TMP/ex1.json" 'd["data"]["batch_code"]')"
DUPBODY="$(python -c 'import json,sys; print(json.dumps({"batch_code":sys.argv[1],"work_date":sys.argv[2],"quantity_kg":1}))' "$BATCH1" "$TODAY")"
DUPCODE="$(curl -s -o "$TMP/exdup.json" -w '%{http_code}' -X POST "$BASE/api/v1/tasks/$M3TID/executions" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d "$DUPBODY")"
echo "duplicate batch_code => http $DUPCODE (expect 409) body=$(cat "$TMP/exdup.json")"
TASKS_W="$(curl -sf "$BASE/api/v1/tasks" -H "Authorization: Bearer $TOKEN_W")"
echo "$TASKS_W" >"$TMP/tw.json"
python - "$TMP/tw.json" "$M3TID" <<'PY'
import json,sys
tasks=json.load(open(sys.argv[1]))["data"]; tid=int(sys.argv[2])
t=[x for x in tasks if x["id"]==tid][0]
print("task after exec:", t["status"], "exec_count", t["execution_count"], "executed_kg", t["executed_kg"], "last", t["last_execution_date"])
assert t["status"]=="in_progress" and t["execution_count"]>=1
PY
curl -sf "$BASE/api/v1/executions?task_id=$M3TID" -H "Authorization: Bearer $TOKEN_W" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("executions by task:", len(d), [e["batch_code"] for e in d])'
curl -sf -X PATCH "$BASE/api/v1/executions/$EXID" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"quantity_kg":5,"abnormal":"叶片轻微发黄"}' >"$TMP/exupd.json"
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("patched execution:", d["id"], "qty", d["quantity_kg"], "abnormal", d["abnormal"])' "$TMP/exupd.json"

say "M3 task status transitions + reopen permission + execution delete"
curl -s -o "$TMP/st1.json" -w 'worker start/complete => http %{http_code}\n' -X PATCH "$BASE/api/v1/tasks/$M3TID/status" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"status":"done"}'
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("task status:", d["status"], "completed_at:", d.get("completed_at")); assert d["status"]=="done" and d.get("completed_at")' "$TMP/st1.json"
REOPEN_CODE="$(curl -s -o "$TMP/st2.json" -w '%{http_code}' -X PATCH "$BASE/api/v1/tasks/$M3TID/status" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"status":"in_progress"}')"
echo "worker reopen done task => http $REOPEN_CODE (expect 403)"
curl -sf -X PATCH "$BASE/api/v1/tasks/$M3TID/status" -H "$AUTH" -H "Content-Type: application/json" -d '{"status":"in_progress"}' | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("boss reopen:", d["status"]); assert d["status"]=="in_progress"'
curl -sf -X DELETE "$BASE/api/v1/executions/$EXID" -H "Authorization: Bearer $TOKEN_W" | python -c 'import json,sys; print("deleted execution:", json.load(sys.stdin)["data"])'

say "M3 RBAC: inspector upload allowed for inspection, execution denied; employee sees own scope"
LOGIN_I="$(printf '{"username":"inspector","password":"%s"}' "$PASSWORD")"
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "$LOGIN_I" >"$TMP/login_i.json"
TOKEN_I="$(jget "$TMP/login_i.json" 'd["data"]["token"]')"
INSPUID="$(jget "$TMP/login_i.json" 'd["data"]["user"]["id"]')"
IUP="$(curl -s -o "$TMP/iup.json" -w '%{http_code}' -X POST "$BASE/api/v1/uploads" -H "Authorization: Bearer $TOKEN_I" -F "file=@.smoke-tmp/field.png;type=image/png")"
echo "inspector upload => http $IUP (expect 201)"
IEX="$(curl -s -o "$TMP/iex.json" -w '%{http_code}' -X POST "$BASE/api/v1/tasks/$M3TID/executions" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" -d "{\"work_date\":\"$TODAY\"}")"
echo "inspector create execution => http $IEX (expect 403)"
IGET="$(curl -s -o "$TMP/iget.json" -w '%{http_code}' "$BASE/api/v1/executions" -H "Authorization: Bearer $TOKEN_I")"
echo "inspector list executions => http $IGET (expect 200)"
LOGIN_E="$(printf '{"username":"employee","password":"%s"}' "$PASSWORD")"
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "$LOGIN_E" >"$TMP/login_e.json"
TOKEN_E="$(jget "$TMP/login_e.json" 'd["data"]["token"]')"
EMPUID="$(jget "$TMP/login_e.json" 'd["data"]["user"]["id"]')"
curl -sf "$BASE/api/v1/tasks" -H "Authorization: Bearer $TOKEN_E" >"$TMP/et.json"
python - "$TMP/et.json" "$EMPUID" <<'PY'
import json,sys
tasks=json.load(open(sys.argv[1]))["data"]; uid=int(sys.argv[2])
print("employee visible tasks:", len(tasks))
assert all(t["assignee_id"]==uid for t in tasks), "employee must only see own tasks"
PY
curl -sf "$BASE/api/v1/executions" -H "Authorization: Bearer $TOKEN_E" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print("employee visible executions:", len(d)); assert len(d)==0'

say "M4 inspection: all-pass auto closed + fail requires remark + future date rejected + role guards"
DUE2="$(date -d "+2 day" +%Y-%m-%d 2>/dev/null || date -v+2d +%Y-%m-%d)"
TOMORROW="$(date -d "+1 day" +%Y-%m-%d 2>/dev/null || date -v+1d +%Y-%m-%d)"
python - "$TMP/ins_ok.json" <<'PY'
import json,sys
json.dump({"check_type":"daily","title":"冒烟检查（全部通过）","items":[{"name":"环境与设施卫生","result":"pass"},{"name":"病虫害情况","result":"na"}]}, open(sys.argv[1],"w",encoding="utf-8"), ensure_ascii=False)
PY
curl -sf -X POST "$BASE/api/v1/inspections" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-m4-ok-$(date +%s)" --data-binary @"$TMP/ins_ok.json" >"$TMP/ins1.json"
IN1="$(jget "$TMP/ins1.json" 'd["data"]["id"]')"
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("all-pass inspection:", d["id"], d["status"], "fail", d["fail_count"], "items", d["item_count"]); assert d["status"]=="closed" and d["fail_count"]==0' "$TMP/ins1.json"
python - "$TMP/ins_bad.json" "$TOMORROW" <<'PY'
import json,sys
json.dump({"check_type":"daily","title":"冒烟异常无说明","items":[{"name":"病虫害情况","result":"fail"}]}, open(sys.argv[1],"w",encoding="utf-8"), ensure_ascii=False)
json.dump({"check_type":"daily","title":"冒烟未来日期","check_date":sys.argv[2],"items":[{"name":"环境与设施卫生","result":"pass"}]}, open(sys.argv[1]+".future","w",encoding="utf-8"), ensure_ascii=False)
PY
CODE_NOREMARK="$(curl -s -o "$TMP/ins_badr.json" -w '%{http_code}' -X POST "$BASE/api/v1/inspections" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" --data-binary @"$TMP/ins_bad.json")"
echo "inspection fail without remark => http $CODE_NOREMARK (expect 400) body=$(cat "$TMP/ins_badr.json")"
CODE_FUTURE="$(curl -s -o "$TMP/ins_fut.json" -w '%{http_code}' -X POST "$BASE/api/v1/inspections" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" --data-binary @"$TMP/ins_bad.json.future")"
echo "inspection future date => http $CODE_FUTURE (expect 400)"
CODE_WINSP="$(curl -s -o "$TMP/ins_w.json" -w '%{http_code}' -X POST "$BASE/api/v1/inspections" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" --data-binary @"$TMP/ins_ok.json")"
echo "worker create inspection => http $CODE_WINSP (expect 403)"

say "M4 rectification: item-level 409 / photos carried / worker rectify / inspector review / auto close"
python - "$TMP/ins_fail.json" "${UPURL#/}" <<'PY'
import json,sys
json.dump({"check_type":"daily","title":"冒烟检查（发现异常）","plot_id":1,"target_user_id":3,"note":"smoke-m4","photos":["/"+sys.argv[2]],
 "items":[{"name":"环境与设施卫生","result":"pass"},{"name":"病虫害情况","result":"fail","remark":"叶片发现蚜虫，部分叶面发黄"}]},
 open(sys.argv[1],"w",encoding="utf-8"), ensure_ascii=False)
PY
curl -sf -X POST "$BASE/api/v1/inspections" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-m4-fail-$(date +%s)" --data-binary @"$TMP/ins_fail.json" >"$TMP/ins2.json"
IN2="$(jget "$TMP/ins2.json" 'd["data"]["id"]')"
python - "$TMP/ins2.json" "$TMP/item2.txt" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d["status"]=="open" and d["fail_count"]==1 and len(d["photos"])==1 and d["target_user_id"]==3
it=[x for x in d["items"] if x["result"]=="fail"][0]
open(sys.argv[2],"w").write(str(it["id"]))
print("fail inspection:", d["id"], d["status"], "fail item", it["id"], "photos", len(d["photos"]))
PY
ITEM2="$(cat "$TMP/item2.txt")"
python - "$TMP/rect_body.json" "$IN2" "$ITEM2" "$DUE2" <<'PY'
import json,sys
json.dump({"inspection_id":int(sys.argv[2]),"item_id":int(sys.argv[3]),"title":"冒烟整改：蚜虫防治","issue":"叶片蚜虫","requirement":"当日喷药并复查","assignee_id":3,"due_date":sys.argv[4]}, open(sys.argv[1],"w",encoding="utf-8"), ensure_ascii=False)
PY
curl -sf -X POST "$BASE/api/v1/rectifications" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-m4-rect-$(date +%s)" --data-binary @"$TMP/rect_body.json" >"$TMP/rect1.json"
RID1="$(jget "$TMP/rect1.json" 'd["data"]["id"]')"
python - "$TMP/rect1.json" "$INSPUID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d["status"]=="pending" and d["assignee_id"]==3 and d["reviewer_id"]==int(sys.argv[2]) and len(d["photos"])==1 and d["item_name"]=="病虫害情况"
print("rectification:", d["id"], d["status"], "assignee", d["assignee_name"], "reviewer", d["reviewer_name"], "due", d["due_date"], "photos", len(d["photos"]))
PY
CODE_DUP="$(curl -s -o "$TMP/rect_dup.json" -w '%{http_code}' -X POST "$BASE/api/v1/rectifications" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" --data-binary @"$TMP/rect_body.json")"
echo "duplicate rectification for same item => http $CODE_DUP (expect 409) body=$(cat "$TMP/rect_dup.json")"
CODE_WRECT="$(curl -s -o "$TMP/rect_w.json" -w '%{http_code}' -X POST "$BASE/api/v1/rectifications" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" --data-binary @"$TMP/rect_body.json")"
echo "worker create rectification => http $CODE_WRECT (expect 403)"
CODE_EMPTY="$(curl -s -o "$TMP/rect_emp.json" -w '%{http_code}' -X PATCH "$BASE/api/v1/rectifications/$RID1/rectify" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"rectify_note":"  "}')"
echo "worker rectify empty note => http $CODE_EMPTY (expect 400)"
RUP="$(curl -s -o "$TMP/rup.json" -w '%{http_code}' -X POST "$BASE/api/v1/uploads" -H "Authorization: Bearer $TOKEN_W" -F "file=@.smoke-tmp/field.png;type=image/png")"
echo "worker upload rectify photo => http $RUP (expect 201)"
curl -sf -X PATCH "$BASE/api/v1/rectifications/$RID1/rectify" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d "{\"rectify_note\":\"已完成喷药处理\",\"rectify_photos\":[\"$UPURL\"]}" >"$TMP/rect_sub.json"
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("submitted:", d["status"], "by", d["rectified_by_name"], "photos", len(d["rectify_photos"])); assert d["status"]=="submitted" and d["rectified_by"]==3' "$TMP/rect_sub.json"
CODE_RESUB="$(curl -s -o "$TMP/rect_resub.json" -w '%{http_code}' -X PATCH "$BASE/api/v1/rectifications/$RID1/rectify" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"rectify_note":"重复提交"}')"
echo "resubmit => http $CODE_RESUB (expect 409)"
CODE_WREV="$(curl -s -o "$TMP/rect_wrev.json" -w '%{http_code}' -X PATCH "$BASE/api/v1/rectifications/$RID1/review" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"approved":true}')"
echo "worker review => http $CODE_WREV (expect 403)"
curl -sf -X PATCH "$BASE/api/v1/rectifications/$RID1/review" -H "Authorization: Bearer $TOKEN_I" -H "Content-Type: application/json" -d '{"approved":true,"review_note":"复查通过"}' >"$TMP/rect_closed.json"
python -c 'import json,sys; d=json.load(open(sys.argv[1]))["data"]; print("reviewed:", d["status"], "by", d["reviewed_by_name"], "on_time", not d["overdue"]); assert d["status"]=="closed" and d["reviewed_at"]' "$TMP/rect_closed.json"
curl -sf "$BASE/api/v1/inspections" -H "Authorization: Bearer $TOKEN_I" >"$TMP/ins_list.json"
python - "$TMP/ins_list.json" "$IN2" <<'PY'
import json,sys
d=[x for x in json.load(open(sys.argv[1]))["data"] if x["id"]==int(sys.argv[2])][0]
print("inspection after close:", d["status"], "rect", d["rect_closed"], "/", d["rect_total"])
assert d["status"]=="closed" and d["rect_total"]==1 and d["rect_closed"]==1
PY
CODE_RECLOSE="$(curl -s -o "$TMP/rect_rc.json" -w '%{http_code}' -X PATCH "$BASE/api/v1/rectifications/$RID1/rectify" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"rectify_note":"已销项再提交"}')"
echo "rectify closed => http $CODE_RECLOSE (expect 409)"
CODE_DELCLOSED="$(curl -s -o "$TMP/rect_delc.json" -w '%{http_code}' -X DELETE "$BASE/api/v1/rectifications/$RID1" -H "$AUTH")"
echo "delete closed rectification => http $CODE_DELCLOSED (expect 409)"
CODE_DELIN2="$(curl -s -o "$TMP/in_del2.json" -w '%{http_code}' -X DELETE "$BASE/api/v1/inspections/$IN2" -H "$AUTH")"
echo "delete closed inspection (cascades closed rect) => http $CODE_DELIN2 (expect 200)"
CODE_DELIN1="$(curl -s -o "$TMP/in_del1.json" -w '%{http_code}' -X DELETE "$BASE/api/v1/inspections/$IN1" -H "$AUTH")"
echo "delete all-pass inspection => http $CODE_DELIN1 (expect 200)"

say "M4 dashboard rectification metrics"
curl -sf "$BASE/api/v1/dashboard/summary?week=$WEEK" -H "$AUTH" >"$TMP/dash_m4.json"
python - "$TMP/dash_m4.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("rect metrics: on_time_rate=%.2f total=%d closed=%d open=%d submitted=%d overdue=%d" % (
 d["rect_on_time_rate"], d["rect_total"], d["rect_closed"], d["rect_open"], d["rect_submitted"], d["rect_overdue"]))
assert d["rect_total"]==d["rect_open"]+d["rect_closed"]
assert 0<=d["rect_on_time_rate"]<=1
print("warnings:", d["warnings"])
PY

say "M5 performance breakdown: by user / plot / variety + P1 metrics"
curl -sf "$BASE/api/v1/dashboard/breakdown?week=$WEEK" -H "$AUTH" >"$TMP/bd.json"
python - "$TMP/bd.json" "$TMP/dash_m4.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
s=json.load(open(sys.argv[2]))["data"]
print("breakdown: user=%d plot=%d variety=%d" % (len(d["by_user"]), len(d["by_plot"]), len(d["by_variety"])))
assert d["week"] and len(d["by_user"])>0 and len(d["by_plot"])>0 and len(d["by_variety"])>0
for label in ("by_user","by_plot","by_variety"):
    for r in d[label]:
        assert 0<=r["task_on_time_rate"]<=1 and 0<=r["exec_record_rate"]<=1
        assert 0<=r["rect_on_time_rate"]<=1 and r["exec_kg"]>=0
        assert r["tasks_done"]<=r["tasks_total"]
for r in d["by_variety"]:
    assert r["demand_kg"] is not None and r["supply_kg"] is not None
print("user sample:", [(r["dim_name"], r["tasks_total"], r["tasks_done"], r["exec_kg"], r["rect_total"]) for r in d["by_user"][:4]])
print("variety sample:", [(r["dim_name"], r["demand_kg"], r["supply_kg"], r["supply_status"]) for r in d["by_variety"][:4]])
for k in ("loss_rate","quality_pass_rate","trial_success_rate"):
    assert d[k] is not None and 0 <= d[k] <= 1, (k, d[k])
    assert s[k] is not None and abs(d[k]-s[k]) < 1e-9, (k, d[k], s[k])
print("P1 metrics:", d["loss_rate"], d["quality_pass_rate"], d["trial_success_rate"])
rect_total=sum(r["rect_total"] for r in d["by_user"])
print("rect total from breakdown:", rect_total, "dashboard:", s["rect_total"])
assert rect_total==s["rect_total"]
PY
CODE_EMPBD="$(curl -s -o "$TMP/empbd.json" -w '%{http_code}' "$BASE/api/v1/dashboard/breakdown?week=$WEEK" -H "Authorization: Bearer $TOKEN_E")"
echo "employee breakdown => http $CODE_EMPBD (expect 403) body=$(cat "$TMP/empbd.json")"

say "P0 close loop: week review -> actual harvest writeback -> M2 supply recalc -> week closed"
RWEEK="$(date -d '+49 day' +%G-W%V)"
echo "review week=$RWEEK"
# 清理历史残留（草稿/已发布均可重建）
RSTATE="$(curl -sf "$BASE/api/v1/plans?week=$RWEEK" -H "$AUTH" | python -c 'import json,sys; d=json.load(sys.stdin)["data"]; print(d["status"], d["version"])')"
RSTATUS="${RSTATE% *}"
RVER="${RSTATE##* }"
if [ "$RSTATUS" = "closed" ]; then
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$RWEEK/reopen" -H "$AUTH" -H "Content-Type: application/json" -d "{\"version\":$RVER}" >/dev/null
  RVER=$((RVER + 1))
fi
if [ "$RSTATUS" = "published" ] || [ "$RSTATUS" = "closed" ]; then
  curl -sf -X POST "$BASE/api/v1/plan-weeks/$RWEEK/unpublish" -H "$AUTH" -H "Content-Type: application/json" -d "{\"version\":$RVER}" >/dev/null
  RVER=$((RVER + 1))
fi
for RID in $(curl -sf "$BASE/api/v1/plans?week=$RWEEK" -H "$AUTH" | python -c 'import json,sys; print(" ".join(str(r["id"]) for r in json.load(sys.stdin)["data"]["rows"]))'); do
  curl -sf -X DELETE "$BASE/api/v1/plans/$RID" -H "$AUTH" >/dev/null
done
RMON="$(python -c 'import datetime,sys; w=sys.argv[1]; y,wn=map(int,w.split("-W")); print((datetime.date(y,1,4)-datetime.timedelta(days=datetime.date(y,1,4).weekday())+datetime.timedelta(weeks=wn-1)).isoformat())' "$RWEEK")"
RSUN="$(python -c 'import datetime,sys; d=datetime.date.fromisoformat(sys.argv[1]); print((d+datetime.timedelta(days=6)).isoformat())' "$RMON")"
RHS="$(python -c 'import datetime,sys; d=datetime.date.fromisoformat(sys.argv[1]); print((d+datetime.timedelta(days=5)).isoformat())' "$RMON")"
RBODY="$(python - "$RWEEK" "$RMON" "$RSUN" "$RHS" <<'PY'
import json,sys
week,mon,sun,hs=sys.argv[1:5]
print(json.dumps({"week":week,"plot_id":1,"variety_id":3,"area_mu":1.0,
  "sow_date":mon,"transplant_date":mon,"harvest_start":hs,"harvest_end":sun,
  "owner_user_id":3,"expected_harvest_kg":40,"destination":"销售/配送"}))
PY
)"
curl -sf -X POST "$BASE/api/v1/plans" -H "$AUTH" -H "Content-Type: application/json" -d "$RBODY" >"$TMP/rev_row.json"
RPID="$(jget "$TMP/rev_row.json" 'd["data"]["id"]')"
RPVER="$(curl -sf "$BASE/api/v1/plans?week=$RWEEK" -H "$AUTH" | python -c 'import json,sys; print(json.load(sys.stdin)["data"]["version"])')"
curl -sf -X POST "$BASE/api/v1/plan-weeks/$RWEEK/publish" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-review-pub-$(date +%s)" -d "{\"version\":$RPVER}" >"$TMP/rev_pub.json"
curl -sf "$BASE/api/v1/plan-weeks/$RWEEK/review" -H "$AUTH" >"$TMP/rev_draft.json"
python - "$TMP/rev_draft.json" "$RPID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; pid=int(sys.argv[2])
print("review draft:", d["week"], d["week_status"], "harvests", len(d["harvests"]))
assert d["week_status"]=="published" and not d["reviewed"]
assert any(h["plan_id"]==pid and h["suggested_kg"]==40 for h in d["harvests"])
PY
RDVER="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["version"])' "$TMP/rev_draft.json")"
curl -sf -X POST "$BASE/api/v1/plan-weeks/$RWEEK/review" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-review-submit-$(date +%s)" -d "{\"version\":$RDVER,\"decisions\":\"smoke 闭环复盘\",\"harvest_confirms\":[{\"plan_id\":$RPID,\"kg\":55}]}" >"$TMP/rev_done.json"
python - "$TMP/rev_done.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("review submit:", d["status"], "v", d["version"], "confirmed", d["confirmed_rows"])
assert d["status"]=="closed" and d["confirmed_rows"]==1
PY
curl -sf "$BASE/api/v1/plans?week=$RWEEK" -H "$AUTH" >"$TMP/rev_after.json"
python - "$TMP/rev_after.json" "$RPID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; pid=int(sys.argv[2])
print("week after review:", d["status"], "v", d["version"])
assert d["status"]=="closed"
row=[r for r in d["rows"] if r["id"]==pid][0]
print("writeback actual:", row.get("actual_harvest_kg"))
assert row.get("actual_harvest_kg")==55
PY
RCVER="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["version"])' "$TMP/rev_done.json")"
CODE_REVDUP="$(curl -s -o "$TMP/rev_dup.json" -w '%{http_code}' -X POST "$BASE/api/v1/plan-weeks/$RWEEK/review" -H "$AUTH" -H "Content-Type: application/json" -d "{\"version\":$RCVER}")"
echo "resubmit closed week => http $CODE_REVDUP (expect 409)"
test "$CODE_REVDUP" = "409"
CODE_REVEMP="$(curl -s -o "$TMP/rev_emp.json" -w '%{http_code}' "$BASE/api/v1/plan-weeks/$RWEEK/review" -H "Authorization: Bearer $TOKEN_E")"
echo "employee review draft => http $CODE_REVEMP (expect 403)"
test "$CODE_REVEMP" = "403"

say "P1 modules: M6 inventory / M8 processing / M11 trial"
SUFFIX="$(date +%s)"
# M6：新建批次 → 入库 100 → 损耗 10 → 超领拒绝（剩余 90 却出库 200）
RBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"batch_code":"SMOKE-B-"+sys.argv[1],"kind":"produce","source":"harvest","name":"冒烟库存批次"}))
PY
)"
curl -sf -X POST "$BASE/api/v1/inventory/batches" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-inv-batch-$SUFFIX" -d "$RBODY" >"$TMP/inv_batch.json"
IBID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/inv_batch.json")"
for MOVE in 'in 100' 'loss 10'; do
  MT="${MOVE% *}"
  MQ="${MOVE##* }"
  MBODY="$(python - "$IBID" "$MT" "$MQ" <<'PY'
import json,sys
print(json.dumps({"batch_id":int(sys.argv[1]),"movement_type":sys.argv[2],"quantity":float(sys.argv[3]),"ref_type":"manual","note":"smoke"}))
PY
  )"
  curl -sf -X POST "$BASE/api/v1/inventory/movements" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-inv-move-$SUFFIX-$MT" -d "$MBODY" >/dev/null
done
curl -sf "$BASE/api/v1/inventory/batches" -H "$AUTH" >"$TMP/inv_list.json"
python - "$TMP/inv_list.json" "$IBID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; bid=int(sys.argv[2])
r=[x for x in d if x["id"]==bid][0]
print("inventory batch:", r["batch_code"], "in", r["in_kg"], "loss", r["loss_kg"], "balance", r["balance_kg"])
assert r["in_kg"]==100 and r["loss_kg"]==10 and r["balance_kg"]==90
PY
OVERBODY="$(python - "$IBID" <<'PY'
import json,sys
print(json.dumps({"batch_id":int(sys.argv[1]),"movement_type":"out","quantity":200,"ref_type":"manual"}))
PY
)"
CODE_OVER="$(curl -s -o "$TMP/inv_over.json" -w '%{http_code}' -X POST "$BASE/api/v1/inventory/movements" -H "$AUTH" -H "Content-Type: application/json" -d "$OVERBODY")"
echo "overdraw inventory => http $CODE_OVER (expect 409)"
test "$CODE_OVER" = "409"
# M8：新建加工批次 → 质检通过
PBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"batch_code":"SMOKE-P-"+sys.argv[1],"title":"冒烟加工批次","input_kg":10,"output_kg":8}))
PY
)"
curl -sf -X POST "$BASE/api/v1/processing/batches" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-proc-$SUFFIX" -d "$PBODY" >"$TMP/proc_batch.json"
PBID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/proc_batch.json")"
curl -sf -X POST "$BASE/api/v1/processing/batches/$PBID/check" -H "$AUTH" -H "Content-Type: application/json" -d '{"result":"passed","note":"smoke"}' >"$TMP/proc_checked.json"
python - "$TMP/proc_checked.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("processing check:", d["batch_code"], d["check_result"], d["yield_rate"])
assert d["check_result"]=="passed" and abs(d["yield_rate"]-0.8)<1e-9
PY
# M8 领用联动：新建库存批次 → 入库 → 新建加工批次 → 领用自动出库 → 重复领用 409
IBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"batch_code":"SMOKE-PIB-"+sys.argv[1],"kind":"produce","source":"harvest","name":"领用冒烟库存批次"}))
PY
)"
curl -sf -X POST "$BASE/api/v1/inventory/batches" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-pib-$SUFFIX" -d "$IBODY" >"$TMP/pi_batch.json"
PIBID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/pi_batch.json")"
curl -sf -X POST "$BASE/api/v1/inventory/movements" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-pi-in-$SUFFIX" -d "{\"batch_id\":$PIBID,\"movement_type\":\"in\",\"quantity\":100,\"ref_type\":\"harvest\"}" >/dev/null
PIBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"batch_code":"SMOKE-PI-"+sys.argv[1],"title":"领用联动冒烟批次","input_kg":0,"output_kg":0}))
PY
)"
curl -sf -X POST "$BASE/api/v1/processing/batches" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-pi-$SUFFIX" -d "$PIBODY" >"$TMP/pi_proc.json"
PIID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/pi_proc.json")"
curl -sf -X POST "$BASE/api/v1/processing/batches/$PIID/issue" -H "$AUTH" -H "Content-Type: application/json" -d "{\"source_batch_id\":$PIBID,\"quantity_kg\":25,\"note\":\"smoke issue\"}" >"$TMP/pi_issued.json"
python - "$TMP/pi_issued.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("processing issue: issued_kg", d["issued_kg"], "input_kg", d["input_kg"])
assert d["issued_kg"]==25 and d["input_kg"]==25
PY
CODE_PI_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/processing/batches/$PIID/issue" -H "$AUTH" -H "Content-Type: application/json" -d "{\"source_batch_id\":$PIBID,\"quantity_kg\":5}")"
echo "duplicate processing issue => http $CODE_PI_DUP (expect 409)"
test "$CODE_PI_DUP" = "409"
curl -sf "$BASE/api/v1/processing/issues?batch_id=$PIID" -H "$AUTH" >"$TMP/pi_issues.json"
python - "$TMP/pi_issues.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("processing issues:", len(d), "movement_id", d[0]["movement_id"] if d else None)
assert len(d)==1 and d[0]["movement_id"] is not None
PY
curl -sf "$BASE/api/v1/inventory/batches" -H "$AUTH" >"$TMP/pi_inv.json"
python - "$TMP/pi_inv.json" "$PIBID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
r=[b for b in d if b["id"]==int(sys.argv[2])][0]
print("inventory after processing issue: out",r["out_kg"],"balance",r["balance_kg"])
assert r["out_kg"]==25 and r["balance_kg"]==75
PY
# M11：新建试种批次 → 结论成功
TBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"trial_code":"SMOKE-T-"+sys.argv[1],"title":"冒烟试种批次","market_score":4,"pest_score":1,"replant_value":4}))
PY
)"
curl -sf -X POST "$BASE/api/v1/trial/batches" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-trial-$SUFFIX" -d "$TBODY" >"$TMP/trial_batch.json"
TBID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/trial_batch.json")"
curl -sf -X POST "$BASE/api/v1/trial/batches/$TBID/decide" -H "$AUTH" -H "Content-Type: application/json" -d '{"result":"success","conclusion":"smoke"}' >"$TMP/trial_decided.json"
python - "$TMP/trial_decided.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("trial decision:", d["trial_code"], d["result"])
assert d["result"]=="success"
PY
# 权限：employee 无 inventory:view / processing:view / trial:view
for EP in inventory/batches processing/batches trial/batches; do
  CODE_EP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/$EP" -H "Authorization: Bearer $TOKEN_E")"
  echo "employee $EP => http $CODE_EP (expect 403)"
  test "$CODE_EP" = "403"
done

say "P1 module: M7 sales & delivery (demand writeback + auto stock-out)"
CBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"customer_code":"SMOKE-C-"+sys.argv[1],"name":"冒烟客户","channel":"retail"}))
PY
)"
curl -sf -X POST "$BASE/api/v1/sales/customers" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-sales-customer-$SUFFIX" -d "$CBODY" >"$TMP/sales_customer.json"
CID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/sales_customer.json")"
OBODY="$(python - "$CID" "$IBID" <<'PY'
import json,sys
print(json.dumps({"customer_id":int(sys.argv[1]),"variety_id":1,"inventory_batch_id":int(sys.argv[2]),"quantity_kg":20,"unit_price":8,"note":"smoke sales"}))
PY
)"
curl -sf -X POST "$BASE/api/v1/sales/orders" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-sales-order-$SUFFIX" -d "$OBODY" >"$TMP/sales_order.json"
OID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/sales_order.json")"
curl -sf -X POST "$BASE/api/v1/sales/orders/$OID/confirm" -H "$AUTH" >"$TMP/sales_confirmed.json"
python - "$TMP/sales_confirmed.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("order confirm:", d["order_no"], d["status"], "demand_id", d.get("demand_id"))
assert d["status"]=="confirmed" and d.get("demand_id") is not None
PY
curl -sf -X POST "$BASE/api/v1/sales/orders/$OID/deliver" -H "$AUTH" -H "Content-Type: application/json" -d '{"driver":"smoke","note":"smoke delivery"}' >"$TMP/sales_delivered.json"
python - "$TMP/sales_delivered.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("order deliver:", d["order_no"], d["status"], "version", d["version"])
assert d["status"]=="delivered"
PY
curl -sf "$BASE/api/v1/sales/deliveries?order_id=$OID" -H "$AUTH" >"$TMP/sales_deliveries.json"
python - "$TMP/sales_deliveries.json" "$OID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; oid=int(sys.argv[2])
assert len(d)==1 and d[0]["order_id"]==oid and d[0]["movement_id"] is not None
print("delivery movement_id:", d[0]["movement_id"], "qty", d[0]["quantity_kg"])
PY
curl -sf "$BASE/api/v1/inventory/batches" -H "$AUTH" >"$TMP/inv_after_sale.json"
python - "$TMP/inv_after_sale.json" "$IBID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; bid=int(sys.argv[2])
r=[x for x in d if x["id"]==bid][0]
print("inventory after sale: out", r["out_kg"], "balance", r["balance_kg"])
assert r["out_kg"]==20 and r["balance_kg"]==70
PY
CODE_REDELIVER="$(curl -s -o "$TMP/sales_redeliver.json" -w '%{http_code}' -X POST "$BASE/api/v1/sales/orders/$OID/deliver" -H "$AUTH" -H "Content-Type: application/json" -d '{}')"
echo "redeliver => http $CODE_REDELIVER (expect 409)"
test "$CODE_REDELIVER" = "409"
CODE_SALES_EMP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/sales/orders" -H "Authorization: Bearer $TOKEN_E")"
echo "employee sales orders => http $CODE_SALES_EMP (expect 403)"
test "$CODE_SALES_EMP" = "403"

say "P1 module: M9 training (SOP publish + attendance + auto summary)"
SBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"doc_code":"SMOKE-SOP-"+sys.argv[1],"title":"冒烟操作规范","category":"测试","content":"步骤一"}))
PY
)"
curl -sf -X POST "$BASE/api/v1/training/sop" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-sop-$SUFFIX" -d "$SBODY" >"$TMP/sop.json"
SID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/sop.json")"
curl -sf -X POST "$BASE/api/v1/training/sop/$SID/publish" -H "$AUTH" >"$TMP/sop_pub.json"
python - "$TMP/sop_pub.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("sop publish:", d["status"], d["effective_on"])
assert d["status"]=="published" and d["effective_on"] is not None
PY
CODE_SOP_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/training/sop/$SID/publish" -H "$AUTH")"
echo "duplicate sop publish => http $CODE_SOP_DUP (expect 409)"
test "$CODE_SOP_DUP" = "409"
TRBODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"title":"冒烟培训场次","duration_min":30,"pass_score":60}))
PY
)"
curl -sf -X POST "$BASE/api/v1/training/sessions" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-tr-session-$SUFFIX" -d "$TRBODY" >"$TMP/tr_session.json"
TRID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/tr_session.json")"
curl -sf -X POST "$BASE/api/v1/training/sessions/$TRID/attendances" -H "$AUTH" -H "Content-Type: application/json" -d '{"user_id":1,"status":"present","score":85}' >"$TMP/tr_att.json"
python - "$TMP/tr_att.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("attendance:", d["user_name"], d["status"], d["score"])
assert d["status"]=="present" and d["score"]==85
PY
CODE_ATT_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/training/sessions/$TRID/attendances" -H "$AUTH" -H "Content-Type: application/json" -d '{"user_id":1,"status":"present"}')"
echo "duplicate attendance => http $CODE_ATT_DUP (expect 409)"
test "$CODE_ATT_DUP" = "409"
curl -sf "$BASE/api/v1/training/sessions" -H "$AUTH" >"$TMP/tr_sessions.json"
python - "$TMP/tr_sessions.json" "$TRID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
r=[x for x in d if x["id"]==int(sys.argv[2])][0]
print("session summary: attendees", r["attendees"], "present", r["present"], "passed", r["passed"], "avg", r["avg_score"])
assert r["attendees"]==1 and r["present"]==1 and r["passed"]==1 and r["avg_score"]==85
PY
curl -sf "$BASE/api/v1/training/stats" -H "$AUTH" >"$TMP/tr_stats.json"
python - "$TMP/tr_stats.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("training stats:", d)
assert d["sop_count"]>=1 and d["published_sop"]>=1 and d["session_count"]>=1 and d["attendees"]>=1
assert d["present_rate"] is not None and d["pass_rate"] is not None
PY
CODE_TRAIN_EMP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/training/sessions" -H "Authorization: Bearer $TOKEN_E")"
echo "employee training sessions => http $CODE_TRAIN_EMP (expect 403)"
test "$CODE_TRAIN_EMP" = "403"

say "P1 module: M10 people & discipline (duty/A-B, handover, warning evidence, improvement)"
PD_BODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"user_id":3,"post":"冒烟岗位-"+sys.argv[1],"duty":"巡查与批次记录","backup_user_id":4}))
PY
)"
curl -sf -X POST "$BASE/api/v1/people/duties" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-duty-$SUFFIX" -d "$PD_BODY" >"$TMP/pd.json"
python - "$TMP/pd.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("duty:", d["post"], "A:", d["user_name"], "B:", d["backup_user_name"])
assert d["user_name"]!="" and d["backup_user_name"]!="" and d["post"].startswith("冒烟岗位-")
PY
CODE_DUTY_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/people/duties" -H "$AUTH" -H "Content-Type: application/json" -d "$PD_BODY")"
echo "duplicate duty => http $CODE_DUTY_DUP (expect 409)"
test "$CODE_DUTY_DUP" = "409"

PH_BODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"title":"冒烟交接-"+sys.argv[1],"from_user_id":3,"to_user_id":4,"items":"待采收批次；整改照片"}))
PY
)"
curl -sf -X POST "$BASE/api/v1/people/handovers" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-ho-$SUFFIX" -d "$PH_BODY" >"$TMP/ph.json"
PHID="$(python -c 'import json,sys; print(json.load(open(sys.argv[1]))["data"]["id"])' "$TMP/ph.json")"
curl -sf -X POST "$BASE/api/v1/people/handovers/$PHID/confirm" -H "$AUTH" >"$TMP/ph_conf.json"
python - "$TMP/ph_conf.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("handover confirm:", d["from_user_name"], "->", d["to_user_name"], d["status"])
assert d["status"]=="confirmed" and d["confirmed_at"] is not None
PY
CODE_HO_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/people/handovers/$PHID/confirm" -H "$AUTH")"
echo "duplicate handover confirm => http $CODE_HO_DUP (expect 409)"
test "$CODE_HO_DUP" = "409"

PW_BODY="$(python - "$SUFFIX" <<'PY'
import json,sys
print(json.dumps({"warning_no":"W-SMOKE-"+sys.argv[1],"user_id":3,"level":"written","reason":"冒烟事由：批次登记缺失","evidence":["现场复核记录","批次台账缺失 1 条"]}))
PY
)"
curl -sf -X POST "$BASE/api/v1/people/warnings" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-warn-$SUFFIX" -d "$PW_BODY" >"$TMP/pw.json"
PWID="$(python - "$TMP/pw.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("warning:", d["warning_no"], d["level"], "evidence", len(d["evidence"]), d["status"])
assert d["status"]=="issued" and len(d["evidence"])==2 and d["user_name"]!=""
print(d["id"])
PY
)"
PWID="$(echo "$PWID" | tail -1)"
CODE_WARN_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/people/warnings" -H "$AUTH" -H "Content-Type: application/json" -d "$PW_BODY")"
echo "duplicate warning_no => http $CODE_WARN_DUP (expect 409)"
test "$CODE_WARN_DUP" = "409"
curl -sf -X POST "$BASE/api/v1/people/warnings/$PWID/acknowledge" -H "$AUTH" >"$TMP/pw_ack.json"
python - "$TMP/pw_ack.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("warning acknowledged:", d["status"], d["acknowledged_at"] is not None)
assert d["status"]=="acknowledged" and d["acknowledged_at"] is not None
PY
CODE_ACK_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/people/warnings/$PWID/acknowledge" -H "$AUTH")"
echo "duplicate acknowledge => http $CODE_ACK_DUP (expect 409)"
test "$CODE_ACK_DUP" = "409"

PI_BODY="$(python <<'PY'
import json,datetime
print(json.dumps({"goal":"两周内按批次完整登记","end_on":(datetime.date.today()+datetime.timedelta(days=14)).isoformat()}))
PY
)"
curl -sf -X POST "$BASE/api/v1/people/warnings/$PWID/improvements" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-imp-$SUFFIX" -d "$PI_BODY" >"$TMP/pi.json"
PIID="$(python - "$TMP/pi.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("improvement started:", d["warning_no"], d["result"], "end", d["end_on"])
assert d["result"]=="ongoing" and d["user_name"]!=""
print(d["id"])
PY
)"
PIID="$(echo "$PIID" | tail -1)"
CODE_IMP_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/people/warnings/$PWID/improvements" -H "$AUTH" -H "Content-Type: application/json" -d "$PI_BODY")"
echo "duplicate ongoing improvement => http $CODE_IMP_DUP (expect 409)"
test "$CODE_IMP_DUP" = "409"
curl -sf -X POST "$BASE/api/v1/people/improvements/$PIID/review" -H "$AUTH" -H "Content-Type: application/json" -d '{"result":"passed","review_note":"复查记录完整","evidence":["复查记录 5 批次均完整"]}' >"$TMP/pi_rev.json"
python - "$TMP/pi_rev.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("improvement reviewed:", d["result"], "reviewed_at", d["reviewed_at"] is not None, "evidence", len(d["evidence"]))
assert d["result"]=="passed" and d["reviewed_at"] is not None and len(d["evidence"])==1
PY
CODE_REV_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/people/improvements/$PIID/review" -H "$AUTH" -H "Content-Type: application/json" -d '{"result":"failed"}')"
echo "duplicate improvement review => http $CODE_REV_DUP (expect 409)"
test "$CODE_REV_DUP" = "409"

curl -sf "$BASE/api/v1/people/stats" -H "$AUTH" >"$TMP/people_stats.json"
python - "$TMP/people_stats.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("people stats:", d)
assert d["duty_count"]>=1 and d["handover_total"]>=1 and d["warning_count"]>=1 and d["improvement_closed"]>=1
PY
CODE_PEOPLE_EMP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/people/duties" -H "Authorization: Bearer $TOKEN_E")"
echo "employee people duties => http $CODE_PEOPLE_EMP (expect 403)"
test "$CODE_PEOPLE_EMP" = "403"
CODE_PEOPLE_WORKER="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/people/warnings" -H "Authorization: Bearer $TOKEN_W")"
echo "worker people warnings => http $CODE_PEOPLE_WORKER (expect 403)"
test "$CODE_PEOPLE_WORKER" = "403"

say "P2 module: M12 report cockpit (cockpit / weekly / monthly / snapshots / CSV export)"
curl -sf "$BASE/api/v1/reports/cockpit?week=$WEEK" -H "$AUTH" >"$TMP/rp_cockpit.json"
python - "$TMP/rp_cockpit.json" "$WEEK" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; week=sys.argv[2]
t=d["trend"]
print("cockpit:", d["week"], "trend", len(t), "metrics", len(d["metrics"]), "snapshots", d["snapshot_count"], "risks", len(d["risks"]))
assert d["week"]==week and len(t)==6 and t[5]["week"]==week and t[0]["week"]<week
assert len(d["metrics"])>0 and "leaf_supply_rate" in d["kpi"] and d["start_date"]!="" and d["end_date"]!=""
PY
curl -sf "$BASE/api/v1/reports/weekly?week=$WEEK" -H "$AUTH" >"$TMP/rp_week.json"
python - "$TMP/rp_week.json" "$WEEK" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; week=sys.argv[2]
print("weekly:", d["title"], d["period"], d["start_date"], "~", d["end_date"], "weeks", d["weeks"])
assert d["kind"]=="weekly" and d["period"]==week and d["title"]==week+" 周报" and d["weeks"]==[week]
assert d["generated_at"]!="" and len(d["kpi"])>=10
PY
MONTH="$(date +%Y-%m)"
curl -sf "$BASE/api/v1/reports/monthly?month=$MONTH" -H "$AUTH" >"$TMP/rp_month.json"
python - "$TMP/rp_month.json" "$MONTH" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; month=sys.argv[2]
print("monthly:", d["title"], d["period"], "weeks", ",".join(d["weeks"]))
assert d["kind"]=="monthly" and d["period"]==month and d["title"]==month+" 月报" and len(d["weeks"])>=1
assert d["start_date"]==month+"-01"
PY
CODE_BADWEEK="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/reports/weekly?week=2026-13" -H "$AUTH")"
echo "invalid week => http $CODE_BADWEEK (expect 400)"
test "$CODE_BADWEEK" = "400"
curl -sf -X POST "$BASE/api/v1/reports/snapshots" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-report-$SUFFIX" -d "{\"kind\":\"weekly\",\"period\":\"$WEEK\"}" >"$TMP/rp_snap.json"
python - "$TMP/rp_snap.json" "$WEEK" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; week=sys.argv[2]
print("snapshot:", d["kind"], d["period"], "v"+str(d["version"]), d["generator_name"])
assert d["kind"]=="weekly" and d["period"]==week and d["version"]>=1 and d["generator_name"]!=""
assert d["payload"]["kind"]=="weekly" and "kpi" in d["payload"]
PY
SV1="$(jget "$TMP/rp_snap.json" 'd["data"]["version"]')"
curl -sf -X POST "$BASE/api/v1/reports/snapshots" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-report-$SUFFIX" -d "{\"kind\":\"weekly\",\"period\":\"$WEEK\"}" >"$TMP/rp_snap_replay.json"
SV_REPLAY="$(jget "$TMP/rp_snap_replay.json" 'd["data"]["version"]')"
curl -sf -X POST "$BASE/api/v1/reports/snapshots" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-report2-$SUFFIX" -d "{\"kind\":\"weekly\",\"period\":\"$WEEK\"}" >"$TMP/rp_snap2.json"
SV2="$(jget "$TMP/rp_snap2.json" 'd["data"]["version"]')"
echo "snapshot version: first=v$SV1 replay=v$SV_REPLAY next=v$SV2"
test "$SV_REPLAY" = "$SV1"
test "$SV2" = "$((SV1 + 1))"
curl -sf "$BASE/api/v1/reports/snapshots?kind=weekly&limit=20" -H "$AUTH" >"$TMP/rp_snaps.json"
python - "$TMP/rp_snaps.json" "$WEEK" "$SV2" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; week=sys.argv[2]; ver=int(sys.argv[3])
hit=[s for s in d if s["period"]==week and s["version"]==ver]
print("snapshots weekly:", len(d), "latest hit:", bool(hit))
assert hit, "最新周报快照应在列表中"
PY
curl -sf -D "$TMP/rp_csv.h" -o "$TMP/rp_week.csv" "$BASE/api/v1/reports/export?kind=weekly&period=$WEEK" -H "$AUTH"
python - "$TMP/rp_csv.h" "$TMP/rp_week.csv" "$WEEK" <<'PY'
import sys
h=open(sys.argv[1],encoding="latin-1").read(); raw=open(sys.argv[2],"rb").read(); week=sys.argv[3]
print("export headers:", [l for l in h.splitlines() if l.lower().startswith(("content-type","content-disposition"))])
assert f'mancha-report-weekly-{week}.csv' in h and "text/csv" in h.lower()
assert raw[:3]==b"\xef\xbb\xbf", "CSV 应带 UTF-8 BOM"
t=raw[3:].decode("utf-8")
assert "报表信息,类型,周报" in t and f"报表信息,周期,{week}" in t and "绩效指标," in t and "元数据,生成时间" in t
PY
curl -sf -o "$TMP/rp_month.csv" "$BASE/api/v1/reports/export?kind=monthly&period=$MONTH" -H "$AUTH"
python - "$TMP/rp_month.csv" "$MONTH" <<'PY'
import sys
raw=open(sys.argv[1],"rb").read(); month=sys.argv[2]
assert raw[:3]==b"\xef\xbb\xbf" and f"报表信息,周期,{month}".encode() in raw
print("monthly csv bytes:", len(raw))
PY
CODE_RP_WORKER="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/reports/cockpit" -H "Authorization: Bearer $TOKEN_W")"
echo "worker report cockpit => http $CODE_RP_WORKER (expect 403)"
test "$CODE_RP_WORKER" = "403"
CODE_RP_EMP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/reports/snapshots" -H "Authorization: Bearer $TOKEN_E")"
echo "employee report snapshots => http $CODE_RP_EMP (expect 403)"
test "$CODE_RP_EMP" = "403"
CODE_RP_WORKER_POST="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/reports/snapshots" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d "{\"kind\":\"weekly\",\"period\":\"$WEEK\"}")"
echo "worker report snapshot create => http $CODE_RP_WORKER_POST (expect 403)"
test "$CODE_RP_WORKER_POST" = "403"

say "P2 module: M13 dining (dishes / menu / hygiene / purchases / reservations / stats)"
TODAY="$(python -c 'import datetime;print(datetime.date.today().isoformat())')"
TOMORROW="$(python -c 'import datetime;print((datetime.date.today()+datetime.timedelta(days=1)).isoformat())')"
curl -sf -X POST "$BASE/api/v1/dining/dishes" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-dining-dish-$SUFFIX" -d "{\"name\":\"酸辣土豆丝-$SUFFIX\",\"category\":\"热菜\",\"price\":20,\"cost\":8}" >"$TMP/dn_dish.json"
python - "$TMP/dn_dish.json" "$SUFFIX" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; sfx=sys.argv[2]
print("dish:", d["id"], d["name"], "price", d["price"], "cost", d["cost"], "margin", d["margin"], "cost_rate", d["cost_rate"])
assert d["name"]=="酸辣土豆丝-"+sfx and d["price"]==20 and d["cost"]==8 and abs(d["margin"]-12)<1e-9
assert abs(d["cost_rate"]-0.4)<1e-9 and d["created_by_name"]!=""
PY
DISH_ID="$(jget "$TMP/dn_dish.json" 'd["data"]["id"]')"
curl -sf "$BASE/api/v1/dining/dishes" -H "$AUTH" >"$TMP/dn_dishes.json"
python - "$TMP/dn_dishes.json" "$DISH_ID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; did=int(sys.argv[2])
print("dishes:", len(d), "hit:", any(x["id"]==did for x in d))
assert any(x["id"]==did for x in d)
PY
CODE_DN_BAD="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/dining/dishes" -H "$AUTH" -H "Content-Type: application/json" -d '{"name":"负价菜","price":-1}')"
echo "invalid dish price => http $CODE_DN_BAD (expect 400)"
test "$CODE_DN_BAD" = "400"
curl -sf -X POST "$BASE/api/v1/dining/menu" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-dining-menu-$SUFFIX" -d "{\"menu_date\":\"$TODAY\",\"meal\":\"lunch\",\"dish_id\":$DISH_ID}" >"$TMP/dn_menu.json"
python - "$TMP/dn_menu.json" "$DISH_ID" "$SUFFIX" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; did=int(sys.argv[2]); sfx=sys.argv[3]
print("menu entry:", d["meal"], d["dish_name"], "price", d["price"], "cost", d["cost"])
assert d["dish_id"]==did and d["dish_name"]=="酸辣土豆丝-"+sfx and d["price"]==20 and d["cost"]==8
PY
MENU_ID="$(jget "$TMP/dn_menu.json" 'd["data"]["id"]')"
curl -sf "$BASE/api/v1/dining/menu?date=$TODAY" -H "$AUTH" >"$TMP/dn_menu_list.json"
python - "$TMP/dn_menu_list.json" "$MENU_ID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; mid=int(sys.argv[2])
print("menu today:", len(d), "hit:", any(x["id"]==mid for x in d))
assert any(x["id"]==mid for x in d)
PY
CODE_DN_MENU_BAD="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/dining/menu?date=2026-13-01" -H "$AUTH")"
echo "invalid menu date => http $CODE_DN_MENU_BAD (expect 400)"
test "$CODE_DN_MENU_BAD" = "400"
curl -sf -X DELETE "$BASE/api/v1/dining/menu/$MENU_ID" -H "$AUTH" >"$TMP/dn_menu_del.json"
python - "$TMP/dn_menu_del.json" "$MENU_ID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; mid=int(sys.argv[2])
assert not any(x["id"]==mid for x in d), "移除后菜单不应再含该项"
print("menu after remove:", len(d))
PY
CODE_DN_HY_BAD="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/dining/hygiene" -H "$AUTH" -H "Content-Type: application/json" -d '{"area":"后厨","result":"fail"}')"
echo "fail hygiene without issue => http $CODE_DN_HY_BAD (expect 400)"
test "$CODE_DN_HY_BAD" = "400"
curl -sf -X POST "$BASE/api/v1/dining/hygiene" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-dining-hy-$SUFFIX" -d "{\"area\":\"后厨\",\"checked_on\":\"$TODAY\",\"result\":\"fail\",\"issue\":\"操作台油污-$SUFFIX\"}" >"$TMP/dn_hy.json"
HY_ID="$(jget "$TMP/dn_hy.json" 'd["data"]["id"]')"
python - "$TMP/dn_hy.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("hygiene:", d["area"], d["result"], "rectified", d["rectified"])
assert d["result"]=="fail" and d["rectified"] is False
PY
curl -sf -X POST "$BASE/api/v1/dining/hygiene/$HY_ID/rectify" -H "$AUTH" >"$TMP/dn_hy_rect.json"
python - "$TMP/dn_hy_rect.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("hygiene rectified:", d["rectified"], "at", bool(d.get("rectified_at")))
assert d["rectified"] is True and d.get("rectified_at")
PY
CODE_DN_HY_AGAIN="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/dining/hygiene/$HY_ID/rectify" -H "$AUTH")"
echo "rectify again => http $CODE_DN_HY_AGAIN (expect 409)"
test "$CODE_DN_HY_AGAIN" = "409"
curl -sf -X POST "$BASE/api/v1/dining/purchases" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-dining-pu-$SUFFIX" -d "{\"item_name\":\"食用油-$SUFFIX\",\"qty\":2.5,\"unit\":\"L\",\"unit_price\":12.33,\"supplier\":\"本地粮油\",\"purchased_on\":\"$TODAY\"}" >"$TMP/dn_pu.json"
python - "$TMP/dn_pu.json" "$SUFFIX" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; sfx=sys.argv[2]
print("purchase:", d["item_name"], d["qty"], d["unit"], "amount", d["amount"])
assert d["item_name"]=="食用油-"+sfx and d["unit"]=="L" and abs(d["amount"]-30.83)<1e-9
PY
curl -sf -X POST "$BASE/api/v1/dining/reservations" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-dining-res-$SUFFIX" -d "{\"customer_name\":\"王先生-$SUFFIX\",\"phone\":\"7000-0000\",\"party_size\":4,\"res_date\":\"$TOMORROW\",\"res_time\":\"18:30\",\"table_no\":\"A3\",\"deposit\":50}" >"$TMP/dn_res.json"
RES_ID="$(jget "$TMP/dn_res.json" 'd["data"]["id"]')"
python - "$TMP/dn_res.json" "$TOMORROW" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; day=sys.argv[2]
print("reservation:", d["status"], d["customer_name"], d["res_date"], d["res_time"], "pax", d["party_size"])
assert d["status"]=="booked" and d["res_date"]==day and d["res_time"]=="18:30" and d["party_size"]==4
PY
curl -sf -X POST "$BASE/api/v1/dining/reservations/$RES_ID/status" -H "$AUTH" -H "Content-Type: application/json" -d '{"status":"confirmed"}' >"$TMP/dn_res_c.json"
test "$(jget "$TMP/dn_res_c.json" 'd["data"]["status"]')" = "confirmed"
curl -sf -X POST "$BASE/api/v1/dining/reservations/$RES_ID/status" -H "$AUTH" -H "Content-Type: application/json" -d '{"status":"served"}' >"$TMP/dn_res_s.json"
test "$(jget "$TMP/dn_res_s.json" 'd["data"]["status"]')" = "served"
CODE_DN_RES_TERM="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/dining/reservations/$RES_ID/status" -H "$AUTH" -H "Content-Type: application/json" -d '{"status":"cancelled"}')"
echo "served reservation cancel => http $CODE_DN_RES_TERM (expect 409)"
test "$CODE_DN_RES_TERM" = "409"
CODE_DN_RES_TIME="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/dining/reservations" -H "$AUTH" -H "Content-Type: application/json" -d "{\"customer_name\":\"时间非法\",\"party_size\":2,\"res_date\":\"$TOMORROW\",\"res_time\":\"25:00\"}")"
echo "invalid reservation time => http $CODE_DN_RES_TIME (expect 400)"
test "$CODE_DN_RES_TIME" = "400"
curl -sf "$BASE/api/v1/dining/reservations?date=$TOMORROW&status=served" -H "$AUTH" >"$TMP/dn_res_list.json"
python - "$TMP/dn_res_list.json" "$RES_ID" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; rid=int(sys.argv[2])
print("served reservations tomorrow:", len(d))
assert any(x["id"]==rid for x in d)
PY
curl -sf "$BASE/api/v1/dining/stats" -H "$AUTH" >"$TMP/dn_stats.json"
python - "$TMP/dn_stats.json" "$TOMORROW" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]; day=sys.argv[2]
print("dining stats:", "dishes", d["dish_count"], "avg_cost_rate", d["avg_cost_rate"], "hygiene", d["hygiene_pass"], "/", d["hygiene_total"], "open", d["hygiene_open_issues"], "purchase_month", d["purchase_amount_month"], "reservations", d["reservation_total"])
assert d["dish_count"]>=1 and d["avg_cost_rate"] is not None
assert d["hygiene_total"]>=2 and d["hygiene_pass"]>=1
assert d["purchase_count_month"]>=1 and d["purchase_amount_month"]>0
assert d["reservation_total"]>=1 and d["reservation_active"]>=0
PY
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "{\"username\":\"processor\",\"password\":\"$PASSWORD\"}" >"$TMP/login_proc.json"
TOKEN_PROC="$(jget "$TMP/login_proc.json" 'd["data"]["token"]')"
CODE_DN_PROC="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/dining/stats" -H "Authorization: Bearer $TOKEN_PROC")"
echo "processor dining stats => http $CODE_DN_PROC (expect 200)"
test "$CODE_DN_PROC" = "200"
CODE_DN_WORKER="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/dining/dishes" -H "Authorization: Bearer $TOKEN_W")"
echo "worker dining dishes => http $CODE_DN_WORKER (expect 403)"
test "$CODE_DN_WORKER" = "403"
CODE_DN_WORKER_POST="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/dining/dishes" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"name":"越权菜","price":1}')"
echo "worker dining dish create => http $CODE_DN_WORKER_POST (expect 403)"
test "$CODE_DN_WORKER_POST" = "403"
CODE_DN_EMP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/dining/stats" -H "Authorization: Bearer $TOKEN_E")"
echo "employee dining stats => http $CODE_DN_EMP (expect 403)"
test "$CODE_DN_EMP" = "403"

say "运营增强：审计日志（分页 / 过滤 / 筛选项 / CSV / 403）"
curl -sf "$BASE/api/v1/audit-logs?page=1&page_size=5" -H "$AUTH" >"$TMP/ad_p1.json"
python - "$TMP/ad_p1.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
items=d["items"]
print("audit logs:", "total", d["total"], "page", d["page"], "/", d["pages"], "size", d["page_size"], "items", len(items))
assert d["page"]==1 and d["page_size"]==5 and len(items)>=1 and d["total"]>=len(items)
assert d["pages"]==(d["total"]+4)//5
for i,it in enumerate(items):
    assert it["id"]>0 and it["action"] and it["created_at"]
    if i>0:
        assert items[i-1]["created_at"]>=it["created_at"]
print("first:", items[0]["user_name"], items[0]["action"], items[0]["entity"], items[0]["entity_id"])
PY
curl -sf "$BASE/api/v1/audit-logs?action=auth.login&q=boss&page_size=10" -H "$AUTH" >"$TMP/ad_f.json"
python - "$TMP/ad_f.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("filtered audit logs:", d["total"], "items", len(d["items"]))
assert d["total"]>=1 and len(d["items"])>=1
for it in d["items"]:
    assert it["action"]=="auth.login" and "boss" in json.dumps(it["detail"], ensure_ascii=False)
PY
curl -sf "$BASE/api/v1/audit-logs?from=$TODAY&to=$TODAY&user_id=1&page_size=5" -H "$AUTH" >"$TMP/ad_d.json"
python - "$TMP/ad_d.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("today boss audit logs:", d["total"])
assert d["total"]>=1
for it in d["items"]:
    assert it["user_id"]==1
PY
CODE_AD_PAGE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/audit-logs?page_size=101" -H "$AUTH")"
echo "audit page_size=101 => http $CODE_AD_PAGE (expect 400)"
test "$CODE_AD_PAGE" = "400"
CODE_AD_RANGE="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/audit-logs?from=2026-12-22&to=2026-12-21" -H "$AUTH")"
echo "audit from>to => http $CODE_AD_RANGE (expect 400)"
test "$CODE_AD_RANGE" = "400"
curl -sf "$BASE/api/v1/audit-logs/facets" -H "$AUTH" >"$TMP/ad_facets.json"
python - "$TMP/ad_facets.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
print("audit facets:", "actions", len(d["actions"]), "entities", len(d["entities"]), "users", len(d["users"]), "has_system", d["has_system"])
assert len(d["actions"])>=1 and "auth.login" in d["actions"]
assert len(d["entities"])>=1 and "user" in d["entities"]
assert any(u["id"]==1 and u["name"] for u in d["users"])
PY
curl -sf -D "$TMP/ad_csv.h" -o "$TMP/ad.csv" "$BASE/api/v1/audit-logs/export?action=auth.login&q=boss" -H "$AUTH"
python - "$TMP/ad_csv.h" "$TMP/ad.csv" <<'PY'
import csv,io,sys
h=open(sys.argv[1],encoding="latin-1").read(); raw=open(sys.argv[2],"rb").read()
print("audit export headers:", [l for l in h.splitlines() if l.lower().startswith(("content-type","content-disposition"))])
assert "mancha-audit-" in h and ".csv" in h and "text/csv" in h.lower()
assert raw[:3]==b"\xef\xbb\xbf", "审计 CSV 应带 UTF-8 BOM"
rows=list(csv.reader(io.StringIO(raw[3:].decode("utf-8"))))
assert rows[0]==["日志ID","时间","操作人","角色","动作","实体","实体ID","详情"], rows[0]
assert len(rows)>=2
assert all(r[4]=="auth.login" for r in rows[1:])
assert any("boss" in r[7] for r in rows[1:])
print("audit csv rows:", len(rows)-1)
PY
CODE_AD_WORKER="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/audit-logs" -H "Authorization: Bearer $TOKEN_W")"
echo "worker audit logs => http $CODE_AD_WORKER (expect 403)"
test "$CODE_AD_WORKER" = "403"
CODE_AD_EMP="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/audit-logs/facets" -H "Authorization: Bearer $TOKEN_E")"
echo "employee audit facets => http $CODE_AD_EMP (expect 403)"
test "$CODE_AD_EMP" = "403"
CODE_AD_WORKER_EXPORT="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/audit-logs/export" -H "Authorization: Bearer $TOKEN_W")"
echo "worker audit export => http $CODE_AD_WORKER_EXPORT (expect 403)"
test "$CODE_AD_WORKER_EXPORT" = "403"

say "运营增强：账号管理（新建 / 角色即时生效 / 重置与自助改密 / 停用令牌失效 / 403）"
SU_USER="smoke_u_$SUFFIX"
SU_PW1="smoke-pass-1"
SU_PW2="smoke-pass-2"
SU_PW3="smoke-pass-3"
SU_BODY="$(python - "$SU_USER" "$SU_PW1" <<'PY'
import json,sys
print(json.dumps({"username":sys.argv[1],"display_name":"冒烟测试员","role":"worker","password":sys.argv[2]}))
PY
)"
SU_CODE="$(curl -s -o "$TMP/su_create.json" -w '%{http_code}' -X POST "$BASE/api/v1/users" -H "$AUTH" -H "Content-Type: application/json" -H "Idempotency-Key: smoke-user-$SUFFIX" -d "$SU_BODY")"
echo "create user => http $SU_CODE"
test "$SU_CODE" = "201"
SU_ID="$(jget "$TMP/su_create.json" 'd["data"]["id"]')"
python - "$TMP/su_create.json" "$SU_USER" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d["username"]==sys.argv[2] and d["role"]=="worker" and d["active"] is True
assert "demand:view" in d["perms"] and "user:manage" not in d["perms"]
assert d["created_at"]
print("created:", d["id"], d["username"], d["display_name"], d["role"], "active", d["active"])
PY
SU_DUP="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/users" -H "$AUTH" -H "Content-Type: application/json" -d "$SU_BODY")"
echo "duplicate username => http $SU_DUP (expect 409)"
test "$SU_DUP" = "409"
SU_BADROLE="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/users" -H "$AUTH" -H "Content-Type: application/json" -d "{\"username\":\"smoke_bad_$SUFFIX\",\"display_name\":\"x\",\"role\":\"admin\",\"password\":\"$SU_PW1\"}")"
SU_BADPW="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/users" -H "$AUTH" -H "Content-Type: application/json" -d "{\"username\":\"smoke_short_$SUFFIX\",\"display_name\":\"x\",\"role\":\"worker\",\"password\":\"short\"}")"
SU_BADNAME="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/users" -H "$AUTH" -H "Content-Type: application/json" -d '{"username":"bad name","display_name":"x","role":"worker","password":"smoke-pass-1"}')"
echo "invalid role/password/username => $SU_BADROLE/$SU_BADPW/$SU_BADNAME (expect 400)"
test "$SU_BADROLE" = "400" && test "$SU_BADPW" = "400" && test "$SU_BADNAME" = "400"
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "{\"username\":\"$SU_USER\",\"password\":\"$SU_PW1\"}" >"$TMP/su_login.json"
SU_TOKEN="$(jget "$TMP/su_login.json" 'd["data"]["token"]')"
SU_AUTH="Authorization: Bearer $SU_TOKEN"
SU_COCKPIT1="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/reports/cockpit" -H "$SU_AUTH")"
echo "worker cockpit before role change => http $SU_COCKPIT1 (expect 403)"
test "$SU_COCKPIT1" = "403"
curl -sf -X PATCH "$BASE/api/v1/users/$SU_ID" -H "$AUTH" -H "Content-Type: application/json" -d '{"role":"supervisor","display_name":"冒烟主管"}' >"$TMP/su_patch.json"
python - "$TMP/su_patch.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d["role"]=="supervisor" and d["display_name"]=="冒烟主管" and d["active"] is True
assert "report:view" in d["perms"]
print("role updated:", d["display_name"], d["role"], "report:view", "report:view" in d["perms"])
PY
SU_COCKPIT2="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/reports/cockpit" -H "$SU_AUTH")"
echo "same token cockpit after role change => http $SU_COCKPIT2 (expect 200)"
test "$SU_COCKPIT2" = "200"
SU_SELF_OFF="$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$BASE/api/v1/users/1" -H "$AUTH" -H "Content-Type: application/json" -d '{"active":false}')"
SU_SELF_ROLE="$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$BASE/api/v1/users/1" -H "$AUTH" -H "Content-Type: application/json" -d '{"role":"supervisor"}')"
SU_MISSING="$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$BASE/api/v1/users/99999999" -H "$AUTH" -H "Content-Type: application/json" -d '{"display_name":"x"}')"
echo "self disable/role => $SU_SELF_OFF/$SU_SELF_ROLE (expect 400), missing => $SU_MISSING (expect 404)"
test "$SU_SELF_OFF" = "400" && test "$SU_SELF_ROLE" = "400" && test "$SU_MISSING" = "404"
curl -sf -X POST "$BASE/api/v1/users/$SU_ID/reset-password" -H "$AUTH" -H "Content-Type: application/json" -d "{\"password\":\"$SU_PW2\"}" >"$TMP/su_reset.json"
python - "$TMP/su_reset.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d["reset"] is True
print("reset password:", d)
PY
SU_LOGIN_OLD="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "{\"username\":\"$SU_USER\",\"password\":\"$SU_PW1\"}")"
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "{\"username\":\"$SU_USER\",\"password\":\"$SU_PW2\"}" >"$TMP/su_login2.json"
SU_TOKEN2="$(jget "$TMP/su_login2.json" 'd["data"]["token"]')"
echo "login old after reset => http $SU_LOGIN_OLD (expect 401), login new => ok"
test "$SU_LOGIN_OLD" = "401"
SU_CP_BAD="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/auth/password" -H "Authorization: Bearer $SU_TOKEN2" -H "Content-Type: application/json" -d "{\"old_password\":\"wrong-old\",\"new_password\":\"$SU_PW3\"}")"
SU_CP_SAME="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/auth/password" -H "Authorization: Bearer $SU_TOKEN2" -H "Content-Type: application/json" -d "{\"old_password\":\"$SU_PW2\",\"new_password\":\"$SU_PW2\"}")"
echo "change password wrong-old/same => $SU_CP_BAD/$SU_CP_SAME (expect 400/400)"
test "$SU_CP_BAD" = "400" && test "$SU_CP_SAME" = "400"
curl -sf -X POST "$BASE/api/v1/auth/password" -H "Authorization: Bearer $SU_TOKEN2" -H "Content-Type: application/json" -d "{\"old_password\":\"$SU_PW2\",\"new_password\":\"$SU_PW3\"}" >"$TMP/su_cp.json"
python - "$TMP/su_cp.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d["changed"] is True
print("changed own password:", d)
PY
SU_LOGIN_PW2="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "{\"username\":\"$SU_USER\",\"password\":\"$SU_PW2\"}")"
curl -sf -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "{\"username\":\"$SU_USER\",\"password\":\"$SU_PW3\"}" >"$TMP/su_login3.json"
SU_TOKEN3="$(jget "$TMP/su_login3.json" 'd["data"]["token"]')"
echo "login old after change => http $SU_LOGIN_PW2 (expect 401), login new => ok"
test "$SU_LOGIN_PW2" = "401"
curl -sf -X PATCH "$BASE/api/v1/users/$SU_ID" -H "$AUTH" -H "Content-Type: application/json" -d '{"active":false}' >"$TMP/su_off.json"
python - "$TMP/su_off.json" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))["data"]
assert d["active"] is False
print("deactivated:", d["username"], "active", d["active"])
PY
SU_TOKEN_AFTER="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/reports/cockpit" -H "Authorization: Bearer $SU_TOKEN3")"
SU_LOGIN_OFF="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/auth/login" -H "Content-Type: application/json" -d "{\"username\":\"$SU_USER\",\"password\":\"$SU_PW3\"}")"
echo "deactivated token request / login => $SU_TOKEN_AFTER/$SU_LOGIN_OFF (expect 401/401)"
test "$SU_TOKEN_AFTER" = "401" && test "$SU_LOGIN_OFF" = "401"
SU_W_CREATE="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/users" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d "{\"username\":\"smoke_no_$SUFFIX\",\"display_name\":\"x\",\"role\":\"worker\",\"password\":\"$SU_PW1\"}")"
SU_W_PATCH="$(curl -s -o /dev/null -w '%{http_code}' -X PATCH "$BASE/api/v1/users/$SU_ID" -H "Authorization: Bearer $TOKEN_W" -H "Content-Type: application/json" -d '{"display_name":"x"}')"
SU_E_RESET="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/users/$SU_ID/reset-password" -H "Authorization: Bearer $TOKEN_E" -H "Content-Type: application/json" -d "{\"password\":\"$SU_PW1\"}")"
SU_E_CPW="$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/api/v1/auth/password" -H "Authorization: Bearer $TOKEN_E" -H "Content-Type: application/json" -d '{"old_password":"wrong-old","new_password":"whatever-123"}')"
echo "worker create/patch => $SU_W_CREATE/$SU_W_PATCH (expect 403/403); employee reset => $SU_E_RESET (expect 403); employee self-change wrong old => $SU_E_CPW (expect 400)"
test "$SU_W_CREATE" = "403" && test "$SU_W_PATCH" = "403" && test "$SU_E_RESET" = "403" && test "$SU_E_CPW" = "400"
curl -sf "$BASE/api/v1/audit-logs?action=user.create&q=$SU_USER&page_size=5" -H "$AUTH" >"$TMP/su_audit.json"
python - "$TMP/su_audit.json" "$SU_PW1" <<'PY'
import json,sys
p=json.load(open(sys.argv[1]))["data"]; pw=sys.argv[2]
assert p["total"]>=1 and len(p["items"])>=1
assert all(i["action"]=="user.create" for i in p["items"])
assert pw not in json.dumps(p, ensure_ascii=False), "审计不应记录密码明文"
print("audit user.create:", p["total"], "no plaintext password")
PY
