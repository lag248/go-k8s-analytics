#!/usr/bin/env bash
set -euo pipefail

METRICS_SERVER_VERSION="v0.9.1"
MANIFEST_URL="https://github.com/kubernetes-sigs/metrics-server/releases/download/${METRICS_SERVER_VERSION}/components.yaml"

echo "Installing Metrics Server ${METRICS_SERVER_VERSION}..."

kubectl apply -f "$MANIFEST_URL"

echo "Checking kubelet TLS compatibility..."

CURRENT_ARGS="$(kubectl get deployment metrics-server -n kube-system \
  -o jsonpath='{.spec.template.spec.containers[0].args}')"

if [[ "$CURRENT_ARGS" != *"--kubelet-insecure-tls"* ]]; then
  kubectl patch deployment metrics-server -n kube-system \
    --type=json \
    -p='[{"op":"add","path":"/spec/template/spec/containers/0/args/-","value":"--kubelet-insecure-tls"}]'
else
  echo "TLS compatibility argument is already configured."
fi

echo "Waiting for Metrics Server..."

kubectl rollout status deployment/metrics-server -n kube-system --timeout=180s

sleep 20

echo "Checking node metrics..."
kubectl top nodes

echo "Metrics Server installed successfully."
