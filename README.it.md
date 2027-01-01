<p><img src="docs/logo.svg" alt="" width="56" height="56"></p>

# Regia

Piattaforma enterprise per governare il lavoro di un'azienda, dalla richiesta alla produzione: demand e portafoglio, SDLC con stage-gate, work management, Knowledge, DevSecOps, conformità (DORA, NIS2, ISO 27001, GDPR, AgID) e architettura enterprise.

**Un solo binario Go, che avvia e gestisce da sé il suo Postgres** (nell'immagine Docker c'è già Postgres 18). Multi-tenant con Row Level Security, interfaccia in italiano e inglese, AI facoltativa.

- **Sito e documentazione:** <https://ivseb.github.io/regia/>
- **Licenza:** [AGPL-3.0-only](LICENSE), © 2026 Ivan Sebben. Dettagli e componenti di terze parti: [docs/license.md](docs/license.md) e [NOTICE](NOTICE).

## Moduli

- **Demand e portafoglio:** richieste di business con processi versionati e stage-gate, valutazioni con questionari, approvazioni, graduatoria, cabina di portafoglio, budget gerarchico.
- **Work e delivery:** spazi di team, backlog, board, sprint, epic collegati alle richieste, timesheet con approvazioni.
- **Knowledge** comprende spazi documentali, bozze private, ricerca, versioni, commenti in linea, conferme di lettura ed esportazioni PDF e DOCX.
- **DevSecOps:** connettori GitHub, GitLab e Gitea, API per le pipeline, cruscotto di ciò che gira, rilasci e certificazioni, SBOM, vulnerabilità governate, politiche della pipeline, gate di rilascio.
- **Conformità e rischi:** cataloghi normativi, controlli, rischi ICT, fornitori, registro delle informazioni, incidenti, vista DPO.
- **Architettura enterprise:** capacità, applicazioni, dipendenze e diagrammi.

## Provarlo

Al primo avvio la demo ripristina le organizzazioni di prova incluse nell’immagine. I riavvii sullo stesso volume conservano le modifiche.

```bash
docker run -d --name regia-demo -p 127.0.0.1:8080:8080 ghcr.io/ivseb/regia:demo
```

Si entra da <http://localhost:8080> come `admin@demo.test`, password `prova-locale-2026!`. Le password della demo sono pubbliche: solo per provare, mai con dati veri.

Per un'installazione vera, con Docker (l'immagine contiene già Postgres 18):

```bash
docker run -d --name regia -p 8080:8080 -v regia-data:/data --stop-timeout 60 ghcr.io/ivseb/regia:latest
docker exec -it regia cat /data/keys/setup.code
```

Quando Regia è pronto, apri la pagina di accesso sulla macchina locale o tramite HTTPS. Inserisci il codice monouso, valido un’ora, e crea la prima organizzazione. Il primo account amministra anche l’istanza. Dopo l’accesso si apre la [guida al primo avvio](docs/first-setup.md).

In alternativa, crea l’organizzazione dal terminale con il comando seguente.

```bash
docker exec -it regia regia tenant create --data /data --slug acme --name "ACME S.p.A." --admin-email nome@azienda.it --platform-admin
```

Poi si entra da <http://localhost:8080>. I binari per Linux e macOS sono allegati a ogni [release](https://github.com/ivseb/regia/releases).

Dal sorgente (servono Go, Node 24 con pnpm e i binari di Postgres ≥ 16, oppure `REGIA_PG_BIN`):

```bash
make web build   # frontend e binario in bin/regia
make seed        # organizzazioni di prova "demo" e "altro" (compila il binario di sviluppo bin/regia-dev)
make run         # avvia bin/regia-dev su http://127.0.0.1:8080; in produzione si usa bin/regia
```

Esercizio, backup, aggiornamenti e Docker: [docs/operations.md](docs/operations.md). Sviluppo e test: [docs/development.md](docs/development.md).

## Documentazione

- Le guide pratiche in [italiano](docs/guide/README.md) e [inglese](docs/guide/en/README.md) seguono una richiesta dall’idea alla produzione. Per ogni lingua trovi 13 capitoli e 13 video sottotitolati. Il capitolo 12 presenta il caso illustrato di Voltaria. Il [capitolo 13](docs/guide/13-discovery.md) parte dalle interviste e segue due Demand con esiti diversi.
- **Come si collegano le cose**: gli oggetti, chi li usa e un glossario, in [docs/how-it-works.md](docs/how-it-works.md).
- **Amministrazione, connettori e API**: installare, gestire e collegare Regia, in [`docs/`](docs/).
- **Per chi sviluppa**: come è fatto il codice, modulo per modulo, da [docs/development.md](docs/development.md).

Tutto è pubblicato su <https://ivseb.github.io/regia/documentazione/>.

## Contributi

Per ora il repository **non accetta contributi di codice esterni**: tutto il codice resta di un solo titolare (motivo in [docs/license.md](docs/license.md)). Segnalazioni e idee sono benvenute nelle issue ([CONTRIBUTING.md](CONTRIBUTING.md)); vulnerabilità: [SECURITY.md](SECURITY.md).

---

**English:** [README.md](README.md).
