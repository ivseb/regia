# Change di esercizio

Il change è l'autorizzazione a portare un intervento in produzione. È un elemento di tipo `change` con un suo processo, agganciato all'anagrafica dei rilasci del DevSecOps, e il gate di rilascio legge la sua autorizzazione. Serve a chi pianifica i rilasci (release manager), a chi autorizza (responsabile, CAB) e a chi osserva l'esito dopo il rilascio. Guide per chi usa: [change](../change.md), [calendario](../change-calendar.md), [modelli standard](../change-models.md); i modelli standard e la revoca sono in [change-model.md](change-model.md), le sedute del CAB in [governance-bodies.md](governance-bodies.md).

## Codice
- Pacchetto `internal/modules/change`:
  - `change.go`: costanti (tipo, spazio, fasi, ruoli, chiavi dei campi), `Register`, fatti per condizioni e cancelli;
  - `create.go`: `Create` (registra un change) e `View` (la scheda);
  - `authorization.go`: reazione ai passaggi di fase; segna o toglie l'autorizzazione sull'anagrafica e ne calcola la «via»;
  - `registry.go`: reazioni agli eventi dell'anagrafica (change nuovo, rilascio in produzione), creazione dell'elemento, azione di processo `change_register`;
  - `from_plan.go`: change nato da un rilascio pianificato;
  - `plan.go`: `SetPlan`, finestra e strategia di rollback dalla scheda;
  - `management.go`: `SetApplications`, applicazioni toccate;
  - `checks.go`: verifiche dopo il rilascio e impostazioni (elenco di partenza);
  - `scope.go`: perimetro dell'autorizzazione (`Scope`) e `Review`;
  - `models_check.go`: `ConnectModels` e fatti legati ai modelli standard;
  - `provision.go` e `starter/*.json`: preparazione del modulo in un'organizzazione (processo `change_standard`, campi).
- Rotte in `internal/api/change/change.go` (`/api/v1/changes`):
  - `POST /changes` registra; `GET /changes/{ref}` scheda;
  - `GET|PUT /changes/{ref}/verifications`;
  - `PUT /changes/{ref}/plan` e `PUT /changes/{ref}/applications`;
  - `POST /changes/{ref}/review` riesame del perimetro;
  - `GET|PUT /changes/settings` elenco di partenza delle verifiche.
- Calendario in `internal/api/devsecops/change_calendar.go`: `GET /changes/calendar?from&to` e `/change-blackouts` (elenco, crea, modifica, elimina). La costruzione sta in `devsecops.ChangeCalendar`.
- Il resto (fasi, campi, ruoli, commenti, approvazioni) passa dalle rotte generiche degli elementi.
- Migrazioni: `0320_change_autorizzato.sql` (autorizzazione sull'anagrafica `changes`), `0321_change_verifiche.sql`, `0322_change_impostazioni.sql`, `0327_change_blackouts.sql`, `0438_perimetro_change.sql` (perimetro), più `0324`/`0326` per i modelli. L'anagrafica `changes` nasce in `0024_devsecops.sql`.
- Web: `web/src/pages/change/` (`ChangeSection`, `NuovoChange`, `FinestraEPiano`, `ElencoVerifiche`, `ApplicazioniDelChange`, `PianificaDalChange`, `ScopePanel`, `ChangeRegister`), `web/src/pages/change/ChangeCalendar.tsx`, `ChangeCertification.tsx`; client `web/src/api/changeApi.ts` e `changeCalendarApi.ts`.
- Testi: `web/src/i18n/{it,en}/change-*.ts`, `calendar-change.ts`, `gate-change.ts`.

## Modello
- **Elemento:** tipo `change` (modulo `devsecops`, tipo di sistema) nello spazio `CHG`. Si crea al primo uso (`ensureReady`) o con `Provision`.
- **Anagrafica:** ogni elemento ha una riga in `changes` (colonna `element_id`). La riga è ciò che pipeline e gate di rilascio vedono: numero (anche esterno), alias, autorizzazione (`authorized_at`, `authorized_by`, `authorized_via`, `authorization_ref`) e perimetro (`scope_revision`, `scope_review`).
- **Perimetro:** `change_scope_revisions` conserva a ogni invio in autorizzazione un'istantanea delle applicazioni, dei servizi, delle versioni e degli ambienti toccati (solo id, la visibilità si ricalcola alla lettura). `change_scope_bindings` tiene, per ogni revisione, le coppie applicazione e servizio con la versione fissata.
- **Verifiche dopo il rilascio:** `change_verifications` (voce, esito, nota, chi, quando). L'elenco di partenza sta in `change_settings.verification_template`.
- **Blocchi:** `change_blackouts`, periodi in cui non si rilascia, validi per tutta l'organizzazione.
- **Campi** (chiavi stabili, usate da altri moduli): `classe_change` (Standard, Normale, Emergenza), `impatto_change`, `esposizione_change`, `rischio_change`, `modello_standard`, `finestra_inizio`, `finestra_fine`, `istruzioni_deploy`, `strategia_rollback`, `file_configurazione`, `giorni_osservazione` (3 se manca), `esito_change`.
- **Ruoli sull'elemento:** `change_manager`, `application_owner`, `operations_owner`. Relazione `change_concerns` (change → applicazione, «riguarda»).
- **Processo di partenza** (`change_standard`): Registrato → In autorizzazione → Autorizzato → In attuazione → In osservazione → Consegnato all'esercizio → Chiuso. Fuori percorso: Respinto, Annullato, Rollback eseguito. Cancelli: classe, finestra e rollback indicati prima di chiedere l'autorizzazione; modello standard valido per «Autorizza con il modello standard»; verifiche complete per «Consegna all'esercizio».
- **Politica di approvazione** «Autorizzazione del change», con `stage` = «In autorizzazione», creata di partenza e modificabile da «Chi approva».
- **Permessi:** `element.write` o `release.manage` per creare; `element.read` per leggere; `tenant.admin` per le impostazioni; il calendario chiede `element.read` e mostra «pianifica» a chi gestisce i rilasci (`devsecops.CanManageReleases`).

## Regole
- **Creazione** (`Create`): serve titolo; le applicazioni devono esistere ed essere di tipo `application`; le date sono RFC 3339 e la fine viene dopo l'inizio. Chi crea diventa change manager e il responsabile dell'applicazione si copia da lì.
- **Fatti** per condizioni e cancelli: `authorized`, `via_authorization`, `standard_model_valid` (e il perché), `open_verifications`, `failed_verifications`, `in_production`, `observation_end`, `observation_ended`. «In produzione» è un deploy riuscito in un ambiente di produzione collegato al change.
- **Autorizzazione:**
  - se manca il comitato ristretto (`cab_emergency`), un'emergenza la decide il `cab`; senza nemmeno quello, il responsabile dell'applicazione. Vale per ogni politica che cita il comitato ristretto per tipo, e «Chi approva» mostra il nome di chi decide davvero (`approval.RegisterBodyStandIns`);
  - entrare in «Autorizzato» segna l'anagrafica con la via: `standard` (passaggio senza approvazione), `responsabile`, `cab` o `cab_ristretto` (decide l'organo di tipo `cab`, oppure `cab_emergency`/`cab_emergenza`). Il riferimento è il modello, la richiesta o la seduta;
  - se l'amministratore scavalca il controllo di un modello non valido la via diventa `responsabile`;
  - «Respinto» e «Annullato» tolgono l'autorizzazione; nessuna API permette di scriverla a mano.
