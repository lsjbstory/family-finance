#!/bin/bash
# Local only. A random, internal Docker network and disposable volumes, no NAS mounts.
set -euo pipefail
cd "$(dirname "$0")/.."
image=${1:?local image required}
[[ -z "${DOCKER_HOST:-}" || "$DOCKER_HOST" == unix://* ]] || exit 1
if [[ -z "${DOCKER_HOST:-}" ]]; then
  endpoint=$(docker context inspect --format '{{.Endpoints.docker.Host}}')
  [[ "$endpoint" == unix://* ]] || exit 1
  export DOCKER_HOST="$endpoint"
fi
unset DOCKER_CONTEXT
docker image inspect "$image" mariadb:11.4 >/dev/null
legacy=${2:-}
if [[ -n "$legacy" ]]; then docker image inspect "$legacy" >/dev/null; fi
id=ffcheck-$(openssl rand -hex 8)
password=$(openssl rand -hex 20)
docker network create --internal "$id" >/dev/null
clean(){
 for c in "$id-web" "$id-db"; do
  if [[ "$(docker inspect -f '{{index .Config.Labels "ff.test"}}' "$c" 2>/dev/null || true)" == "$id" ]]; then docker rm -fv "$c" >/dev/null; fi
 done
 for suffix in data storage; do docker volume rm "$id-$suffix" >/dev/null 2>&1 || true; done
 docker network rm "$id" >/dev/null || true
}
trap clean EXIT
options=(-v "$id-data:/app/data" -v "$id-storage:/app/storage" -e FF_AUTO_SETUP=1 -e FF_ADMIN_INITIAL=Example-fake-admin-777)
docker run --pull never -d --name "$id-db" --label ff.test="$id" --network "$id" --network-alias db -e MARIADB_RANDOM_ROOT_PASSWORD=1 -e MARIADB_ROOT_HOST=localhost -e MARIADB_DATABASE=family_finance -e MARIADB_USER=family_finance -e MARIADB_PASSWORD="$password" mariadb:11.4 >/dev/null
ready(){
 for n in {1..90}; do if "$@" >/dev/null 2>&1; then return 0; fi; sleep 1; done
 echo '本机服务未就绪' >&2; return 1
}
ready docker exec "$id-db" healthcheck.sh --connect --innodb_initialized
start(){
 docker create --pull never --name "$id-web" --label ff.test="$id" --read-only --tmpfs /tmp -p 127.0.0.1::8080 -e EBK_DATABASE_HOST=db:3306 -e EBK_DATABASE_PASSWD="$password" "${options[@]}" "${2:-$image}" >/dev/null
 docker network connect "$id" "$id-web"
 docker start "$id-web" >/dev/null
 port=$(docker port "$id-web" 8080/tcp)
 [[ "$port" =~ ^127\.0\.0\.1:([0-9]+)$ ]]
 ready curl --noproxy '*' --max-time 2 -fsS "http://$port/"
 python3 scripts/smoke.py "${port##*:}" "$1" "${tmp:-}"
}
if [[ -n "$legacy" ]]; then
 tmp=$(mktemp -d /tmp/ffcheck.XXXXXXXX)
 trap 'clean; rm -rf "$tmp"' EXIT
 mkdir "$tmp/data" "$tmp/storage" "$tmp/private"
 python3 scripts/smoke.py 0 prepare "$tmp"
 options=(-v "$tmp/data:/app/data" -v "$tmp/storage:/app/storage" -v "$tmp/private:/app/private:ro" -e EBKCFP_SECURITY_SECRET_KEY=/app/private/key)
 start legacy "$legacy"
 docker rm -f "$id-web" >/dev/null
 start compare
 exit 0
fi
start test
docker rm -f "$id-web" >/dev/null
docker restart "$id-db" >/dev/null
ready docker exec "$id-db" healthcheck.sh --connect --innodb_initialized
start verify
