# syntax=docker/dockerfile:1
# Immagine unica di Regia: binario Go + Postgres 18 incluso, gestito dal binario.
# Lo stesso artefatto serve per SaaS (con DATABASE_URL esterno) e on-premise (Postgres incluso).
#
# Base Alpine minimale: di Postgres si copiano solo i programmi che il binario usa
# (postgres, initdb, pg_dump, pg_restore), i moduli e i file di share, e si installano solo
# le librerie a cui sono collegati e i programmi necessari all’avvio e al controllo di salute.
#
#   docker build -f deploy/Dockerfile -t regia .                       # con pgvector
#   docker build -f deploy/Dockerfile --build-arg PGVECTOR=false -t regia:slim .
#
# Senza pgvector lo schema funziona lo stesso (la tabella degli embedding nasce solo se
# l'estensione è disponibile) e la ricerca semantica resta spenta.

ARG ALPINE_VERSION=3.24

FROM --platform=$BUILDPLATFORM node:24-alpine AS web
WORKDIR /src/web
RUN corepack enable
COPY web/package.json web/pnpm-lock.yaml ./
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY web/ ./
COPY scripts/check-contrast.mjs scripts/gen-i18n.mjs /src/scripts/
RUN pnpm build

FROM golang:1.26-alpine AS go
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
COPY --from=web /src/internal/webui/dist/app ./internal/webui/dist/app
ARG VERSION=dev
ARG COMMIT=sconosciuto
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" -o /regia ./cmd/regia

COPY deploy/healthcheck/main.go /src/healthcheck.go
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /healthcheck /src/healthcheck.go

# Pacchetti di Postgres 18 di Alpine: da qui si prende solo ciò che serve.
FROM alpine:${ALPINE_VERSION} AS pg
ARG PGVECTOR=true
ARG PGVECTOR_VERSION=0.8.7
ARG PGVECTOR_SHA256=cac0b10c360f05b2d521200105ba3697e773d4cd3731f5a915a7e37ebe0bea85
RUN apk add --no-cache postgresql18 postgresql18-contrib postgresql18-client \
 && mkdir -p /out/bin /out/licenses \
 && cd /usr/libexec/postgresql18 && cp -p postgres initdb pg_dump pg_restore /out/bin/
# Alpine 3.24 distribuisce solo pgvector 0.8.1 per Postgres 18. Compiliamo
# la versione corretta con gli stessi header del server, senza ottimizzazioni
# specifiche della CPU di compilazione. Il compilatore resta in questo stadio.
RUN if [ "$PGVECTOR" = "true" ]; then \
        apk add --no-cache postgresql18-dev gcc musl-dev make \
     && wget -q -O /tmp/vector.tgz "https://codeload.github.com/pgvector/pgvector/tar.gz/refs/tags/v${PGVECTOR_VERSION}" \
     && echo "${PGVECTOR_SHA256}  /tmp/vector.tgz" | sha256sum -c - \
     && tar -xzf /tmp/vector.tgz -C /tmp \
     && cd "/tmp/pgvector-${PGVECTOR_VERSION}" \
     && make -j2 OPTFLAGS="" with_llvm=no \
     && make install OPTFLAGS="" with_llvm=no \
     && grep -F "default_version = '${PGVECTOR_VERSION}'" /usr/share/postgresql18/extension/vector.control \
     && cp LICENSE /out/licenses/pgvector; \
    fi

# Costruiamo un filesystem Alpine con i soli pacchetti di esecuzione. Il
# database di apk resta disponibile per inventario, scansioni e immagine demo.
# initdb avvia postgres tramite /bin/sh. Di dash serve solo l'eseguibile:
# l'installazione del pacchetto completo richiederebbe anche BusyBox.
FROM alpine:${ALPINE_VERSION} AS runtime
RUN apk add --no-cache dash \
 && mkdir -p /out/etc/apk /out/bin /out/data /out/tmp \
 && cp -r /etc/apk/keys /etc/apk/repositories /out/etc/apk/ \
 && apk --root /out --initdb --no-cache add alpine-release alpine-baselayout-data apk-tools \
        icu-data-full icu-libs libldap libpq libxml2 liburing lz4-libs zstd-libs xz-libs \
        libstdc++ libgcc tzdata tini uutils \
 && ln -s /bin/uutils /out/bin/cat \
 && chroot /out /bin/cat /etc/alpine-release \
 && cp /usr/bin/dash /out/bin/sh \
 && addgroup -S -g 10001 regia \
 && adduser -S -D -H -u 10001 -G regia -h /data -s /sbin/nologin regia \
 && grep '^regia:' /etc/group >> /out/etc/group \
 && grep '^regia:' /etc/passwd >> /out/etc/passwd \
 && chown regia:regia /out/data && chmod 700 /out/data && chmod 1777 /out/tmp

FROM scratch
COPY --from=runtime /out/ /
COPY --from=pg /out/licenses/ /usr/share/licenses/regia/
COPY --from=pg /out/bin/ /usr/libexec/postgresql18/
COPY --from=pg /usr/lib/postgresql18/ /usr/lib/postgresql18/
COPY --from=pg /usr/share/postgresql18/ /usr/share/postgresql18/
COPY --from=go /regia /usr/local/bin/regia
COPY --from=go /healthcheck /usr/local/bin/healthcheck
COPY LICENSE NOTICE /usr/share/licenses/regia/
LABEL org.opencontainers.image.licenses="AGPL-3.0-only"
ENV REGIA_DATA_DIR=/data \
    REGIA_PG_BIN=/usr/libexec/postgresql18 \
    REGIA_HTTP_ADDR=:8080 \
    REGIA_LOG_FORMAT=json
# Postgres non può girare come root: tutto gira come utente regia (uid 10001).
USER regia
VOLUME ["/data"]
EXPOSE 8080
# Il primo avvio fa initdb e le migrazioni; un aggiornamento fa prima il backup automatico.
HEALTHCHECK --interval=30s --timeout=3s --start-period=120s --retries=3 \
    CMD ["/usr/local/bin/healthcheck"]
# tini è il processo 1: inoltra SIGTERM a regia e raccoglie i processi orfani. regia chiude
# le richieste aperte (fino a 20 s) e poi ferma Postgres (fino a 20 s): serve
# `docker stop -t 60` o `stop_grace_period: 60s`, perché il default di 10 s può interromperlo.
STOPSIGNAL SIGTERM
ENTRYPOINT ["/sbin/tini", "--", "/usr/local/bin/regia"]
CMD ["serve"]
