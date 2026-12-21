#!/usr/bin/env bash
# Archivio, chiavi, binari e cluster durano solo per questa prova.
set -euo pipefail
# I dati di prova devono restare nel cluster temporaneo anche con segreti montati.
unset REGIA_CONFIG_FILE DATABASE_URL DATABASE_URL_FILE REGIA_APP_DATABASE_URL REGIA_APP_DATABASE_URL_FILE
unset REGIA_ADMIN_PASSWORD REGIA_ADMIN_PASSWORD_FILE REGIA_BACKUP_PASSPHRASE REGIA_BACKUP_PASSPHRASE_FILE
umask 077
cd "$(dirname "$0")/.."
tmp=$(mktemp -d /tmp/regia-install.XXXXXXXX)
trap 'rm -rf "$tmp"' EXIT
export REGIA_INSTALL_DIR="$tmp/bin" REGIA_INSTALL_BINARY=regia REGIA_DATA_DIR="$tmp/data"
export REGIA_BACKUP_DIR="$tmp/backups" REGIA_BACKUP_BEFORE_MIGRATE=false
mkdir "$tmp/bin" "$tmp/src" "$tmp/package"
current="$tmp/bin/regia"
next="$tmp/package/regia"
go build -ldflags '-X main.version=previous' -o "$current" ./cmd/regia
cp "$current" "$tmp/original"
# Il pacchetto candidato aggiunge una migrazione reale solo nella copia di prova.
git archive HEAD cmd internal migrations go.mod go.sum | tar -xf - -C "$tmp/src"
printf 'create table upgrade_probe (id integer primary key);\n' > "$tmp/src/migrations/9999_upgrade_probe.sql"
(cd "$tmp/src" && go build -ldflags '-X main.version=candidate' -o "$next" ./cmd/regia)
REGIA_ADMIN_PASSWORD=$(openssl rand -hex 32) "$current" tenant create --slug upgrade --name Prova --admin-email admin@upgrade.test
openssl genpkey -algorithm ED25519 -out "$tmp/key"
openssl pkey -in "$tmp/key" -pubout -out "$tmp/public"
digest=$(openssl dgst -sha256 -r < "$next" | cut -d' ' -f1)
printf 'versione=candidate\nsha256 regia=%s\n' "$digest" > "$tmp/package/MANIFEST"
openssl pkeyutl -sign -inkey "$tmp/key" -rawin -in "$tmp/package/MANIFEST" -out "$tmp/package/MANIFEST.sig"
install_package() { deploy/install-signed.sh install "$tmp/package" "$tmp/public"; }
must_fail() {
  if "$@"; then echo 'Atteso rifiuto' >&2; exit 1; fi
}
cp "$tmp/package/MANIFEST" "$tmp/good"
printf '\n' >> "$tmp/package/MANIFEST"
must_fail install_package
cp "$tmp/good" "$tmp/package/MANIFEST"
mv "$next" "$tmp/candidate"
cp "$current" "$next"
must_fail install_package
mv "$tmp/candidate" "$next"
REGIA_BACKUP_PASSPHRASE_FILE="$tmp/missing" must_fail install_package
cmp "$current" "$tmp/original"

install_package
cmp "$current" "$next"
snapshots=("$tmp"/backups/regia-install-*/backup.tar)
[[ ${#snapshots[@]} == 1 && -s ${snapshots[0]} ]]
"$current" migrate
# Con lo schema avanzato, il vecchio binario rimane bloccato.
must_fail deploy/install-signed.sh rollback
cmp "$current" "$next"
# Ripristino su un cluster nuovo: conserviamo intatto quello aggiornato.
export REGIA_DATA_DIR="$tmp/restored"
"$current.previous" restore --in "${snapshots[0]}"
deploy/install-signed.sh rollback
cmp "$current" "$tmp/original"
"$current" migrate
"$current" tenant provision --slug upgrade
"$current" version
echo 'Ritorno al binario e ai dati precedenti verificato'
