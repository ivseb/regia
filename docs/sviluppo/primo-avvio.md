# Primo avvio guidato (proposta 7B)

Pagina `/configurazione/avvio` («Inizia da qui»), solo per `tenant.admin`. Tre schede: **Passi**, **Modelli**, **Cosa è applicato**. Codice: `internal/api/avvio*.go`, `web/src/pages/Avvio.tsx`, `web/src/pages/AvvioStrip.tsx`, migrazione `0061_primo_avvio.sql`.

## Passi (checklist calcolata)
Undici passi. Ai primi otto l'accordatura di dicembre 2026 ha aggiunto «Spazi di lavoro» e «Valutazioni e approvazioni», venuti dal vecchio percorso guidato; poi è arrivato «Codice e vulnerabilità», fatto quando c'è un'integrazione attiva con GitHub, Gitea o GitLab, che porta a «Prepara le vulnerabilità» (non serve a DevSecOps spento). I primi otto (organizzazione e lingua, moduli, persone, team, processo della richiesta, organi di governo, norme, prima richiesta). Lo stato lo calcola `computeAvvio` da ciò che c'è nel tenant: nessuna spunta manuale. Il passo «Persone» è fatto quando c'è qualcuno oltre a chi configura e nessuna azione che ferma il lavoro di un modulo acceso è scoperta (`role_gaps`, [Chi fa cosa](chi-fa-cosa.md)); sotto il passo compare l'incoerenza `ruoli_scoperti`. Un passo di un modulo spento vale «non serve». La striscia in testa alle pagine resta finché non è tutto fatto; a passi completi si può richiudere (`avvio_stato`) e riaprire dalla pagina.

## Modelli per tipo di azienda
`avvioCatalogo` (`avvio_modelli.go`) elenca i modelli. Un modello **non duplica** niente: rilancia le `Provision` dei moduli (idempotenti), importa gli starter dei cataloghi (`grc.ImportStarter`), accende i moduli e aggiunge gli organi di governo tipici. Disponibili: `banca_assicurazione` (DORA, NIS2, quattro comitati, tutti i moduli) e `demand_snello` («Demand snello, valutazioni nel progetto»: le stesse Provision più `reviews.ApplyLean`, che sposta le valutazioni sul progetto e sui work package con nuove versioni dei processi; l'anteprima elenca anche i tipi di valutazione e le nuove versioni, vedi [valutazioni-progetto.md](valutazioni-progetto.md)). Lo stesso modello si applica da riga di comando a un'organizzazione esistente con `regia tenant apply-model`. `software_house`, `pmi`, `pa`, `consulente` hanno la struttura ma sono «in arrivo» (`Available: false`: anteprima e applicazione rifiutate con `validation.avvio.model_unavailable`).

L'**anteprima** esegue il modello in un punto di salvataggio (`tx.Begin`) e lo annulla: l'elenco è quello vero, non una descrizione scritta a parte. Ogni voce è «nuovo» o «già presente»; applicare due volte non crea doppioni.

I testi normativi dei cataloghi di partenza sono segnati **«da verificare»** (badge e nota) finché un amministratore non li conferma (`POST /avvio/applicato/cataloghi/{key}/verifica`, riga `catalogo` con `verified_at`). Vale per ogni framework con `frameworks.starter`, anche se importato a mano.

### Modello «SDLC regolato» (`sdlc_regolato`)
Parte del modello snello e aggiunge `regolato.Apply` (`internal/modules/regolato`, contenuti d'esempio generici in `starter/*.json`, nei formati che i moduli già importano). Gira dopo la creazione degli organi (le politiche li citano) e prima della traduzione dei nomi. Ogni passo è «crea se manca»: riapplicato non duplica e non tocca ciò che l'organizzazione ha già scritto (nell'anteprima è «già presente»; una politica «Chi approva» si riscrive solo se è ancora alla versione 1).
- **Campi** del progetto (dimensione, metodologia, esposizione, dati personali, AI, cloud, fornitori, funzione critica, coinvolgimento della Design Authority) e due calcolati (classe di sicurezza, giorni e budget di test e automazione); le opzioni del tipo di intervento si rinominano, non si aggiungono.
- **Etichette di criticità**, **catalogo d'esempio** dei requisiti (con `owner_from: catalog_team`, vedi N2), **sei questionari** con i loro tipi di valutazione e le regole di apertura sul processo del progetto, **modelli di piano** (cascata a sette fasi, predefinito se ancora «mixed»; correttiva) e processo variante `project_correttiva`, **piano documentale** per dimensione.
- **Chi approva**: cancello di fase per dimensione (grande a due firme, con la Design Authority se coinvolta), change request del progetto, budget oltre 50.000 euro al comitato investimenti; l'autorizzazione del change per classe e l'accettazione UAT sono già quelle di partenza dei moduli.
- **Vulnerabilità e test**: tempi 30/60/90 giorni uguali per tutte le criticità, eccezioni fino a 365 giorni, gate di produzione (blocca) e di collaudo (avvisa), criteri di uscita dei cicli, cadenza dei test di sicurezza 12/24/36 mesi.
- **Deroghe, change, agenda**: tre classi di deroga, due modelli di change standard in bozza (non approvati), finestra della Design Authority nel mese successivo.
- Il parere di conformità (N5) si apre una volta sola per progetto: `open_review` con regola deduplica per tipo e bersaglio.
Non fa: DORA (`Catalogs` vuoto), campagna d'esempio, import CSV del catalogo.

## Cosa è applicato e ripristino
`avvio_applicazioni` ricorda i modelli applicati, gli oggetti che hanno portato e le verifiche. I processi di partenza si riconoscono dalla chiave (registro `engine.Starter`), senza riga. Per ognuno si confronta la versione pubblicata con l'**originale**, cioè l'ultima versione creata dalla stessa transazione di provisioning (stesso `created_at`, `baseline` in `avvio_applicato.go`): non il file nudo, perché i moduli lo integrano alla creazione (gate delle valutazioni e dei requisiti). Se differisce è «modificato» e `Ripristina` (con anteprima della differenza e `from_version` contro le pubblicazioni concorrenti) salva l'originale come bozza e lo pubblica come nuova versione; le richieste già avviate restano sulla loro versione. Limite noto: se un modulo viene provisionato in un secondo momento, le sue integrazioni non rientrano nell'originale.

## Stati vuoti
`web/src/views/ListaVuota.tsx` (liste di richieste, rischi, incidenti, controlli, documenti, applicazioni, asset, impatti: appare se non esiste nemmeno un elemento del tipo), più piccoli interventi in Board, Rischi, Conformità e Documenti. Testi in `lavoro-vuoti.ts`.

## Prova
`internal/itest/avvio_test.go` e `web/e2e/ondata3-avvio.spec.ts` (tenant `avvio` creato da `scripts/dev-seed.sh`, account `avvio@demo.test`).
