#!/usr/bin/env bash
# Installare come regia-installa ed eseguire a servizio fermo con l'utente di
# Regia. La chiave pubblica è distribuita separatamente dal pacchetto.
set -euo pipefail
umask 077
fail() { printf '%s\n' "$*" >&2; exit 1; }
usage() { fail 'Uso: regia-installa install CARTELLA_PACCHETTO CHIAVE_PUBBLICA | regia-installa rollback'; }
digest() { openssl dgst -sha256 -r < "$1" | cut -d' ' -f1; }

[[ $EUID -ne 0 ]] || fail 'Eseguire con l’utente del servizio.'
[[ ${REGIA_DATA_DIR:-} == /* && -d $REGIA_DATA_DIR ]] || fail 'Indicare una cartella dati esistente in REGIA_DATA_DIR.'
[[ ${REGIA_INSTALL_DIR:-} == /* && -d $REGIA_INSTALL_DIR ]] || fail 'Indicare la cartella dei binari in REGIA_INSTALL_DIR.'
binary=${REGIA_INSTALL_BINARY:-regia}
case "$binary" in regia|regia-dev) ;; *) usage ;; esac
current="$REGIA_INSTALL_DIR/$binary"
previous="$current.previous"
[[ -f $current && -x $current && ! -L $current ]] || fail 'Binario installato assente o non regolare.'
lock="$REGIA_INSTALL_DIR/.$binary.updating"
mkdir "$lock" || fail 'Verificare se è già in corso un aggiornamento.'
trap 'rm -rf "$lock"' EXIT
next="$lock/next"
case ${1:-} in
  install)
    [[ $# -eq 3 ]] || usage
    # Verifica e attivazione usano gli stessi byte nella cartella privata.
    cp "$2/MANIFEST" "$lock/MANIFEST"
    cp "$2/MANIFEST.sig" "$lock/MANIFEST.sig"
    openssl pkeyutl -verify -pubin -inkey "$3" -rawin -in "$lock/MANIFEST" -sigfile "$lock/MANIFEST.sig" ||
      fail 'Firma del manifesto non valida.'
    expected=$(sed -n "s/^sha256 $binary=//p" "$lock/MANIFEST")
    [[ $expected =~ ^[0-9a-f]{64}$ ]] || fail 'Impronta del binario assente o ambigua.'
    cp "$2/$binary" "$next"
    ;;
  rollback)
    [[ $# -eq 1 ]] || usage
    [[ -f $previous && -f $previous.sha256 ]] || fail 'Binario precedente assente.'
    expected=$(cat "$previous.sha256")
    cp "$previous" "$next"
    ;;
  *) usage ;;
esac
[[ $(digest "$next") == "$expected" ]] || fail 'Impronta del binario non valida.'
chmod 0755 "$next"

# Sempre, anche con REGIA_BACKUP_BEFORE_MIGRATE=false. Un archivio creato dal
# binario in uso permette di recuperare i dati anche se il nuovo non parte.
backups=${REGIA_BACKUP_DIR:-"$REGIA_DATA_DIR/backups"}
[[ $backups == /* ]] || fail 'REGIA_BACKUP_DIR deve essere un percorso assoluto.'
mkdir -p "$backups"
snapshot=$(mktemp -d "$backups/$binary-$1-XXXXXXXX")/backup.tar
if [[ -n ${REGIA_BACKUP_PASSPHRASE_FILE:-}${REGIA_BACKUP_PASSPHRASE:-} ]]; then
  snapshot+=.age
fi
"$current" backup --out "$snapshot"
"$next" restore --check --in "$snapshot" ||
  fail 'Archivio danneggiato o schema incompatibile. Binario invariato.'
if cmp -s "$current" "$next"; then
  printf 'Binario già installato. Backup %s\n' "$snapshot"
  exit 0
fi
# Il servizio vede sempre un eseguibile intero, anche durante il cambio.
cp "$current" "$lock/previous"
chmod 0755 "$lock/previous"
digest "$lock/previous" > "$lock/previous.sha256"
mv -f "$lock/previous" "$previous"
mv -f "$lock/previous.sha256" "$previous.sha256"
mv -f "$next" "$current"
printf 'Binario installato. Backup %s\n' "$snapshot"
