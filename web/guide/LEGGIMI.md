# Video delle guide pratiche

I capitoli da 01 a 11 hanno dodici filmati per lingua. Il 06 ha due parti, `06-` e `06b-`. Il 12 è il caso illustrato Voltaria. Le sue schermate italiane sono d’archivio. Quando cambia un percorso verifica i rimandi in entrambe le versioni del caso.

Il 13 mostra Discovery e Vision. Crea un’organizzazione isolata nel laboratorio locale per provare le due modalità di approvazione del budget.

## Quando rivedere una guida

Dalla radice del progetto confronta il codice con quello dell’ultimo collaudo oppure indica una revisione o un elenco di file.

```bash
node web/guide/ricontrolla.mjs
node web/guide/ricontrolla.mjs --base HEAD~1
node web/guide/ricontrolla.mjs --files web/src/pages/GlobalSearch.tsx
```

Il comando considera anche le modifiche locali e i nuovi sorgenti. Per ogni corrispondenza elenca i capitoli e suggerisce le prove IT ed EN. È un promemoria basato sui nomi dei file. Un cambio di menu condiviso segnala tutte le guide. Se rinomini un componente o cambi un percorso attraverso una configurazione, rivedi anche la mappa in `ricontrolla.mjs`. Aggiorna `verified` solo dopo aver verificato in entrambe le lingue tutti i capitoli interessati dal confronto.

## Prove, schermate e registrazione

Servono Chrome e `ffmpeg` nel PATH. Usa il server temporaneo del progetto con seed e dati fittizi. Le prove scrivono dati e possono cambiare ruoli, regole e decisioni. Non usare organizzazioni reali. Non generare inviti o mostrare dati riservati in ripresa.

```bash
make web build
cd web
GUIDE_CHECK=1 pnpm guide --project=it -g '02-'                # prova senza produrre file
GUIDE_CHECK=1 GUIDE_PHOTOS=1 pnpm guide --project=en -g '02-' # aggiorna solo le schermate
pnpm guide --project=it -g '06-|06b-'                        # registra entrambe le parti
pnpm guide --project=it                                      # tutti i filmati italiani
pnpm guide --project=en                                      # tutti i filmati inglesi
```

Ogni comando avvia un server nuovo, così i contatori di un’altra lingua non entrano nelle riprese. Per riusare un ambiente di prova imposta `E2E_URL` sul solo server demo locale. Registra con un solo worker. Il capitolo prepara i dati prima dell’apertura, guida il browser e sceglie il punto della schermata con `s.photo()`. Per un secondo scatto usa un suffisso descrittivo, per esempio `s.photo("-perimetro")`. Aggiungi il rimando nei testi IT ed EN e il suffisso fra le schermate attese in `site/check-links.mjs`. Nelle registrazioni lo studio conserva i fotogrammi fermi per il tempo di lettura e usa lo stesso orologio per i sottotitoli.

Le schermate vanno in `docs/guide/img/NN-nome.it.jpg`. Filmato, copertina e sottotitoli vanno in `docs/guide/video/` con suffissi `.it.mp4`, `.it.jpg` e `.it.vtt`. Per l’inglese usa `.en.`. Aggiorna anche il testo e i collegamenti nelle due guide. Da `site/` esegui `npm ci` e `STRICT_ANCHORS=1 npm test`. Il controllo verifica i rimandi reciproci, il numero di filmati, le lingue e i nomi delle risorse. Apri i filmati, prova la ricerca temporale e confronta le didascalie con le azioni.

## Regole per scrivere un capitolo

1. **Un capitolo racconta un compito, non un elenco di pagine.** Tre-cinque punti, due-quattro minuti.
   Ogni passo ha una didascalia che dice che cosa si sta facendo e perché, in una frase (al più 110
   caratteri), in inglese e in italiano. Niente «clicca qui»: «Apri la richiesta», «Lo sponsor approva».
2. **I dati li prepara lo script, fuori ripresa, via API** (prima di `opening`), con nomi fittizi e
   leggibili nella lingua del video (`s.t("…", "…")`): niente suffissi casuali a schermo. Lo script si
   lancia due volte (en, it) e deve poter essere rilanciato: non contare su dati lasciati da un giro
   precedente e non dare per scontata una chiave (DEM-12): prendila dalla risposta dell'API.
3. **Si agisce come una persona**: `s.click`, `s.type`, `s.hover`, `s.scroll`, `s.spot` (mette in
   evidenza). Mai `locator.click()` diretto dentro un passo: il puntatore non si muoverebbe.
   I selettori per ruolo e nome, nella lingua del video (`s.t("Requests", "Richieste")`).
4. **Si cambia persona con `s.login("sponsor", "/da-fare")`** tra un passo e l'altro, e la didascalia
   lo dice («Now as the sponsor…»). Le persone dei dati di esempio sono in `scripts/dev-seed.sh`.
5. **Niente attese fisse lunghe**: lo studio tiene già ogni didascalia il tempo di leggerla.
6. **Guarda il risultato.** Dopo ogni ripresa estrai qualche fotogramma
   (`ffmpeg -ss 12 -i video.mp4 -frames:v 1 f.jpg`) e controlla: didascalia leggibile e non sopra ciò
   che si sta mostrando, puntatore dove serve, nessun errore rosso, nessuna pagina vuota o a metà.
