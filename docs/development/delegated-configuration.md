# Configurazione delegata

Le configurazioni devono poter passare ai responsabili d'area (sicurezza, architetture, PMO, legale…), che non sono tecnici. Questa pagina raccoglie le prime tre ondate; la quarta riguarda l'approvazione a quattro occhi, il ripristino delle versioni e il registro per area.

## «Correggi la fase» (R1)

**Motore** (`internal/engine/lifecycle/fix.go`). `PhaseCorrectionOf` dice se l'elemento si può correggere: chi guarda ha `process.admin` o `tenant.admin`, la richiesta ha un processo ed è in una fase finale (`done`, `cancelled`) o fuori percorso. Le fasi di arrivo sono quelle già attraversate, lette dalla storia (`activities` di tipo `state`, nome nuovo e vecchio), che esistono nella versione dell'elemento e non sono finali, nell'ordine del processo. Restituisce anche le approvazioni in attesa e il nome del richiedente, per l'anteprima.

`CorrectPhase` controlla motivazione e fase di arrivo, scrive lo stato con `writeState` (la stessa scrittura di `Transition`, che azzera `resolved_at` uscendo da una fase finale), chiude le `approval_requests` in attesa (`cancelled`), scrive la storia (`state` con `corrected: true` e la motivazione), l'audit `element.correct_phase` e l'avviso `phase` a chi segue la richiesta (richiedente compreso). Non esegue le regole di uscita e di ingresso né le reazioni dei moduli (`AfterTransition`), e non tocca il processo.

**API**: `POST /api/v1/elements/{ref}/correct-phase` con `{to, reason}`; il percorso (`GET /api/v1/elements/{ref}/path`) restituisce `phase_correction` (null se non serve o se chi guarda non amministra i processi). Errori: `validation.element.correct_phase_not_needed`, `validation.element.correct_phase_target`, `reason` obbligatoria.

**Interfaccia**: `web/src/pages/demand/FixRequestStage.tsx` nel pannello Percorso, accanto a «Riprendi» (`RequestPathVersions.tsx`); testi in `path-fix-stage.ts`, etichetta dell'audit in `settings-fix-stage-audit.ts`, riga della storia `work.elementsections.h.stateCorrected`.

**Test**: `internal/itest/engine_stage_correction_test.go`, `web/e2e/projects/stage-correction.spec.ts`.

## Pubblicazione che sposta le richieste toccate (R2)

`DefaultTransitionRule(prev, next)` (`internal/engine/process/versions.go`) mette in «auto», oltre alle fasi iniziali, le fasi presenti in entrambe le versioni di cui la bozza cambia i passaggi in uscita (`ChangedExits`). Conta ciò che decide chi esce, a quali condizioni e dove arriva (destinazione, ruoli, passaggio di sistema, `when`, controlli con condizione e controllo del codice, requisiti, approvazione, commento obbligatorio); non contano etichette e nomi. Il confronto non dipende dall'ordine. L'anteprima di pubblicazione restituisce `exits_changed`; il controllo dal vivo della bozza (`POST /api/v1/processes/{ref}/check`) restituisce `moving` (`MovesOnPublish`), che l'editor mostra sotto «+ Nuovo passaggio da questa fase». Senza regola esplicita la pubblicazione continua a non spostare nulla: la regola la manda l'interfaccia, presa dall'anteprima.

**Test**: `TestVersioniUnit`, `internal/itest/engine_publish_exits_test.go`, `web/e2e/governance/move-exits.spec.ts`.

## «Coinvolgi un team» (R6)

Vedi [Coinvolgi un team](involve-team.md): ora basta `process.admin`; un team nuovo richiede anche `architecture.write` o `tenant.admin`.

## Impostazioni: «Cosa vuoi fare?» e sola lettura (R3)