- **Perimetro:** ogni ingresso in «In autorizzazione» apre una revisione e azzera l'autorizzazione. Se il perimetro cambia mentre si decide, o dopo, `change_scope_expire` (nel database) segna `scope_review` e toglie l'autorizzazione. Con `scope_review` valorizzato ogni firma è rifiutata (`guardScope`) e il rilascio non porta il change in attuazione. `Review` riapre la preparazione con una motivazione di massimo 500 caratteri: ritira la richiesta o riporta a «Registrato»; solo chi ne ha i poteri, oppure l'amministratore che conferma («amministratore»). Serve `revision` e `stamp` aggiornati.
- **Finestra e piano** si scrivono dalla scheda solo in «Registrato», da chi gestisce i rilasci, da chi ha un ruolo del change o da chi scrive gli elementi. `View.CanEditPlan` e `PlanBlocked` («phase» o «role») dicono perché no, `PlanWho` a chi spetta.
- **Applicazioni toccate:** si aggiungono e tolgono finché il change non è chiuso (`SetApplications`).
- **Rilascio in produzione** (`onInProduction`): Autorizzato → In attuazione → In osservazione, come azione di sistema. Un change ancora «Registrato», senza autorizzazione in Regia, si chiude con la motivazione che è passato da un'altra via.
- **Verifiche:** nascono una volta sola all'ingresso in «In osservazione», dall'elenco dell'organizzazione (massimo 30 voci, 300 caratteri l'una; se manca c'è un elenco di quattro voci). Esiti: `da_fare`, `ok`, `ko`, `non_applicabile`. Le registra chi scrive gli elementi o ha un ruolo del change.
- **Rollback eseguito** scrive l'esito del change (`esito_change`).
- **Anagrafica verso elementi:** un change nato da un rilascio, un deploy o un piano (eventi `devsecops.EventChange`, `EventChangePlanned`) riceve il suo elemento; la prima volta lo ricevono anche quelli esistenti (un change già in produzione nasce «Chiuso»). Chi pianifica diventa change manager se non ce n'è uno. Un guasto in queste reazioni non ferma il rilascio: si registra e si riprova.

## Prove
- Integrazione (`internal/itest`): `change_test.go`, `change_authorized_test.go`, `change_scope_test.go`, `change_window_test.go`, `change_manageable_test.go`, `change_release_manager_test.go`, `change_calendar_test.go`, `change_templates_test.go`, `change_templates_real_test.go`, `change_cab_independent_test.go`, `devsecops_link_change_test.go`.
- Browser (`web/e2e/delivery`): `change.spec.ts`, `change-calendar.spec.ts`, `cab.spec.ts`, `cab-independent.spec.ts`, `planned-releases.spec.ts`.
