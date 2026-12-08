# Video delle guide pratiche

Ogni capitolo di `docs/guide/` ha un video. Il video non si registra a mano: uno script in
`capitoli/NN-nome.ts` usa l'interfaccia sui dati di esempio e lo «studio» (`studio.ts`) lo riprende,
una volta in inglese e una in italiano. Quando l'interfaccia cambia si rilancia lo script.

```bash
make web build                      # serve bin/regia aggiornato
cd web
pnpm guide                          # tutti i capitoli, en e it (avvia un server con seed e dati demo)
pnpm guide -g 02-richieste          # un solo capitolo
pnpm guide --project=it             # una sola lingua
E2E_URL=http://e2e.localhost:8149 pnpm guide -g 02   # contro un server già avviato
```

Escono, in `docs/guide/video/`: `NN-nome.en.mp4`, `.en.jpg` (copertina), `.en.vtt` (sottotitoli) e
gli stessi con `.it.`. Servono `ffmpeg` nel PATH e Chrome.

Per i video da pubblicare registra una lingua alla volta (`--project=it`, poi `--project=en`): ogni lancio parte
da un server nuovo, e nelle pagine che contano tutto (Cruscotto, Rilasci) non restano i dati dell'altra lingua.

## Regole per scrivere un capitolo

1. **Un capitolo racconta un compito, non un elenco di pagine.** Tre-cinque punti, due-quattro minuti.
   Ogni passo ha una didascalia che dice che cosa si sta facendo e perché, in una frase (al più 110
   caratteri), in inglese e in italiano. Niente «clicca qui»: «Apri la richiesta», «Lo sponsor approva».
2. **I dati li prepara lo script, fuori ripresa, via API** (prima di `opening`), con nomi veri e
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
