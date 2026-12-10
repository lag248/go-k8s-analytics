#!/usr/bin/env bash
set -euo pipefail

APP_URL="${APP_URL:-http://127.0.0.1:8080}"
PROM_URL="${PROM_URL:-http://127.0.0.1:9090}"
GRAFANA_URL="${GRAFANA_URL:-http://127.0.0.1:3000}"
PASSWORD_FILE="${GRAFANA_PASSWORD_FILE:-results/grafana-admin-password.txt}"

need_curl() {
  local url="$1" label="$2"
  if curl -fsS --max-time 8 "$url" >/dev/null; then
    printf 'OK  %-24s %s\n' "$label" "$url"
  else
    printf 'FAIL %-24s %s\n' "$label" "$url" >&2
    return 1
  fi
}

need_curl "$APP_URL/healthz" "Go API health"
need_curl "$APP_URL/debug/pprof/" "Go pprof"
need_curl "$PROM_URL/-/ready" "Prometheus readiness"
need_curl "$GRAFANA_URL/api/health" "Grafana readiness"

printf '\n=== Metrics Server / HPA ===\n'
kubectl top nodes
kubectl get hpa go-service

printf '\n=== Traefik Ingress HTTP route ===\n'
NODE_IP="$(kubectl get nodes -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')"
NODE_PORT="$(kubectl get svc traefik -n traefik -o jsonpath='{.spec.ports[0].nodePort}')"
curl -fsS --max-time 8 "http://${NODE_IP}:${NODE_PORT}/healthz"
printf '\nIngress route: OK (%s:%s)\n' "$NODE_IP" "$NODE_PORT"

printf '\n=== Prometheus scrape target ===\n'
TARGETS_JSON="$(mktemp)"
RULES_JSON="$(mktemp)"
trap 'rm -f "$TARGETS_JSON" "$RULES_JSON"' EXIT
curl -fsS "$PROM_URL/api/v1/targets?state=active" > "$TARGETS_JSON"
python3 - "$TARGETS_JSON" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], encoding='utf-8'))
targets = payload.get('data', {}).get('activeTargets', [])
matched = [t for t in targets if t.get('labels', {}).get('job') == 'go-service']
for target in matched:
    print('job=go-service health={} scrapeUrl={} lastError={}'.format(
        target.get('health'), target.get('scrapeUrl'), target.get('lastError', '')
    ))
if not matched or not any(t.get('health') == 'up' for t in matched):
    print('FAIL: go-service target is missing or not UP', file=sys.stderr)
    sys.exit(1)
PY

printf '\n=== Prometheus alert rule ===\n'
curl -fsS "$PROM_URL/api/v1/rules" > "$RULES_JSON"
python3 - "$RULES_JSON" <<'PY'
import json, sys
payload = json.load(open(sys.argv[1], encoding='utf-8'))
rules = [r for g in payload.get('data', {}).get('groups', []) for r in g.get('rules', [])]
expected = 'MoreThanFiveAnomaliesPerMinute'
found = [r for r in rules if r.get('name') == expected]
if not found:
    print(f'FAIL: rule {expected} not found', file=sys.stderr)
    sys.exit(1)
for rule in found:
    print('rule={} state={} health={}'.format(rule.get('name'), rule.get('state'), rule.get('health')))
PY

printf '\n=== Grafana dashboards ===\n'
if [[ ! -s "$PASSWORD_FILE" ]]; then
  echo "FAIL: Grafana password file not found: $PASSWORD_FILE" >&2
  echo "Set GRAFANA_PASSWORD_FILE or read the password from the grafana Secret." >&2
  exit 1
fi
GRAFANA_PASSWORD="$(cat "$PASSWORD_FILE")"
DASHBOARDS_JSON="$(curl -fsS -u "admin:${GRAFANA_PASSWORD}" "$GRAFANA_URL/api/search?query=Go%20Service")"
python3 - "$DASHBOARDS_JSON" <<'PY'
import json, sys
items = json.loads(sys.argv[1])
for item in items:
    print('{} [{}]'.format(item.get('title'), item.get('uid')))
if len(items) < 3:
    print('FAIL: fewer than three Go Service dashboards found', file=sys.stderr)
    sys.exit(1)
PY

printf '\nAll automated evidence checks passed. Capture the browser screens listed in docs/screenshot-capture.md.\n'
