# Avvio di Regia

Il primo caricamento parte da `web/src/main.tsx`. La lingua pubblica, la coppia di font scelta e la query di sessione partono in parallelo. I font locali usano il fallback del tema durante il caricamento. Il primo disegno non attende `document.fonts.load`.

- Se la sessione è valida, `app.tsx` carica TanStack Router e il catalogo dell'applicazione. La route iniziale usa la risposta già disponibile in TanStack Query. La scelta della pagina per ruolo rimane in `landing.tsx`.
- Dopo un 401, il client carica il login insieme alla configurazione OIDC. Il secondo fattore e il router vengono caricati solo quando servono. La risposta di login o della verifica MFA aggiorna la stessa query di sessione.
- Gli inviti, la scelta della password e la pagina di errore OAuth continuano a usare le rispettive route indipendentemente dallo stato della sessione.
- Solo una risposta della chiave esatta `["me"]` aggiorna lingua e preferenze. La chiave `["me", "profilo"]` descrive il profilo di lavoro.

## Aggiungere una pagina

Tenere nella parte sincrona del router percorsi, validatori e parametri. Usare un import dinamico per il componente. Un valore importato da una pagina ne rende raggiungibili anche le dipendenze statiche. Per costanti e validatori condivisi vedere `routeSearch.ts`. I gruppi in `web/vite.config.ts` accorpano pagine della stessa area e separano i componenti condivisi.

Il generatore `scripts/gen-i18n.mjs` conserva il catalogo tipizzato originale e genera i dati per lingua e gruppo. Le chiavi condivise restano in `app`. In `web/src/i18n/packs.ts` si possono assegnare prefissi esclusivi a un gruppo. In quel caso ogni ingresso alla pagina deve usare `withTexts` per caricare codice e testi insieme. Per esempio, l'editor dei documenti si apre sia dal router sia dal documento. Al cambio lingua vengono ricaricati i gruppi già richiesti. In sviluppo Vite usa i cataloghi sorgente per l'aggiornamento a caldo.

## Verifica su una build di produzione

Dalla radice del progetto, con le dipendenze di sviluppo e Chrome installati, eseguire

```sh
make web build-dev
cd web
E2E_BIN=bin/regia-dev pnpm e2e e2e/setup/bootstrap.spec.ts e2e/access/login.spec.ts e2e/interface/language.spec.ts e2e/interface/themes.spec.ts
```

La build esegue `web/compress.mjs` prima che Go incorpori il frontend. Il server serve le copie gzip di JS e CSS ai client compatibili, conserva gli originali e varia la risposta in base ad `Accept-Encoding`. Gli asset con hash restano in cache per un anno. L'HTML viene riverificato a ogni apertura.

Il test del login misura una prima navigazione e una seconda scheda nello stesso contesto, senza intercettare richieste. Conteggia anche documento, API e font. La dimensione è la somma di `encodedBodySize` per le voci con `transferSize` positivo. Le soglie a freddo sono meno di 15 richieste e meno di 300.000 byte. A caldo sono ammesse al massimo quattro richieste e meno di 10.000 byte. I tempi dipendono dalla macchina e dal carico concorrente, quindi il test non usa soglie in millisecondi.
