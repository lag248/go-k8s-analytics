#!/usr/bin/env bash
set -euo pipefail

IMAGE="${IMAGE:-docker.io/library/go-stream-analytics:0.1.0}"
ARCHIVE="${ARCHIVE:-/tmp/go-stream-analytics-0.1.0.tar}"

if command -v podman >/dev/null 2>&1; then
  podman build --format docker -t "$IMAGE" .
  podman save --format docker-archive -o "$ARCHIVE" "$IMAGE"
elif command -v docker >/dev/null 2>&1; then
  docker build -t "$IMAGE" .
  docker save -o "$ARCHIVE" "$IMAGE"
else
  echo "Neither podman nor docker is available" >&2
  exit 1
fi

if command -v ctr >/dev/null 2>&1; then
  sudo ctr -n k8s.io images import "$ARCHIVE"
elif command -v nerdctl >/dev/null 2>&1; then
  sudo nerdctl -n k8s.io load -i "$ARCHIVE"
else
  echo "Image was built and saved to $ARCHIVE, but ctr/nerdctl was not found." >&2
  echo "Import it into the Kubernetes containerd namespace k8s.io." >&2
  exit 2
fi

sudo ctr -n k8s.io images ls | grep -F 'go-stream-analytics' || true
