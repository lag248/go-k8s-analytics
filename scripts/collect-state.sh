#!/usr/bin/env bash
set -euo pipefail
mkdir -p results
{
  date -Is
  echo '=== nodes ==='
  kubectl get nodes -o wide
  echo '=== pods all namespaces ==='
  kubectl get pods -A -o wide
  echo '=== deployments/services/hpa ==='
  kubectl get deploy,svc,hpa -A
  echo '=== resource metrics ==='
  kubectl top nodes || true
  kubectl top pods -A || true
  echo '=== app logs ==='
  kubectl logs deployment/go-service --all-pods=true --tail=100 || true
  echo '=== redis logs ==='
  kubectl logs deployment/redis --tail=50 || true
} | tee "results/cluster-state-$(date +%Y%m%d-%H%M%S).txt"
