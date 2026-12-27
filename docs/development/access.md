# Accessi e persone

## Accesso unico OIDC e token API (piano, passo 15)

- **OIDC:** authorization code con PKCE S256 e nonce, configurato con le variabili `REGIA_OIDC_*` qui sopra.
  - `GET /api/v1/auth/oidc/config` dice se è attivo, con che nome e se il login con password è ancora ammesso;
  - `GET /api/v1/auth/oidc/start?next=/percorso` manda all'IdP; `GET /api/v1/auth/oidc/callback` crea la sessione (stesso cookie `regia_session` del login con password) e torna a `next`, solo se è un percorso interno;
  - in caso di errore si torna a `/?sso_error=codice` (`unknown_account`, `email_unverified`, `already_linked`, `state`, `invalid`, `unavailable`, `denied`, `failed`) e la pagina di accesso mostra il messaggio.
- **Collegamento all'account:** al primo accesso si cerca l'account con la stessa email, purché `email_verified` sia vero; poi vale la coppia issuer e sub (`account_identities`), anche se l'email cambia. Un account nuovo nasce solo se un'organizzazione lo accoglie al primo accesso: vedi [corporate-identity.md](corporate-identity.md).
- **Email non verificata:** se l'IdP non manda `email_verified` l'email non è considerata verificata e il primo collegamento è rifiutato. `REGIA_OIDC_TRUST_EMAIL=true` cambia questo default solo per IdP che verificano le email; un `email_verified: false` esplicito è sempre rifiutato.
- **Cookie del flusso:** `regia_oidc`, valido 10 minuti e firmato con HMAC; la chiave sta in `<data>/keys/oidc-state.key`, creata al primo avvio.
- **Solo SSO:** con `REGIA_OIDC_ONLY=true` il login con password risponde 403 `auth.password_disabled`, tranne per gli amministratori di piattaforma (emergenza). Il logout resta locale: non chiude la sessione sull'IdP.
- **Token API:** `Authorization: Bearer myt_…`.
  - Gestione dalla pagina `/profile` o via API, solo con una sessione: `GET/POST /api/v1/me/tokens`, `DELETE /api/v1/me/tokens/{id}`. Corpo della creazione: `{"name", "expires_in_days" (default 90, massimo 365), "scopes" (vuoto = tutti i permessi del membro)}`.
  - Il token vale nel tenant in cui è stato creato. I permessi sono quelli attuali del membro intersecati con quelli del token; con soli permessi `*.read` il token è in sola lettura.
  - Con un token non si creano altri token, non si cambia tenant e non si fa logout. Non serve il controllo dell'origine, perché il cookie non si usa.
  - Nel database c'è solo lo sha256; ogni evento di audit scritto con un token ha `api_token` nel payload.
- **Profilo:** `GET /api/v1/me/account` restituisce email, tenant attivo, metodo della sessione e identità collegate.

## Persone e accessi, MFA e webhook (piano, passo 15)

Migrazione `0022_admin.sql`; test in `internal/itest/admin_users_test.go`.

**Chiave applicativa: `<data>/keys/secrets.key`.**
- 32 byte casuali creati al primo avvio, permessi 0600. Cifra (AES-256-GCM) i segreti TOTP e dei webhook e firma i codici di recupero.
- **Va nel backup insieme al database.** Se si perde, gli account con MFA vanno reimpostati e i webhook hanno bisogno di un segreto nuovo; non si recupera altrimenti.
- Con più istanze tutte devono avere lo stesso file. Le altre chiavi della cartella (`oidc-state.key`) restano separate.

