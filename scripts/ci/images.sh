#!/usr/bin/env bash
# Una build nativa per architettura. In una ricostruzione il codice e la ricetta possono
# provenire da due commit diversi: entrambi rimangono identificabili nell'immagine.
set -euo pipefail
source_sha=$(git -C "$SOURCE" rev-parse HEAD)
recipe_sha=$(git rev-parse HEAD)
output="${OUTPUT_DIR:-$PWD/out}/$ARCH"
mkdir -p "$output"
if [ "$source_sha" != "$recipe_sha" ]; then
  mkdir -p "$SOURCE/deploy/healthcheck"
  cp deploy/healthcheck/main.go "$SOURCE/deploy/healthcheck/"
fi
args=(--builder "$(docker context show)" --load --provenance=false --build-arg "VERSION=$VERSION" --build-arg "COMMIT=$source_sha"
      --label "org.opencontainers.image.revision=$source_sha"
      --label "org.opencontainers.image.source=https://github.com/$GITHUB_REPOSITORY"
      --label "org.opencontainers.image.version=$VERSION"
      --label "org.opencontainers.image.licenses=AGPL-3.0-only"
      --label "io.regia.recipe=$recipe_sha")
docker buildx build "${args[@]}" --pull --no-cache --label "org.opencontainers.image.title=Regia" -f deploy/Dockerfile -t "regia:server-$ARCH" "$SOURCE"
bash scripts/ci/check-image.sh "regia:server-$ARCH"
docker buildx build "${args[@]}" --label "org.opencontainers.image.title=Regia (demo)" --build-arg "BASE=regia:server-$ARCH" -f "$SOURCE/deploy/Dockerfile.demo" \
  -t "regia:demo-$ARCH" "$SOURCE"
if [ -f "$SOURCE/scripts/check-demo-image.sh" ]; then
  bash scripts/check-demo-image.sh "regia:demo-$ARCH" "regia:server-$ARCH"
else
  bash scripts/ci/check-image.sh "regia:demo-$ARCH" 600
fi
for variant in server demo; do
  image="regia:$variant-$ARCH"
  [ "$(docker image inspect "$image" --format '{{.Architecture}}')" = "$ARCH" ]
  docker image inspect "$image" --format '{{.Id}}' > "$output/$variant.id"
  syft scan "docker:$image" -o "cyclonedx-json=$output/$variant-$ARCH.cdx.json"
  jq -e '.bomFormat=="CycloneDX" and (.components|length)>0' "$output/$variant-$ARCH.cdx.json" >/dev/null
done
docker save "regia:server-$ARCH" "regia:demo-$ARCH" | zstd -T2 -o "$output/images.tar.zst"
