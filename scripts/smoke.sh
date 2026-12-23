#!/usr/bin/env bash
# smoke.sh <image>: the image starts as the platform runs it (read-only, no capability, 48 MiB) and refuses a bad configuration.
set -euo pipefail
image="$1"
name="printqueue-smoke-$$"
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT
key="$(printf 'k%.0s' {1..48})"

if docker run --rm "$image" >/dev/null 2>&1; then echo "it started with no configuration" >&2; exit 1; fi

docker run -d --name "$name" --read-only --cap-drop ALL --security-opt no-new-privileges --memory 48m -p 127.0.0.1::8080 \
  -e ORIGIN=https://print.example.com -e OIDC_ISSUER=https://sso.example.com -e OIDC_CLIENT_ID=printqueue \
  -e OIDC_CLIENT_SECRET=x -e SSO_GROUP=printqueue -e SESSION_SEAL_KEY="$key" -e AGENT_URL=http://192.0.2.1:8631 \
  -e AGENT_TOKEN="$key" -e PRINT_SERVER=print.ts.example.com "$image" >/dev/null
base="http://$(docker port "$name" 8080/tcp)"
for _ in $(seq 20); do curl -fsS "$base/healthz" >/dev/null 2>&1 && break; sleep 0.5; done
[ "$(curl -fsS "$base/healthz")" = ok ]
[ "$(curl -s -o /dev/null -w '%{http_code} %{redirect_url}' "$base/")" = "302 $base/auth/sign-in" ]
[ "$(curl -s -o /dev/null -w '%{http_code}' -X POST "$base/add")" = 403 ]
curl -fsS "$base/style.css" | grep -q color-scheme
[ "$(docker inspect --format '{{.State.Running}} {{.RestartCount}} {{.Config.User}}' "$name")" = "true 0 10001:10001" ]
echo "smoke: passed"