**Amministrazione** (`tenant.admin`; le modifiche solo con una sessione, non con un token API):
- Membri: `GET /api/v1/admin/members?q=`, `GET /api/v1/admin/members/{id}`, `POST /api/v1/admin/members` `{"email", "display_name", "member_type": "standard"|"requester", "mode": "invite"|"create", "role_ids", "group_ids"}`, `PATCH /api/v1/admin/members/{id}` `{"display_name"?, "member_type"?}`.
- Azioni sul membro: `POST …/members/{id}/suspend`, `…/reactivate`, `…/invitation` (nuovo link d'invito), `…/password-link`, `…/mfa-reset`.
- I link monouso tornano come `{"kind", "path", "url"?, "expires_at"}`: `path` è `/invite/<token>` o `/password/<token>`, `url` c'è con `REGIA_BASE_URL`; con SMTP configurato partono anche per email (`emailed`). Nel database c'è solo lo sha256.
- Ruoli: `GET/POST /api/v1/admin/roles` (la lettura porta anche il catalogo `permissions`), `PATCH/DELETE /api/v1/admin/roles/{id}` (solo personalizzati), `POST /api/v1/admin/roles/{id}/assignments` `{"member_id"|"group_id"}`, `DELETE /api/v1/admin/role-assignments/{id}`.
- Gruppi: `GET/POST /api/v1/admin/groups`, `PATCH/DELETE /api/v1/admin/groups/{id}` `{"name", "parent_id"}`, `POST /api/v1/admin/groups/{id}/members` `{"member_id"}`, `DELETE /api/v1/admin/groups/{id}/members/{member}`.
- Ruoli sugli oggetti: `GET/POST /api/v1/admin/stakeholder-roles` `{"key", "name"}`, `PATCH /api/v1/admin/stakeholder-roles/{id}` `{"name"}`.
- Sicurezza: `GET/PUT /api/v1/admin/security` `{"mfa_policy": "off"|"admins"|"all"}`.
- Errori con codici stabili: `admin.last_admin` (409, l'organizzazione resterebbe senza amministratori), `admin.shared_account` (409, account valido anche altrove), `admin.self`, `group.in_use`, `group.system`, `role.system`.

**Audit** (`audit.read`): `GET /api/v1/audit` accetta `action` (anche prefisso, es. `member`), `entity_type`, `entity_id`, `actor` (id del membro), `from`, `to` (AAAA-MM-GG, `to` compreso) oltre a `before` e `limit`; la risposta porta `actors` (nomi dei membri). `GET /api/v1/audit/verify` ricalcola la catena: `{"entries", "intact", "broken_seq", "last_seq", "last_hash"}`.

**MFA (TOTP)**
- Login: `POST /api/v1/auth/login` con MFA risponde `{"mfa_required": true, "mfa_setup": bool}` e il cookie `regia_mfa` (HttpOnly, 5 minuti). Poi `POST /api/v1/auth/mfa/verify` `{"code"}` (codice a 6 cifre o di recupero) crea la sessione; con `mfa_setup` prima `POST /api/v1/auth/mfa/setup` (QR) e `POST /api/v1/auth/mfa/setup/confirm` `{"code"}` (sessione e codici di recupero).
- Profilo (solo sessione): `GET /api/v1/me/mfa`, `POST /api/v1/me/mfa/setup`, `…/enable`, `…/disable`, `…/recovery-codes` (gli ultimi tre con `{"code"}`).
- Errori: 422 `auth.mfa_invalid_code`, 401 `auth.mfa_expired`, 429 `auth.rate_limited` (5 codici sbagliati in 15 minuti), 409 `auth.mfa_required_by_policy`.
- Per provare a mano: `auth.TOTPCode(segreto, time.Now())` in Go calcola il codice di un segreto base32.

**Link pubblici** (senza sessione): `GET/POST /api/v1/auth/invitations/{token}` (`…/accept` con `{"display_name", "password"}`), `GET/POST /api/v1/auth/password-reset/{token}` (`{"password"}`; chiude tutte le sessioni dell'account).

**Webhook** (`tenant.admin`)
- `GET/POST /api/v1/admin/webhooks` `{"name", "url", "events", "filter", "active"}`: la creazione restituisce il segreto `whsec_…` una volta sola. `PATCH/DELETE /api/v1/admin/webhooks/{id}`, `POST …/{id}/secret` (nuovo segreto), `POST …/{id}/ping`, `GET …/{id}/deliveries`, `POST /api/v1/admin/webhook-deliveries/{id}/redeliver`.
- Eventi: `element.created`, `element.phase_changed`, `comment.created`, `attachment.added`, `approval.decided`, `review.completed`, `governance.decision`, più `ping`.
- Payload, versione 1 (i campi nuovi si aggiungono senza cambiare versione):
  ```json
  {"version": 1, "id": "<id evento>", "type": "element.phase_changed", "occurred_at": "2026-11-24T10:00:00Z",
   "tenant": {"id": "…", "slug": "demo", "name": "Demo S.p.A."},
   "actor": {"member_id": "…", "name": "Sara Villa"},
   "element": {"id": "…", "key": "DEM-12", "type": "business_request", "type_name": "…", "title": "…",
               "phase": "Triage", "phase_category": "in_progress", "url": "https://…/e/DEM-12"},
   "data": {"from": "Inviata", "to": "Triage", "comment": null}}
  ```
  `data` per evento: creazione `{phase}`; cambio di fase `{from, to, comment}`; commento `{comment_id, text}` (o `restricted: true` per i commenti a visibilità ristretta); approvazione `{decision, comment, conditions}`; valutazione `{review, review_type, team, outcome}`.
- Intestazioni: `X-Regia-Event`, `X-Regia-Event-Id` (uguale nei reinvii: serve a non elaborare due volte), `X-Regia-Delivery`, `X-Regia-Signature: t=<unix>,v1=<hex>` con `v1 = HMAC-SHA256(segreto, "<t>.<corpo>")`. Il destinatario confronta in tempo costante e scarta `t` più vecchi di 5 minuti.
- Consegna: risposta 2xx = consegnata; altrimenti retry dopo 30 s, 1, 2, 4… minuti fino a 6 ore, 10 tentativi. I redirect non si seguono. Il worker gira ogni 5 secondi dentro `regia serve`.
- SSRF: solo `https` verso indirizzi pubblici; bloccati loopback, reti private, link-local (metadati del cloud), CGNAT, ULA, NAT64 e nomi locali, controllati sull'indirizzo a cui ci si connette dopo il DNS. `--dev` o `REGIA_WEBHOOK_ALLOW_PRIVATE=true` li consentono.

## Incarichi e perimetro per unità

Un incarico (`role_assignments`) ha un titolare (persona, gruppo o unità; con `holder_include_sub` un'unità vale anche per chi sta nelle sue sotto-unità) e un ambito: organizzazione, spazio, elemento o unità (`unit_id`, con le sotto-unità salvo `include_sub = false`).

- **Unità responsabile degli elementi.** `elements.unit_id`: quella indicata, altrimenti quella del contenitore, altrimenti il team che lavora nello spazio (trigger `inherit_element_unit`).
- **Permessi su un'unità.** `perimeter_units(persona, permesso)` dà le unità coperte. `auth.Principal.UnitPermissions` e `engine.Actor.Units` portano lo stesso perimetro nel Go: `Actor.HasOn(permesso, unità)` per le scritture, `Actor.HasSomewhere` solo davanti a letture di elementi. Amministrare e gestire gli accessi non si danno mai su un'unità (`unit_scoped_permission`).
- **Incarichi impliciti.** `unit_grant_sources(persona)` raccoglie ciò che la persona ha sulle unità e da dove le arriva: gli incarichi espliciti, quelli dati di persona a chi sostituisce per «tutto», «Responsabile d'unità» (`unit_manager`) sulle unità che guida e il ruolo d'appartenenza (`org_units.member_role_id`, di partenza «Collaboratore» per team e programmi e per la società delle organizzazioni nuove, nessuno per reparti e direzioni) su quelle di cui fa parte. Valgono anche sulle sotto-unità, tranne l'appartenenza alla società, che vale solo nella società: le divisioni le aprono un incarico esplicito o la responsabilità della società. Non si scrivono come righe.
- **Scheda della persona.** `GET /api/v1/admin/members/{id}/access` legge la stessa funzione che decide i permessi e aggiunge gli incarichi su organizzazione e spazi: dove valgono, da dove arrivano, fino a quando. Quelli scaduti, futuri o revocati restano leggibili ma non danno permessi. Un ruolo che vale solo su un'unità non si assegna a tutta l'organizzazione, neppure con l'invito.
- **Anteprima dell'incarico.** Conta una volta sola gli oggetti che entrano nel perimetro di almeno un titolare. È una stima per unità: eccezioni sulla singola scheda e riservatezza le ricontrolla il server.
- **Visibilità dell'unità** (`org_units.visibility`, unità per unità: aprire un reparto non apre i suoi team). `restricted`: solo il perimetro e chi è coinvolto; `summary`: anche la sintesi pubblicata; `open`: tutti gli interni leggono (`member_internal`), mai fornitori ed esterni. Si cambia, con il ruolo d'appartenenza, dal modulo dell'unità.
- **Lettura.** Chi legge solo per unità vede gli elementi del suo perimetro, delle unità con visibilità `open` e quelli in cui è coinvolto. Lo garantiscono tre punti: la policy `unit_perimeter` su `elements`, il filtro esplicito della ricerca (`visibleWhere`) e `CanRead` (`readByUnit`). Chi legge per incarichi d'organizzazione non è ristretto qui.
- **Scrittura.** `canWrite` e i diritti sugli spazi dei team (`Rights`) accettano `element.write` sull'unità dell'elemento o del team. Le scritture proprie dei moduli (report, governance, finanza…) restano legate agli incarichi d'organizzazione.
- **Interfaccia.** `/me` riporta in `unit_permissions` i permessi dati solo su unità; il web li unisce ai permessi per mostrare sezioni e azioni (`withUnitPermissions`), e decide sempre il server.
- **Assegnare e revocare** (`internal/modules/assignments`, `/api/v1/org/units/{id}/assignments`, `/api/v1/assignments/{id}/revoke`, `/api/v1/members/{id}/assignments`; sezione «Incarichi» della scheda dell'unità). Chi amministra assegna ogni ruolo che vale su un'unità; il responsabile di un'unità solo i ruoli con `roles.delegable` (di partenza Editor, Lettore e i compiti dell'unità), nel suo sottoalbero, mai a sé stesso. Il motivo è obbligatorio e va nel registro (`assignment.create`, `assignment.revoke`); l'origine dice chi l'ha dato (`manual`, `manager`). I ruoli con poteri d'amministrazione o di gestione degli accessi non si danno su un'unità. La revoca chiude l'incarico adesso e lo lascia nella storia.
- **Fornitori.** Un fornitore è un'unità di tipo `supplier`; le sue persone (tipo d'accesso `supplier`) ne sono membri e appartengono solo a lei (trigger `unit_members_external`). L'affidamento di un'applicazione è un incarico del ruolo «Fornitore» (`supplier`, senza permessi) sull'applicazione, con titolare l'unità e scadenza: `perimeter_apps` ne ricava il perimetro del portale, `app_suppliers` chi ha oggi un'applicazione. La revoca chiude l'incarico e tiene chi e perché (`revoked_at`, `revoked_by`, `revoke_reason`).
- **Tetto degli esterni.** Chi non è interno (`member_internal`) non riceve incarichi su unità: l'assegnazione è rifiutata e `unit_grants` non ne conta nessuno, anche se una riga arrivasse lo stesso.
- **Perimetro in testata.** Il selettore «Perimetro» sceglie un programma o un'unità (`X-Regia-Scope`, `scope_context`): per un'unità gli elenchi mostrano il lavoro della sua parte di albero (`unit_focus`). Restringe soltanto, non dà permessi; le schede aperte dall'indirizzo restano leggibili.
- **Condivisione di una parte.** Un elemento ha un'unità responsabile (`elements.unit_id`, ereditata dal contenitore) e si può condividere con altre unità (`element_shares`): «vede» o «collabora». Vale per chi ha il permesso sull'unità condivisa o su una sua sotto-unità (`unit_reach`, `Principal.UnitReach`) e per ciò che l'elemento contiene (`elements.shared_read`, `shared_write`, ricalcolati dai trigger). Decide chi scrive per l'organizzazione o per l'unità responsabile; cambiare l'unità responsabile chiede il permesso su entrambe e porta con sé i figli che la ereditavano. API: `GET /api/v1/elements/{id}/sharing`, `PUT|DELETE /api/v1/elements/{id}/shares/{unit}` `{"level", "reason"}`, `PUT /api/v1/elements/{id}/unit` `{"unit_id", "reason"}`; registro `element.share`, `element.unshare`, `element.unit`. Dentro una richiesta o un'iniziativa riservata la condivisione apre la parte condivisa e ciò che contiene a chi legge nell'unità (`conf_shared_ok`), mai la radice riservata né le parti accanto.
- **Scritture dei moduli.** Chi agisce su un elemento preciso passa da `engine.WritesOn` (o `WritesElement` con il solo id): `element.write` sull'organizzazione, sull'unità responsabile o una sopra, o su un'unità con cui è condiviso in collaborazione. Lo usano lavoro dei team (board, sprint, ore, eliminazioni), richieste, revisioni, analisi d'impatto, pianificazione, stato di progetto e programma. Restano d'organizzazione i moduli GRC e la creazione di progetti e programmi.
- **Incarichi impliciti.** Chi ha aperto un elemento, chi ne è assegnatario e chi è designato in un passo di firma ancora aperto (`signer_elements`) lo vedono anche fuori dal perimetro: scheda, elenchi e RLS dicono la stessa cosa.
- **Calcolo dei permessi.** Uno solo, `auth.PermissionsOf`: login, token OAuth, controllo «nessuno dà diritti che non ha» e doppia firma. `tenant.admin` vale `*` (anche in `space_access` e `org_holds`); la delega limitata passa dai responsabili delle unità.
- **Passaggio di consegne.** Oltre a ruoli sugli elementi, responsabili di unità, team e spazi, passano gli incarichi sulle unità dati di persona; quelli vecchi restano revocati con il motivo.
- **Collegamenti nascosti.** Un collegamento verso un oggetto che la persona non vede non si mostra, ma la scheda dice quanti sono (`Links.hidden`), senza chiave né titolo.
- **Token delle pipeline.** Con `devsecops.write` su alcune unità un token scrive rilasci, analisi e commit solo per i servizi delle applicazioni di quelle unità (`servicePermitted`); gli inventari interi chiedono il permesso sull'organizzazione. Un permesso di scrittura su un'unità basta perché il token non sia di sola lettura.
- **Prove:** `TestUnitAssignmentCoversItsSubtreeOnly`, `TestUnitManagerAssignsDelegableRoles`, `TestImplicitUnitRoles`, `TestUnitFocusNarrowsLists`, `TestElementSharedWithUnit`, `TestImplicitAssigneeAndSigner`, `TestHandoverMovesUnitAssignments`, `TestTenantAdminHoldsEverything`, `TestTenantAdminRoleIsFullAdmin`, `TestExternalsCappedOnUnits`, `TestProvidersScope`, `TestAssignmentScopeAndUnitHolder`, `TestProgramIsUnitUnderLinkedUnit`, `TestShareInsideConfidential`, `TestHiddenLinkedObject`, `TestPipelineTokenOnItsApplications`; dal browser `e2e/access/unit-assignments.spec.ts`, `e2e/programs/scope.spec.ts`, `e2e/governance/suppliers.spec.ts`.

## Riorganizzazioni e storia degli accessi

- **Bozza con data** (`internal/modules/reorg`, `org_reorgs`, `org_reorg_moves`; Organizzazione → Struttura → Riorganizzazioni). Una riorganizzazione raccoglie spostamenti e chiusure di unità con una data di efficacia. L'anteprima applica le mosse dentro un savepoint e confronta il perimetro di lettura e scrittura prima e dopo: chi guadagna, chi perde, quanti oggetti e firme aperte stanno nelle unità toccate. Programmata, la applica il giro periodico (`reorg.RunDue`, ogni 15 minuti) nel giorno indicato; con la data di oggi subito. Un ciclo o un'unità chiusa con figli attivi è rifiutata (`validation.reorg.cycle`, `validation.reorg.close_children`). Registro: `org.reorg.*`, `org.unit.move`, `org.unit.archive`. Solo `tenant.admin`.
- **Storia.** I trigger `org_unit_changed` ed `element_unit_changed` tengono gli stati passati di albero e unità responsabile (`org_unit_history`, `element_unit_history`); `org_units_at`, `unit_chain_at`, `unit_subtree_at` e `unit_readers_at` ricostruiscono una data. `GET /api/v1/elements/{id}/viewers-at?at=AAAA-MM-GG` (chi amministra o ha `access.review`) dice chi poteva vedere l'oggetto quel giorno e perché: ruolo d'organizzazione, incarico sull'oggetto, unità (incarico, responsabile, appartenenza), condivisione. Gruppi e incarichi revocati si leggono come sono oggi.
- **Prove:** `TestReorgDraftPreviewApply`, `TestWhoCouldSeeAtDate`.

## Firmatari, separazione dei compiti, emergenza e revisori

- **Chi firma** un passo di ruolo si cerca risalendo: oggetto, unità responsabile, unità sopra (solo incarichi con le sotto-unità), organizzazione. Il livello trovato si fotografa all'apertura del passo; chi amministra l'iter lo ricalcola con motivo (`POST /api/v1/approvals/steps/{id}/recompute-signers`).
- **Separazione statica.** Coppie di ruoli incompatibili (`role_incompatibilities`) e modo avviso o blocco (`separation_settings`, di partenza avviso). In avviso l'incarico nasce con `warnings`; in blocco 422 `validation.separation.blocked`, che chi amministra passa con `X-Regia-Reason` e traccia nel registro. Anteprima: `POST /api/v1/org/units/{id}/assignments/preview`.
- **Quorum.** I membri sospesi non contano tra i votanti; presidente e segretario ricevono un avviso quando il quorum non è più raggiungibile.
- **Revisione per responsabile.** La campagna di revisione può includere gli incarichi su unità e oggetti: li rivede il responsabile dell'unità (o del primo antenato che ne ha uno), mai il titolare stesso. Restano fuori gli incarichi dall'IdP, dalle sue regole, d'emergenza e di sistema.
- **Accesso d'emergenza** (spento di serie, `internal/modules/emergency`). Chi ha un ruolo segnato `emergency` lo attiva per 1–4 ore su un'unità o un oggetto, con motivo: nasce un incarico con origine `emergency` e scadenza, avvisati responsabile e amministratori, e resta da riesaminare finché qualcuno non lo chiude.
- **Revisore esterno.** Il ruolo di sistema `external_reviewer` (sola lettura, niente firme) è l'unica eccezione al tetto degli esterni: si dà sull'organizzazione, sempre con scadenza entro 90 giorni.
- **Identità aziendale.** Unità principale dal reparto dell'IdP, regole gruppo → ruolo con anteprima, coda «da collocare» e conferma degli incarichi dopo uno spostamento: vedi `corporate-identity.md`.
- **Prove:** `TestSignerClimbsTheTree`, `TestStaticSeparation`, `TestBodyQuorumSuspended`, `TestAccessReviewByUnitManager`, `TestEmergencyAccess`, `TestExternalReviewer`, `TestIdPRulePrimaryUnit`, `TestIdPMoveConfirms`, `TestIdPUnplacedQueue`.

## Permessi dei gruppi, organi con gruppi e diagrammi C4
- **Gruppi piatti.** Un gruppo è un elenco di persone, da IdP o manuale: un ruolo dato a un gruppo vale per i suoi membri, senza gruppi padre né eredità.
- **Spiegazione dei permessi:** `GET /api/v1/admin/members/{id}/access` (catena gruppo → ruolo → permesso); in Persone e accessi, per ogni membro, «Accessi e incarichi».
- **Organi di governance con gruppi:** `governance_body_groups`; `BodyInput.groups` (assente = invariati). I membri effettivi si calcolano a ogni lettura, alla creazione della seduta e alla convocazione (le presenze si riallineano; chi è già segnato presente resta). Il quorum conta i votanti effettivi.
- **Diagrammi C4** (`internal/modules/architecture/c4.go`): `POST /api/v1/architecture/diagrams/c4 {root_id, level}` con level `context` | `container` (applicazione) | `component` (asset logico: i moduli sono le applicazioni che lo compongono). Si salva solo la specifica (`layout.c4`: attori, nodi nascosti) e le posizioni (`layout.pos`); riquadri e frecce si calcolano dal grafo a ogni apertura. Container: servizi DevSecOps (`services`), tecnologie di categoria database, asset di cui fa parte. Frontend: `web/src/pages/ea/c4.tsx` (disposizione a strati, legenda, export SVG e PNG); pulsanti nella scheda Architettura dell'elemento.

## Moduli accendibili per tenant e menu del revisore (migrazione 0047)
- **Dati.** `tenant_modules (tenant_id, module, enabled, updated_by, updated_at)` con RLS. Nessuna riga = modulo acceso: i tenant esistenti e quelli nuovi partono con tutto acceso, senza riempimento.
- **Moduli** (`internal/api/shared/modules.go`, `web/src/modules.ts`, stesse chiavi): `demand` (richieste, valutazioni, graduatoria, roadmap, cruscotto, governance, finanza, portale), `work` (board, backlog, team e capacità), `timesheet` (ore, settimane, report; spento anche quando lo è `work`), `knowledge`, `devsecops`, `grc` (conformità, rischi, fornitori ICT, incidenti), `architecture`. Ogni modulo elenca i prefissi di `/api/v1/` che gli appartengono; per aggiungerne uno basta una voce in `ModuleDefs` e la corrispondente in `MODULE_PATHS` (frontend).
- **Spegnere un modulo** nasconde menu, ⌘K e pagine (pagina «Modulo spento» sull'indirizzo diretto) e fa rispondere **404** `module.disabled` alle sue API (anche ai token delle pipeline); i dati non si toccano. Il middleware `withModules` sta dopo `withPrincipal`; la lettura ha una cache di 10 s per tenant, azzerata alla scrittura. Eccezione: `GET /api/v1/architecture/applications` e `/assets` (catalogo condiviso con gli impatti) restano leggibili. Le richieste e i requisiti non hanno un modulo proprio.
- **API.** `GET /api/v1/tenant/modules` (tutti i membri) e `PUT /api/v1/tenant/modules {"modules": {"knowledge": false}}` (`tenant.admin`, audit `tenant.modules.update`; chiave sconosciuta = 422). `GET /api/v1/me` porta `active_tenant.modules` (chiave → acceso) e `active_tenant.menu_profile`.
- **Profilo del revisore.** `menu_profile = "auditor"` per chi ha il ruolo `auditor` (diretto o da gruppo, o `member_type` auditor) e nessun permesso di scrittura: il menu e ⌘K si riducono a governance, conformità, rischi e incidenti, DevSecOps, architettura, documenti, elenchi e registro di audit (`AUDITOR_PATHS` in `web/src/modules.ts`). È solo una vista del menu: i permessi restano quelli del ruolo.
- **Interfaccia.** Configurazione → Moduli (`/settings/modules`). Il menu si costruisce in `web/src/nav.ts` (permessi, moduli, profilo); ⌘K usa le stesse regole e non cerca nei tipi dei moduli spenti.
- **Test.** `internal/itest/configuration_modules_test.go`, `internal/api/shared/modules_test.go`, `web/e2e/interface/modules-and-search.spec.ts`.
