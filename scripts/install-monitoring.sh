#!/usr/bin/env bash
set -euo pipefail
helm repo add prometheus-community https://prometheus-community.github.io/helm-charts
helm repo add grafana-community https://grafana-community.github.io/helm-charts
helm repo update
kubectl create namespace monitoring --dry-run=client -o yaml | kubectl apply -f -
mkdir -p results
if [[ -n "${GRAFANA_PASSWORD:-}" ]]; then
  :
elif [[ -s results/grafana-admin-password.txt ]]; then
  GRAFANA_PASSWORD="$(cat results/grafana-admin-password.txt)"
else
  GRAFANA_PASSWORD="$(openssl rand -hex 16)"
fi
printf '%s\n' "$GRAFANA_PASSWORD" > results/grafana-admin-password.txt
chmod 600 results/grafana-admin-password.txt
kubectl create configmap go-service-dashboards \
  --from-file=monitoring/dashboards \
  -n monitoring --dry-run=client -o yaml | kubectl apply -f -
if grep -Eq '^[[:space:]]*-[[:space:]]*job_name:[[:space:]]*prometheus[[:space:]]*$' monitoring/prometheus-values.yaml; then
  echo "ERROR: duplicate prometheus scrape job in values file" >&2
  exit 1
fi
helm upgrade --install prometheus prometheus-community/prometheus \
  --version 31.0.2 --namespace monitoring \
  -f monitoring/prometheus-values.yaml
helm upgrade --install grafana grafana-community/grafana \
  --version 14.6.1 --namespace monitoring \
  -f monitoring/grafana-values.yaml \
  --set-string adminPassword="$GRAFANA_PASSWORD"
kubectl rollout status deployment/prometheus-server -n monitoring --timeout=600s
kubectl rollout status deployment/grafana -n monitoring --timeout=600s
kubectl get pods -n monitoring
echo "Grafana admin password is stored in results/grafana-admin-password.txt"
