#!/usr/bin/env bash
# Si ricompone l'indice dalle immagini già provate. Le etichette mobili vengono spostate
# solo dopo avere verificato entrambe le architetture e le due varianti.
set -euo pipefail
image="ghcr.io/$GITHUB_REPOSITORY"
candidate="candidate-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"

stage() {
  local arch variant ref digest actual expected
  for arch in amd64 arm64; do
    zstd -dc "verified-$arch/images.tar.zst" | docker load
    for variant in server demo; do
      ref="regia:$variant-$arch"
      actual=$(bash "$(dirname "$0")/image-id.sh" "$ref")
      expected=$(cat "verified-$arch/$variant.id")
      if [ "$actual" != "$expected" ]; then
        echo "Impronta di $ref diversa da quella verificata: $actual invece di $expected" >&2
        exit 1
      fi
    done
  done
  for arch in amd64 arm64; do
    for variant in server demo; do
      ref="regia:$variant-$arch"
      docker tag "$ref" "$image:$candidate-$variant-$arch"
      docker push "$image:$candidate-$variant-$arch"
    done
  done
  for variant in server demo; do
    docker buildx imagetools create --metadata-file "$variant.json" -t "$image:$candidate-$variant" \
      "$image:$candidate-$variant-amd64" "$image:$candidate-$variant-arm64"
    digest=$(jq -er '."containerimage.descriptor".digest | select(test("^sha256:[0-9a-f]{64}$"))' "$variant.json")
    docker buildx imagetools inspect --raw "$image@$digest" | jq -e \
      '[.manifests[] | select(.platform.os=="linux") | .platform.architecture] | sort == ["amd64","arm64"]'
    echo "$variant=$digest" >> "$GITHUB_OUTPUT"
  done
}

promote() {
  local server="$image@${SERVER:?}" demo="$image@${DEMO:?}"
  [[ "$VERSION" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
  if [ -n "${REVISION:-}" ]; then
    docker buildx imagetools create -t "$image:$REVISION" "$server"
    docker buildx imagetools create -t "$image:$REVISION-demo" "$demo"
  fi
  docker buildx imagetools create -t "$image:$VERSION-demo" "$demo"
  docker buildx imagetools create -t "$image:$VERSION" "$server"
}

case "${1:?}" in
  stage) stage ;;
  version) promote ;;
  aliases)
    docker buildx imagetools create -t "$image:demo" "$image@${DEMO:?}"
    docker buildx imagetools create -t "$image:${VERSION%.*}" -t "$image:latest" "$image@${SERVER:?}"
    ;;
  *) exit 2 ;;
esac
