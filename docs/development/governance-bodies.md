# Organi, sedute e agenda (modulo `governance`)

Il modulo `governance` gestisce gli organi collegiali (comitato investimenti, steering, CAB, comitato rischi…): membri e gruppi, presidente e segretario, quorum, sedute con ordine del giorno, decisioni che chiudono i passi di approvazione, presenze, verbale, correzioni, ratifica delle decisioni prese fuori seduta, proposte «Proponi al comitato» e agenda prenotabile. Serve a chi presiede o fa il segretario di un organo, a chi porta iniziative in seduta e a chi amministra la governance. Le rotte di base (organi, sedute, decisioni, verbale) sono già in [governance.md](governance.md); la guida di chi usa l'agenda prenotabile è [agenda-organi](../body-agenda.md). Il CAB dei change è un organo di questo modulo: vedi [change-model.md](change-model.md) e [change.md](change.md). Per il modulo della graduatoria e della scorecard, che sta in un altro pacchetto, vedi [governance.md](governance.md).

## Codice
- Pacchetto `internal/modules/governance` (`New(eng, approvals)`):
  - `bodies.go`: `Body`, `Member`, membri effettivi (diretti più gruppi), quorum, assenze con sostituto, creazione e modifica, `Kinds` (tipi di partenza);
  - `bodies_gather.go`: «Riunisci questi organi» (sposta tutto nel primo e archivia il secondo);
  - `bodies_usage.go`: «Dove interviene questo organo» (le regole di «Chi approva» che lo nominano);
  - `meetings.go`: sedute, stati, ordine del giorno, presenze, decisioni (`Decide`), verbale;
  - `minutes.go`: bozza del verbale dalle presenze e dalle decisioni;
  - `agenda.go`: ordine del giorno composto (`Compose`, `OnDecision`, `AgendaPoint`, scopi dei punti);
  - `context.go`, `open_steps.go`: cosa vede chi decide su un punto, e chi deve decidere se il passo è aperto;
  - `corrections.go`: correzione di una decisione registrata per errore, e storia degli spostamenti;
  - `ratification.go`: ratifica in seduta di ciò che l'organo ha deciso fuori seduta;
  - `proposals.go`: proposte al comitato;
  - `slots.go`, `slots_move.go`, `booking.go`: finestre prenotabili, spostamento di una serie, prenotazioni, esito promesso e consegnato;
  - `calendar.go`, `calendar_repeat.go`, `calendar_change.go`: sedute e serie dal calendario, con l'anteprima; `calendar_feed.go`, `ics.go`: indirizzo personale e formato iCalendar;
  - `notices.go`: avviso ai partecipanti di una seduta spostata, annullata o con altro luogo.
