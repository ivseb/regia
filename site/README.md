# Sito di Regia

Il sito è statico. La home, le soluzioni per ruolo, la demo guidata e le schede di prodotto rimandano alle regole funzionali, alle procedure e ai riferimenti tecnici. Le pagine esistenti in `documentazione/` e le guide conservano i loro indirizzi.

## Prova locale

Servono Git con Git LFS, Node.js 24 e la versione di Go indicata in [go.mod](../go.mod). Dalla radice del repository esegui questi comandi.

```sh
git lfs pull
cd site
npm ci
npx playwright install --only-shell chromium
SITE_BASE=/ npm test
python3 -m http.server 4189 --bind 127.0.0.1 --directory dist
```

Apri [la home locale](http://127.0.0.1:4189/). Per il solo aggiornamento dei contenuti usa `SITE_BASE=/ npm run build`. Questa build include il manuale HTML autonomo e legge il catalogo dati dal repository. La generazione dei PDF e dei dettagli dei vincoli SQL richiede la build di pubblicazione.

Se Git ha lasciato puntatori LFS nella copia di lavoro, il generatore cerca i file nella cache locale e verifica la dimensione. Per vedere i collegamenti alle versioni precedenti servono i tag del repository.

## Build di pubblicazione

La base predefinita è `/regia/`. Per riprodurre [il flusso di GitHub Pages](../.github/workflows/pages.yml), esegui da questa cartella con PostgreSQL 16 installato e un utente ordinario.

```sh
export REGIA_PG_BIN=/usr/lib/postgresql/16/bin
npm run release
STRICT_ANCHORS=1 npm run check
```

Adatta il percorso dei binari alla macchina. Il comando esegue le migrazioni su un cluster temporaneo, confronta il catalogo con quello in Git e legge i vincoli. Chromium stampa i manuali. Per servire questa stessa build in locale monta `dist/` sotto `/regia/`, oppure imposta `export SITE_BASE=/` prima di entrambi i comandi e usa il server descritto sopra.

Ogni build ricrea `dist/`. I file da distribuire sono in questa cartella.

- `manual/print/manual.html` e `en/manual/print/manual.html` incorporano immagini e font. I rimandi al sito e i video richiedono la rete. I PDF delle due lingue sono accanto ai file HTML.
- `openapi/integration.json` raccoglie le operazioni per le integrazioni. I file per area comprendono anche le chiamate interne.
- `search-it.json`, `search-en.json` e `go-symbols.json` alimentano la ricerca dal browser. Le ricerche restano sul dispositivo.

## Aggiornare una funzione

1. Aggiorna i testi delle due lingue in [italiano](../web/src/i18n/it/site/) e [inglese](../web/src/i18n/en/site/) seguendo il [glossario](../web/src/i18n/GLOSSARIO.md). In `areas.json` mantieni allineati benefici, esempi e procedure. In `decisions.json` descrivi condizioni ed esiti verificabili.
2. In [catalog.mjs](catalog.mjs) collega l’area al capitolo pratico, alle schermate e alle fonti tecniche. Per i collegamenti di aiuto dall’applicazione aggiorna [manual.ts](../web/src/lib/manual.ts) e il suo test. I prefissi specifici precedono quelli generici.
3. Per il testo esteso modifica la fonte Markdown in [docs](../docs/). Mantieni stabili gli indirizzi usati dall’applicazione. Le guide pratiche hanno una versione per lingua. Gli approfondimenti tecnici originali restano in italiano.
4. Se cambia un contratto HTTP, dalla radice rigenera i file con `make openapi`. In [references.mjs](references.mjs) controlla quali rotte sono documentate per le integrazioni. Per quelle nuove verifica autenticazione, parametri ed esempi in [integration.mjs](integration.mjs) e aggiungi una prova in [check-portal.mjs](check-portal.mjs).
5. Se cambia il database rigenera il catalogo con `make schema` dalla radice. I riferimenti Go e TypeScript sono estratti dai sorgenti durante la build. Aggiorna la documentazione accanto al codice.
6. Verifica prima la pagina interessata su schermo grande e piccolo. Esegui i controlli con la stessa base della build. I test verificano i collegamenti, gli indici di ricerca, i cataloghi, i contratti e alcuni percorsi in Chromium con controlli automatici di accessibilità. Verifica anche manualmente leggibilità, navigazione da tastiera e impaginazione dei PDF.
