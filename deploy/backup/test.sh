#!/bin/sh
# Teste de ponta a ponta da imagem de backup (roda no CI e na sua máquina, com Docker e Go):
# sobe um PostgreSQL 17, aplica as migrations do app, faz o backup com cópia externa
# criptografada (num remote local), o ensaio de restauração, baixa do remote e restaura.
#   sh deploy/backup/test.sh [imagem]   (padrão: finai-backup:ci)
set -eu
IMAGE="${1:-finai-backup:ci}"
NET="finai-backup-test-$$"
WORK="$(mktemp -d)"
PORT="${TEST_PG_PORT:-55432}"
cleanup() {
	docker rm -f "$NET-db" >/dev/null 2>&1 || true
	docker network rm "$NET" >/dev/null 2>&1 || true
	rm -rf "$WORK" 2>/dev/null || docker run --rm -v "$WORK:/w" alpine:3 rm -rf /w/backups /w/remote >/dev/null 2>&1 || true
}
trap cleanup EXIT
fail() { echo "FALHOU: $*" >&2; exit 1; }

docker network create "$NET" >/dev/null
docker run -d --name "$NET-db" --network "$NET" -p "127.0.0.1:$PORT:5432" \
	-e POSTGRES_USER=finai -e POSTGRES_PASSWORD=segredo -e POSTGRES_DB=finai postgres:17-alpine >/dev/null
i=0
until docker exec "$NET-db" pg_isready -U finai -d finai >/dev/null 2>&1; do
	i=$((i + 1)); [ "$i" -lt 60 ] || fail "banco não subiu"; sleep 1
done
sleep 2
DATABASE_URL="postgres://finai:segredo@127.0.0.1:$PORT/finai?sslmode=disable" TELEGRAM_BOT_TOKEN=x TELEGRAM_ALLOWED_USER_ID=1 \
	go run ./cmd/finai migrate up >/dev/null

mkdir -p "$WORK/backups" "$WORK/remote"
bk() {
	docker run --rm --network "$NET" -v "$WORK/backups:/backups" -v "$WORK/remote:/remote" \
		-e PGHOST="$NET-db" -e PGUSER=finai -e PGPASSWORD=segredo -e PGDATABASE=finai -e TZ=America/Sao_Paulo \
		-e BACKUP_REMOTE=enc:finai -e RCLONE_CONFIG_LOCAL_TYPE=local -e RCLONE_CONFIG_ENC_TYPE=crypt \
		-e RCLONE_CONFIG_ENC_REMOTE=local:/remote -e RCLONE_CONFIG_ENC_PASSWORD="$ENC" \
		--entrypoint finai-backup "$IMAGE" "$@"
}
ENC="$(docker run --rm --entrypoint rclone "$IMAGE" obscure senha-de-teste)"

bk version
bk now
grep -q '"ok":true' "$WORK/backups/status.json" || fail "status sem ok: $(cat "$WORK/backups/status.json")"
grep -q '"remote":"ok"' "$WORK/backups/status.json" || fail "cópia externa: $(cat "$WORK/backups/status.json")"
file="$(sed -n 's/.*"last_file":"\([^"]*\)".*/\1/p' "$WORK/backups/status.json")"
[ -n "$file" ] || fail "sem last_file"
if find "$WORK/remote" -type f | grep -q "$file"; then fail "o nome do arquivo aparece sem criptografia no remote"; fi

bk test-restore
grep -q '"ok":true' "$WORK/backups/restore.json" || fail "ensaio: $(cat "$WORK/backups/restore.json")"

# restauração: muda um dado, apaga o dump local, baixa do remote e restaura
docker exec "$NET-db" psql -U finai -d finai -qc "UPDATE accounts SET name = 'mudou'"
docker run --rm -v "$WORK/backups:/backups" alpine:3 rm "/backups/$file"
bk fetch "$file"
if bk restore "$file" 2>/dev/null; then fail "restore sem --yes deveria recusar"; fi
bk restore "$file" --yes
name="$(docker exec "$NET-db" psql -U finai -d finai -tAc "SELECT name FROM accounts ORDER BY id LIMIT 1")"
[ "$name" != "mudou" ] || fail "a restauração não voltou os dados"
bk list
echo "OK: backup, cópia externa, ensaio, fetch e restore"