- Rotte (`internal/api/governance/routes.go`, `internal/api/governance/governance_agenda.go`, `internal/api/governance/governance_proposals.go`, `internal/api/governance/committees.go`):
  - organi: `GET|POST /api/v1/governance/bodies`, `PATCH /bodies/{id}`, `POST /bodies/{id}/merge`, `GET /bodies/{id}/usage`, `GET /bodies/{id}/to-ratify`;
  - sedute: `GET|POST /governance/meetings`, `GET|PATCH /meetings/{id}`, `POST /meetings/{id}/status`, `/items`, `DELETE /items/{element}`, `POST /items/{element}/decision`, `POST /items/{element}/correction`, `PUT /meetings/{id}/attendance`, `PUT /minutes`, `POST /minutes/approve`, `POST /meetings/{id}/compose`;
  - agenda prenotabile: `GET|POST /bodies/{id}/slots`, `GET /governance/slots`, `POST /slots/move`, `POST /meetings/{id}/slot/cancel`, `GET|POST /meetings/{id}/bookings` (e `…/{booking}/cancel`, `/promise`, `/deliver`), `GET /governance/bookings`;
  - calendario (`calendar.go`): `POST /governance/calendar`, `POST /governance/calendar/{id}/change|cancel`, `GET /governance/meetings/{id}/calendar.ics`, `GET|POST|DELETE /governance/calendar-feed` (solo la persona, mai simulata né con un token), `GET /api/v1/calendar-feeds/{file}` (senza sessione: l'indirizzo è il segreto);
  - proposte: `GET|POST /governance/requests/{ref}/proposals`, `POST /governance/proposals/{id}/add|decline|withdraw`.
- Migrazioni: `0013_scorecard_governance.sql` (base), `0045_ondata1_governo.sql`, `0180_comitati_correzioni.sql`, `0337_ratifica_fuori_seduta.sql`, `0338_punto_ratifica.sql`, `0343_agenda_prenotabile_organi.sql`, `0344_prenotazioni_sedute.sql`, `0354_ritiro_e_proposta_comitato.sql`, `0356_proposte_comitato_rls.sql`, `0414_governo_responsabilita.sql`, `0620_body_calendar.sql`.
- Web: `web/src/pages/committees/Governance.tsx` per l’elenco, `BodyForm.tsx` per i dati dell’organo, `MeetingPage.tsx` per la seduta, `ProposeCommittee.tsx`, `MeetingPack.tsx`, cartelle `web/src/pages/committees/` (il calendario in `calendar/`) e `web/src/pages/agenda/`; client `web/src/api/committeesApi.ts`, `agendaApi.ts`, `bodyCalendarApi.ts`. Rotte `/governance` e `/governance/meetings/$id`.
- Testi: `web/src/i18n/{it,en}/governance.ts`, `governance-meetings.ts`, `bodies-meetings.ts`, `bodies-calendar.ts`, `committees.ts`, `committee-proposal.ts`, `agenda.ts`, `byAdmin-agenda.ts`.

## Modello
- **Organo** (`governance_bodies`): nome, `kind` (minuscole, cifre e `_`; tipi di partenza `investment_committee`, `steering`, `architecture_board`, `cab`, `cab_emergency`, `risk_committee`, `monitoring`, `other`), presidente, segretario, `quorum` (vuoto = maggioranza dei votanti), `approval_limit_cents`, `inline_decision`, `auto_agenda`, `sample_size` (0-50), `ratify_offsession`, `bookable` con `slot_minutes` (5-240) e `outcome_days` (1-120), archiviazione.
- **Membri:** diretti (con `voting`) e gruppi; i membri effettivi sono la loro unione e il quorum li usa. L'assenza con sostituto si vede ma il sostituto non presiede né vota.
- **Seduta** (`meetings`): organo, data, luogo, link, stato, capienza (se è una finestra), presenze, punti (`meeting_items`) con decisione, verbale.
- **Stati della seduta:** pianificata → convocata → svolta → verbalizzata; annullata. Da pianificata si va a convocata, svolta o annullata; da convocata a svolta o annullata; «verbalizzata» si raggiunge solo approvando il verbale.
- **Decisioni** su un punto: `approved`, `approved_with_conditions`, `rejected`, `deferred`, `informational` (presa d'atto).
- **Scopi di un punto:** `decision`, `ratification`, `retrospective_review`, `sample`, `information`, `revocation`.
- **Correzioni** (`meeting_decision_corrections`), **proposte** al comitato, **prenotazioni** di una finestra (stati `booked`, `held`, `cancelled`) con esito promesso e consegnato.
- **Permessi:** `portfolio.admin` e il responsabile dell'area governance (`engine.RequireConfigure` con `AreaGovernance`) creano e configurano; `element.read` legge; gestiscono una seduta il presidente, il segretario e `portfolio.admin` (`CanManage`). Creare, spostare e annullare sedute spetta anche ai membri effettivi (`CanSchedule`), salvo `calendar_by = officers`.

## Regole
- **Creazione di un organo:** serve nome e presidente; il quorum va da 1 al numero dei votanti; i membri devono esistere ed essere attivi.
- **Seduta:** data e ora in RFC 3339; il collegamento deve iniziare con `https://`; l'organo non deve essere archiviato. Data e luogo non cambiano più dopo la seduta. Annullare chiede una motivazione (massimo 2000 caratteri) letta dai partecipanti; lo spostamento o l'annullamento avvisa presidente, segretario e presenze.
- **Ordine del giorno:** un elemento sta una sola volta in una seduta; non si cambia dopo che la seduta è svolta o verbalizzata. Con `auto_agenda` un passo di approvazione dell'organo iscrive l'elemento alla prossima seduta; alla convocazione i moduli aggiungono i propri punti con `Compose` (proposte di revoca dei modelli di change, change a campione o per informazione, emergenze da rivedere a posteriori).
- **Serie:** le sedute create insieme condividono `series_id`. Le date si contano nel fuso dell'organizzazione, quindi l'ora non cambia con l'ora legale; «ogni mese» è lo stesso giorno della settimana nella stessa posizione, il quinto vale come l'ultimo; al massimo 60 sedute. Un cambiamento con `scope = series` tocca tutte quelle ancora da tenere e manda un avviso solo (`series_scheduled`, `series_moved`, `series_cancelled`).
- **Indirizzo del calendario** (`calendar_feeds`): uno a persona, si conserva solo l'impronta SHA-256. Vale finché la persona è attiva e l'organizzazione non è sospesa; mostra le sedute degli organi in cui siede dagli ultimi 90 giorni in avanti, senza ordine del giorno.
- **Presenze:** solo membri dell'organo.
- **Decisione:** a seduta svolta, da presidente o segretario. Serve il quorum, tranne per la presa d'atto. Se il punto ha un passo di approvazione attivo dell'organo la decisione lo chiude (`approval.Decide`) e la richiesta avanza; senza passo attivo la decisione resta agli atti ma non sposta nulla, e il segretario lo sa prima del clic.
- **Correzione:** a seduta svolta, prima dell'approvazione del verbale, presidente o segretario cambiano una decisione sempre con motivazione. Il passo si riapre (`ReopenStep`) e si decide di nuovo.
- **Verbale:** la bozza nasce da presenze e decisioni, il segretario la corregge, il presidente la approva; approvato non si modifica più.
- **Ratifica:** con `ratify_offsession` i passi decisi fuori seduta da un membro tornano alla seduta successiva (scopo `ratifica`). Esiti `ratificata` e `non_ratificata`; la non ratifica non annulla nulla ma lascia un'attività, avvisa il richiedente e crea il fatto `ratification_denied`.
- **Proposte:** chi segue la richiesta (demand manager, PMO, amministratore) non mette un punto in agenda: propone una domanda («che cosa si chiede di decidere»), il segretario (o il presidente se manca) la aggiunge alla prossima seduta o la rifiuta; chi propone può ritirarla. Non si propone se l'organo non ha né presidente né segretario o se non c'è una seduta futura, né se esiste già una proposta aperta.
- **Agenda prenotabile:**
  - un organo prenotabile pubblica finestre (sedute con capienza 1-50), una per settimana su un giorno e un'ora fissi, da 1 a 52 settimane, durata 5-720 minuti; ripubblicare la stessa data non duplica; una finestra non può stare nel passato;
  - prenota chi può modificare l'elemento; il tipo ammesso è un progetto, una richiesta o un work package; un elemento non si prenota due volte nella stessa finestra né in due finestre dello stesso organo;
  - gli allegati scelti devono essere dell'iniziativa;
  - prenotare crea il punto con scopo `decisione` (o si aggancia a quello già iscritto); dopo la seduta non si annulla più;
  - a seduta svolta presidente o segretario promettono la data dell'esito (non prima della seduta) e poi lo consegnano; la data diventa una scadenza (sollecito il giorno prima e il giorno dopo), una milestone del progetto e un fatto per regole e cancelli (`board.outcome_due`, `board.outcome_late`).
- **Riunire organi:** il secondo organo viene svuotato (membri, gruppi, sedute, finestre con le prenotazioni) e archiviato.
- **Estensioni:** altri moduli si agganciano con `gov.Compose` e `gov.OnDecision(scopo, …)`; il progetto registra la milestone «Esito <organo>» con una funzione iniettata dal livello API.

## Prove
- Integrazione: `internal/itest/governance_meetings_test.go`, `governance_bodies_meetings_test.go`, `governance_committees_test.go`, `governance_agenda_test.go`, `governance_calendar_test.go`, `governance_substitute_test.go`, `governance_ratification_outside_meeting_test.go`, `governance_committee_proposal_test.go`, `governance_meeting_participants_notice_test.go`, `grc_incident_resolution_catalog_code_test.go`, `projects_governance_test.go`, `collab_organization_notices_test.go`.
- Browser: `web/e2e/governance/body-calendar.spec.ts`, `bodies-meetings.spec.ts`, `committees.spec.ts`, `committee-meetings.spec.ts`, `web/e2e/delivery/cab.spec.ts`, `cab-independent.spec.ts`, `web/e2e/work/agenda.spec.ts`.
