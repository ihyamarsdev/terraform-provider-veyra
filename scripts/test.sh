#!/usr/bin/env bash
# Runs the provider's tests against a real Veyra API, on a PostgreSQL that is thrown away.
#   VEYRA_API=path/to/veyra-api scripts/test.sh          with Terraform
#   VEYRA_API=path/to/veyra-api scripts/test.sh tofu     with OpenTofu
set -euo pipefail
cd "$(dirname "$0")/.."
: "${VEYRA_API:?set it to a veyra-api binary, for example ../veyra/target/debug/veyra-api}"
tool=${1:-terraform}
work=$(mktemp -d); pg=; api=
trap '[ -z "$api" ] || kill "$api" 2>/dev/null || true; [ -z "$pg" ] || docker rm -f -v "$pg" >/dev/null; rm -rf "$work"' EXIT

pg=$(docker run -d -e POSTGRES_PASSWORD=test -p 127.0.0.1::5432 postgres:17-alpine)
# Over TCP: the server that sets up the database only listens on a socket.
n=60; until docker exec "$pg" pg_isready -qh 127.0.0.1 -U postgres; do n=$((n - 1)); [ $n -gt 0 ]; sleep .5; done
port() { python3 -c 'import socket; s = socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])'; }
export DATABASE_URL=postgres://postgres:test@$(docker port "$pg" 5432/tcp)/postgres
export MASTER_KEY=$(openssl rand -base64 32) REQUESTS_PER_MINUTE=100000
export LISTEN_ADDR=127.0.0.1:$(port) METRICS_ADDR=127.0.0.1:$(port)
export PUBLIC_URL=http://$LISTEN_ADDR
"$VEYRA_API" >"$work/log" 2>&1 & api=$!
n=60; until curl -sf -o /dev/null "$PUBLIC_URL/readyz"; do n=$((n - 1)); [ $n -gt 0 ] || { tail -5 "$work/log" >&2; exit 1; }; sleep .5; done

post() { curl -sSf -b "$work/jar" -c "$work/jar" -H "origin: $PUBLIC_URL" -H 'content-type: application/json' -d "$2" "$PUBLIC_URL/api/v1$1"; }
post /auth/setup "{\"code\": \"$("$VEYRA_API" setup-code)\", \"email\": \"a@example.com\", \"name\": \"A\", \"password\": \"only-for-this-test\"}"
export VEYRA_API_URL=$PUBLIC_URL
export VEYRA_ORGANIZATION_ID=$(post /organizations '{"slug": "acme", "name": "Acme"}' | jq -r .id)
export VEYRA_TOKEN=$(post "/organizations/$VEYRA_ORGANIZATION_ID/tokens" '{"name": "test", "expires_in": "1h", "permissions": ["project.create", "project.read", "project.update", "project.delete",
  "application.create", "application.read", "application.update", "application.delete", "blueprint.create", "blueprint.read", "blueprint.update", "blueprint.delete"]}' | jq -r .token)

export TF_ACC=1 TF_ACC_TERRAFORM_PATH=$(command -v "$tool")
if [ "$tool" = tofu ]; then export TF_ACC_PROVIDER_NAMESPACE=hashicorp TF_ACC_PROVIDER_HOST=registry.opentofu.org; fi
go test -count=1 -v ./...
