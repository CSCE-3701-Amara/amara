#!/usr/bin/env bash
set -euo pipefail

# Docker gives each service a private cgroup namespace. Only the bootstrap
# runs as root; Rails, Resque, and candidate execution keep the image's user.
if [[ "$(id -u)" != 0 ]]; then
  echo "Judge0 cgroup initialization must start as root." >&2
  exit 1
fi

cg_root=/sys/fs/cgroup
if [[ -f "$cg_root/cgroup.controllers" ]] && ! grep -qw memory "$cg_root/cgroup.subtree_control"; then
  mkdir -p "$cg_root/init"
  enabled=false
  for attempt in {1..5}; do
    while read -r pid; do
      [[ -z "$pid" ]] && continue
      # Processes can exit between the read and move.
      printf '%s\n' "$pid" > "$cg_root/init/cgroup.procs" 2>/dev/null || true
    done < "$cg_root/cgroup.procs"
    if printf '%s\n' '+cpu +memory +io +pids' > "$cg_root/cgroup.subtree_control"; then
      enabled=true
      break
    fi
    sleep 0.05
  done
  if [[ "$enabled" != true ]]; then
    echo "Judge0 could not delegate its private cgroup controllers." >&2
    exit 1
  fi
fi

# The pinned upstream scripts use tee to persist the exported environment,
# which also prints database/Redis credentials into Docker logs. Keep their
# environment file behavior while removing only that tee's stdout.
case "${1:-}" in
  ./scripts/server|./scripts/workers) ;;
  *) echo "Unsupported Judge0 startup script." >&2; exit 1 ;;
esac
mkdir -p /run/amara-judge0
sed 's@^export | sudo tee /api/environment$@export | sudo tee /api/environment > /dev/null@' "$1" > /run/amara-judge0/start.sh
shift
exec runuser -u judge0 -- /bin/bash /run/amara-judge0/start.sh "$@"
