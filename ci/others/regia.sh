#!/bin/sh
# A cosa serve: lancia regia-ci in Docker su qualunque sistema di CI che ha
#   Docker. Uso:   ci/others/regia.sh scan --dir .
#                  ci/others/regia.sh gate --environment prod
# Cosa va cambiato: niente nel file. Il token arriva da un segreto del CI,
#   come variabile d'ambiente REGIA_TOKEN; anche REGIA_URL.
#   Se il sistema non è tra quelli riconosciuti (GitHub, Gitea, GitLab,
#   Jenkins, Azure DevOps, Bitbucket, CircleCI), imposta a mano prima di
#   chiamare lo script:
#     REGIA_SERVICE   il nome del servizio in Regia
#     REGIA_VERSION   la versione che si sta consegnando
#   Poi controlla con «regia-ci info» che cosa ha riconosciuto: se repository,
#   commit o ramo risultano vuoti, regia-ci non li ha trovati nell'ambiente
#   (questo script passa all'immagine solo le variabili REGIA_*).
#   Facoltative: REGIA_APPLICATION, REGIA_ENVIRONMENT, REGIA_OPERATION e, per deploy, REGIA_PLATFORM,
#   REGIA_EXPOSURE e REGIA_ADDRESS.
# Stato: scritto seguendo la documentazione di Docker, non ancora provato su un'istanza vera.

set -eu
: "${REGIA_URL:?manca REGIA_URL}"
: "${REGIA_TOKEN:?manca REGIA_TOKEN}"

# «analyze» vuole l'immagine con gli strumenti per il codice.
predefinita=ghcr.io/ivseb/regia-ci:latest
[ "${1:-}" = analyze ] && predefinita=ghcr.io/ivseb/regia-ci:analyze
immagine="${REGIA_IMMAGINE:-$predefinita}"

# Passa tutte le variabili REGIA_* presenti (il valore non compare nella riga di comando).
envs=""
for nome in $(env | sed -n 's/^\(REGIA_[A-Z_]*\)=.*/\1/p'); do
  [ "$nome" = "REGIA_IMMAGINE" ] && continue
  envs="$envs -e $nome"
done

# shellcheck disable=SC2086
exec docker run --rm -v "$PWD:/work" -w /work $envs "$immagine" "$@"
