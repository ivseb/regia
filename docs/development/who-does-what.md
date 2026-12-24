# Chi fa cosa (copertura dei ruoli)

Un'organizzazione appena configurata, o configurata a metà, può avere un modulo acceso in cui nessuno, a parte
l'amministratore, può fare un'azione necessaria: creare ed eseguire i test, approvare le BIA, lanciare le revisioni
degli accessi. L'amministratore può tutto d'ufficio ([regola](../admin-ex-officio.md)), ma il lavoro non deve dipendere da
lui. Prima delle approvazioni (passo fermo «nobody», ruoli scoperti in «Chi approva») e dei ruoli sugli elementi
(ruoli mancanti sulla scheda) Regia se ne accorgeva; dei permessi d'organizzazione dei moduli no. Guida per chi
amministra: [Chi fa cosa](../who-does-what.md).

## Registro delle azioni

`internal/platform/rbac/tasks.go`: `Duties` elenca le azioni del lavoro di tutti i giorni, ognuna con il modulo
(`internal/api/shared/modules.go`; vuoto = sempre acceso), i permessi (basta uno: `release_manage` vale con `release.manage`
o con `devsecops.admin`) e il livello:

- `blocking`: senza nessuno il lavoro del modulo si ferma (test, continuità, vulnerabilità, rischi, incidenti,
  evidenze, `element.write`);
- `advised`: una funzione resta all'amministratore (budget, portafoglio, catalogo, regole DevSecOps, rilasci, audit,
  privacy, revisione degli accessi).

`TestDutiesCoverOperationalPermissions` fallisce se un permesso nuovo non è né in `Duties` né tra quelli che non sono
lavoro quotidiano (configurazione, token delle macchine, amministrazione). Nomi e spiegazioni stanno nelle traduzioni
`chifacosa.duty.<key>.name` e `.hint` (`web/src/i18n/{it,en}/whoDoesWhat.ts`).

## Chi conta

`internal/api/responsibilities/who_does_what.go`, `LoadDutyHolders`: membri attivi, non fornitori, con un ruolo d'organizzazione
(`space_id is null`) che dà il permesso, di persona o con un gruppo (`member_groups`), più i responsabili di un'area
intera (incarichi «Gestore …», `rbac.AreaPermission`). Le implicazioni valgono come al login (`rbac.Expand`). Un ruolo con
`*` non conta: è l'amministratore. Un'azione è **scoperta** (`Gap`) se il modulo è acceso e nessuno la può fare.

## Dove si vede

- `GET /api/v1/admin/who-does-what` (`tenant.admin`): tutte le azioni con i ruoli che le danno, le persone e
  `blocking_gaps`. Interfaccia: **Configurazione → Organizzazione → Chi può fare che cosa** (`web/src/pages/admin/WhoDoesWhat.tsx`), con
  «Assegna il ruolo» accanto a ogni azione (riusa `POST /admin/roles/{id}/assignments`). Voce dell'indice e di ⌘K.
- **Moduli**: accendendo un modulo, sotto compare «Chi lavorerà in …?» con le azioni del modulo senza nessuno
  (`ModuloCompiti`). Non obbliga a niente: il modulo è già acceso.
- **Inizia da qui**: il passo «Persone» è fatto solo se, oltre a esserci qualcuno, nessuna azione `blocking` dei moduli
  accesi è scoperta (`avvioState.role_gaps`); sotto il passo compare l'incoerenza `ruoli_scoperti`.
- **Da fare** dell'amministratore: la voce `coverage` («N azioni che nessuno può fare, a parte te»).
- **Code che andavano solo a chi ha il permesso proprio** (`internal/api/todo/todo_sections.go`, `todoChecks`): evidenze da validare
  (`grc.admin`) e BIA da approvare (`continuity.approve`). Se nessuno ha il permesso di suo, vanno all'amministratore
  con `fallback` = chiave dell'azione; l'interfaccia dice «Arriva a te perché nessuno può …» con il collegamento per
  assegnare il ruolo. Prima, senza nessuno con il ruolo, non le vedeva nessuno.

## Chi può farlo

`GET /api/v1/who-can?perm=…` (`element.read`): per chi si trova davanti un'azione che non può fare. Restituisce i
ruoli che danno il permesso, fino a cinque persone che lo hanno (escluso chi chiede) con quante altre, e fino a tre
amministratori che concedono il ruolo. Componente `ChiPuoFarlo` (`web/src/components/WhoCanDoIt.tsx`), usato nella
revisione degli accessi, nella continuità (scheda e BIA da approvare), nei rischi, negli incidenti e nelle
vulnerabilità. Test e rilasci avevano già la loro nota (`RoleNote`, `grantors`).

## Revisione degli accessi e conformità

`access.CanSeeCampaigns`: oltre a chi gestisce le campagne (`access.review`) e all'auditor (`audit.read`), anche
la conformità (`grc.read`, `grc.admin`) vede tutte le campagne non in bozza e le loro voci, in sola lettura: l'esito
diventa un'evidenza dei suoi controlli. Gestirle resta al «Responsabile degli accessi» (separazione tra chi gestisce
gli accessi e chi li controlla). I conti delle applicazioni restano a chi gestisce e all'auditor. L'elenco dice
`can_see_all`: chi vede solo le campagne con voci sue non legge più «Nessuna campagna».

## Altro

- `/continuity` porta a `/architecture/continuity` (non era una pagina).
- Dati di esempio (`scripts/dev-seed.sh`): ogni ruolo operativo ha almeno una persona (`test@`, `collaudo@`,
  `continuita@`, `accessi@`, `devsecops@demo.test`, oltre a quelle che c'erano).

## Prove

- `go test ./internal/platform/rbac/` (registro);
- `internal/itest/access_who_does_what_test.go` (copertura, ripiego in «Da fare», «chi può», conformità e campagne);
- `node --test web/test/i18n.test.ts`.
