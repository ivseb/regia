# Privacy (modulo `privacy`)

Il modulo serve a chi fa il DPO e a chi tiene la protezione dei dati personali: registro dei trattamenti, DPIA, violazioni con il conto alla rovescia delle 72 ore e flussi di dati tra le applicazioni. Non ha stato proprio: tutto sta nel database dell'organizzazione. Il dettaglio per chi usa la pagina (home, interfaccia, API in prosa) è in [dpo-view.md](dpo-view.md); qui c'è la mappa del codice e le regole. I riferimenti agli articoli del GDPR sono da verificare da una persona e nell'interfaccia si citano solo i numeri.

## Codice
- Pacchetto `internal/modules/privacy` (`New()`, nessuna dipendenza dal motore):
  - `privacy.go`: servizio, basi giuridiche (`LegalBases`), `BreachHours` (72), controllo dei permessi, `dataKinds` (legge ciò che l'applicazione dichiara sui dati tramite `architecture.ParseDataKinds`);
  - `treatments.go`: registro dei trattamenti, validazione, collegamento alle applicazioni, CSV (`WriteCSV`, che neutralizza le formule dei fogli di calcolo);
  - `dpia.go`: DPIA di un trattamento, collegamenti a rischi, controlli e valutazione «DPIA preliminare», passaggi di stato;
  - `breaches.go`: violazioni, segno del DPO, notifica al Garante;
  - `flows.go`: flussi di dati dal grafo dell'architettura;
  - `home.go`: numeri e liste della home.
- Rotte `internal/api/privacy/privacy.go`, registrate in `internal/api/privacy/routes.go` sotto `/api/v1/privacy`: `GET home`; `GET|POST treatments`, `GET treatments.csv`, `GET|PUT|DELETE treatments/{id}`; `GET|PUT treatments/{id}/dpia`, `POST treatments/{id}/dpia/transition`; `GET dpias`; `GET|POST breaches`, `GET|PUT breaches/{id}`, `POST breaches/{id}/notification`; `GET flows`.
- Il prefisso `privacy` è nel modulo «Conformità, rischi e incidenti» (`internal/api/shared/modules.go`): con quel modulo spento le rotte rispondono 404.
- Migrazione: `0064_vista_dpo.sql` (tutte le tabelle, con la sicurezza a livello di riga).
- Permessi e ruolo: `internal/platform/rbac/privacy.go`.
- Web: `web/src/pages/privacy/Privacy.tsx`, `PrivacyRegister.tsx`, `privacy-ui.tsx`; client `web/src/api/privacyApi.ts`; testi `web/src/i18n/{it,en}/governance-privacy.ts`, `shell-privacy.ts` (e `errors-privacy.ts`).

## Modello
- `privacy_treatments`: nome, finalità, base giuridica (`consent`, `contract`, `legal_obligation`, `vital_interests`, `public_task`, `legitimate_interests`) con nota, categorie di interessati e di dati, `special_categories`, `large_scale`, `profiling`, `high_risk` (giudizio del DPO), destinatari, trasferimenti extra UE con dettagli, conservazione, responsabile, stato.
- `privacy_treatment_apps`: le applicazioni del catalogo che supportano il trattamento (massimo 100).
- `privacy_dpias`: una per trattamento; descrizione, necessità, valutazione dei rischi, parere del DPO, valutazione «DPIA preliminare» collegata (`review_id`), stato `draft`, `in_review`, `approved`. `privacy_dpia_risks` e `privacy_dpia_controls` collegano elementi rischio e controllo (massimo 50 ciascuno).
- Le **violazioni non hanno una tabella**: sono incidenti letti dal modulo dei rischi. Qui stanno `privacy_incident_marks` (segno del DPO: violazione sì o no, nota, chi e quando, notifica) e `privacy_incident_treatments` (trattamenti coinvolti).
- **Permessi:** `privacy.read` (consulta) e `privacy.write` (scrive; implica la lettura). Ruolo di sistema `dpo`, con anche la lettura di rischi, incidenti e fornitori.

## Regole
- **Trattamento:** il nome è obbligatorio; la base giuridica e lo stato devono essere valori noti; persona e applicazioni devono esistere. Segnalazioni calcolate (`issues`): `no_basis`, `no_purpose`, `no_application`, `dpia_missing`.
- **Quando serve la DPIA:** categorie particolari, larga scala, profilazione, oppure `high_risk` segnato dal DPO.
- **DPIA:**
  - il contenuto si sostituisce per intero finché non è approvata; una approvata si riapre prima di modificarla;
  - `draft → in_review` chiede descrizione e valutazione dei rischi; `in_review → approved` chiede il parere del DPO; si torna indietro da `in_review` a `draft` e da `approved` a `in_review`; ogni altro passaggio è rifiutato;
  - il questionario «DPIA preliminare» delle valutazioni si collega invece di ripetersi.
- **Violazione:** solo gli incidenti che il DPO ha segnato come tali sono «violazioni» e per loro corre l'orologio delle 72 ore, contate dalla rilevazione dell'incidente. Gli incidenti collegati a un trattamento o che colpiscono un'applicazione con dati personali e che il DPO non ha ancora valutato sono «da valutare», senza orologio. «Non è una violazione» registra il segno con `personal = false`: l'incidente esce dall'elenco e la valutazione resta.
- **Stati della violazione:** `open`, `overdue`, `notified`, `notified_late`, `not_required` (serve un motivo), più `to_assess` e `none`. La notifica non può essere nel futuro; senza data vale «adesso». Registrare la notifica segna anche l'incidente come violazione.
- **Ordine dell'elenco:** prima le violazioni (in ritardo, aperte per scadenza, poi le altre), poi quelle da valutare.
- **Flussi:** per ogni trattamento, le applicazioni collegate e le dipendenze tra loro dal grafo dell'architettura, con i tipi di dato dichiarati (personali, credenziali, finanziari). Le applicazioni con dati personali e senza trattamento attivo sono segnalate a parte.
- **Registro:** le modifiche scrivono nel registro (`privacy.*`); l'esportazione CSV usa il punto e virgola.

## Prove
- Integrazione: `internal/itest/privacy_dpo_view_test.go` (trattamento, DPIA, violazioni, flussi, CSV, isolamento tra organizzazioni), `privacy_assessment_test.go` (le violazioni solo se classificate).
- Browser: `web/e2e/governance/dpo-view.spec.ts`.