`web/src/configHub/questions.ts`: le domande frequenti, ognuna con destinazione e permessi (si mostra solo a chi può farla e se il modulo è acceso). `web/src/configHub/configIndex.ts`: `Def.keywords` (chiave i18n `casa.indice.e.<id>.k`, sinonimi cercati da `searchEntries`) e `Def.editPerms` (permessi che l'API controlla per scrivere: chi vede la voce senza averli la trova marcata «sola lettura», nel suo obiettivo). Testi in `casa-what-to-do.ts`; test `web/test/index.test.ts` e `web/e2e/settings/settings-what-to-do.spec.ts`.

## Seconda ondata: chi approva, sostituti, passi fermi

Base comune: `internal/engine/approval/admin.go` (`AdminPerm`, `CanAdminister`) dice chi amministra un iter, per la politica e per le richieste aperte con quella politica.

- [Chi approva](who-approves.md): una vista unica per gli iter di approvazione, modificabili da chi amministra l'area, con versioni (`approval_policy_versions`, migrazione 0163), anteprima «Cosa cambia» e approvazioni aperte che restano con le regole di prima (`approval_requests.policy_version`).
- [Sostituti per assenza](substitutes.md): `delegations` scritta dal Profilo e dalla scheda della persona (migrazione 0164), controlli di sovrapposizioni, catene e cicli, avviso al sostituto, «come sostituto di» nella casella.
- [Riassegnare un passo fermo](reassign-step.md): `POST /api/v1/approvals/steps/{id}/reassign` (migrazione 0165), motivazione obbligatoria, storia e audit.

Guida per chi usa Regia: [Approvazioni](../approvals.md).

## Linguaggio (R5)

Nei testi di configurazione il gate di processo è «controllo» (il gate di rilascio DevSecOps resta «gate»), l'override è «deroga», la migrazione è «sposta le richieste alla versione nuova»; i JSON stanno sotto «Opzioni avanzate», chiuso. I termini sono in `web/src/i18n/GLOSSARIO.md`.

## Terza ondata: responsabili, permessi separati, riservatezza

- [Responsabili della configurazione](config-owners.md): `role_assignments` con i ruoli «Gestore …» (migrazione 0568) per area o per oggetto, con titolare gruppo o persona; `engine.CanConfigure(ctx, tx, actor, area, kind, key)` è l'unico punto che decide (amministratore, permesso globale dell'area, incarico d'area, incarico sull'oggetto, responsabile del team valutatore). Gli incarichi sull'area intera dei requisiti e di DevSecOps valgono il permesso dell'area (`internal/platform/auth/config_owners.go`).
- Permessi separati: `requirements.admin` (`rbac/requirements.go`) e `devsecops.admin` (`rbac/devsecops.go`), con la sola implicazione `process.admin ⇒ requirements.admin` in `rbac.Implied`. Chi gestisce il catalogo con `architecture.write` riceve la configurazione DevSecOps solo su delega esplicita. Le implicazioni sono applicate da `rbac.Expand` nel calcolo dei permessi del membro (`loadTenant`, `memberPermissions`) e dei token. `approval.AdminPerm` passa `@exception` a `requirements.admin` e `@vuln_exception`/`@gate_override` a `devsecops.admin`. L'import di un pacchetto dei requisiti salta le modifiche ai processi se manca `process.admin`. Test: `internal/itest/access_separate_permissions_test.go`, `TestImplicazioni` e `TestDescrizioniComincianoConVerbo` in `rbac`.
- [Riservatezza della richiesta](confidentiality.md): `elements.confidential_root_id` e `element_visibility` (migrazione 0167), `app.viewer` impostato da `db.InTenant`, filtro in `CanRead`, nel piano delle query e nelle query dei moduli (`engine.ConfOK`). Le radici annidate (un figlio marcato a sé) tengono il loro elenco: la propagazione si ferma lì.

## Quarta ondata: quattro occhi, azioni pronte, ritorno alle versioni, registro, calendario, avvisi

- [Quattro occhi](four-eyes.md): `config_proposals` e `config_sensitive_settings` (migrazione 0168), registro `engine.FourEyes` con `Register`/`SubmitOrApply`; le rotte di salvataggio sensibili rispondono 202 con la proposta; «Da fare», avvisi `config_change`, pagina `/settings/proposals`. Il motore delle approvazioni non è stato riusato: gli approvatori qui sono dinamici (chi supera `CanConfigure` sull'oggetto, tranne chi propone).
- [Azioni pronte](ready-actions.md): procedure brevi sul modello di «Coinvolgi un team», con anteprima eseguita e annullata, permesso dell'oggetto e quattro occhi per gli oggetti sensibili.
- [Torna a questa versione](restore-version.md): «Riporta la vN in bozza» per i processi, «Torna a questa versione» per «Chi approva», «Ripristina questi valori» dal registro per le impostazioni non versionate.
- [Registro leggibile](config-log.md): etichette per ogni azione (controllate da `TestOgniAzioneHaLEtichetta`), aree (`audit.AreaOf`, indice nella migrazione 0169), `GET /api/v1/config-audit` e il riquadro «Ultime modifiche qui».
- [Calendario aziendale](company-calendar.md): calendari per sede, team e persona (migrazione 0170), area `organization` in `config_assignments`.
- [Avvisi dell'organizzazione](org-notices.md): `org_notification_rules` (migrazione 0171), tipo `org` obbligatorio in app.
