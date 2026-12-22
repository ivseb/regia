# Responsabili della configurazione

Terza ondata della [configurazione delegata](delegated-configuration.md). Una persona o un gruppo può configurare un'area o un singolo oggetto senza essere amministratore e senza un permesso d'area. Guida per chi usa: [Responsabili della configurazione](../config-owners.md).

## Principi

- I permessi d'area restano. `process.admin`, `requirements.admin`, `devsecops.admin`, `portfolio.admin` e `tenant.admin` valgono su tutto, come prima. Un incarico **aggiunge** poteri.
- Non c'è un ruolo per ogni combinazione area × azione, e nessun referente riceve `process.admin`.
- La RLS resta l'isolamento tra organizzazioni. Le deleghe sono incarichi (`role_assignments`, con `tenant_isolation` come le altre tabelle), non una politica di riga.
- I permessi esistenti non si rinominano né si tolgono.

## Dati: incarichi con un ruolo «Gestore …» (migrazione 0568)

Non c'è una tabella a parte: un responsabile è un incarico di `role_assignments`, come gli altri, con titolare persona, gruppo **o** unità, date, origine, motivo e revoca. Il ruolo dice l'area (`roles.config_area`):

- **ruolo d'area** (`config_<area>`, ambito organizzazione): «Gestore processi», «Gestore requisiti»… Per requisiti, DevSecOps, conformità, rischi e continuità porta anche il permesso di modulo (`requirements.admin`, `devsecops.admin`, `grc.admin`, `risk.admin`, `continuity.admin`), così i controlli sincroni e il menu non cambiano;
- **ruolo d'oggetto** (`config_object_<area>`, ambito `config`, senza permessi): «Gestore di un processo»… L'oggetto sta in `role_assignments.config_kind` e `config_key` (il tipo: `process`, `review_template`, `review_type`, `requirements_catalog`, `approval_policy`, `portal_entry`, `governance_body`; e la sua chiave). Senza permessi, un incarico d'oggetto non allarga mai quelli dell'organizzazione.

I ruoli di sistema sono in `rbac.ConfigManagerRoles` e si creano con ogni organizzazione (`tenant/config_managers.go`). La vista `config_assignments` (area, kind, key, titolari) elenca gli incarichi in corso (non scaduti, non revocati) ed è ciò che leggono tutte le query; `config_holds(persona, area, kind, key)` dice se la persona li tiene, per sé, per gruppo o per unità.

Chiavi degli oggetti: la chiave del processo, del modello, del tipo, del catalogo e della voce del portale; l'`id` della politica di approvazione e dell'organo. Un titolare compare una volta per area e oggetto (indice unico parziale sugli incarichi non revocati).

## Motore: `internal/engine/config/config_owner.go`

`CanConfigure(ctx, tx, actor, area, kind, key)` è l'unico punto di decisione. Vale, nell'ordine:

1. `tenant.admin` o `*`: sempre.
2. Il permesso globale dell'area: `process.admin` (processi e valutazioni), `requirements.admin`, `devsecops.admin`, `portfolio.admin` (portale e governance).
3. Un incarico sull'area intera (`kind` e `key` vuoti).
4. Un incarico sull'oggetto.
5. Solo per le valutazioni: il responsabile dell'unità che valuta (`org_units.manager_id`) è responsabile implicito dei **tipi** di quell'unità e dei **modelli** usati solo da tipi delle unità che dirige.

Le approvazioni non hanno un permesso unico: lo decide `approval.AdminPerm` per l'iter, e `approval.CanAdministerIn` ci aggiunge gli incarichi.

`LoadConfigScope(ctx, tx, actor)` legge una volta le deleghe dell'attore (con i team che guida) e dà `ConfigScope`:

- `Can(area, kind, key)`, `Owns(...)` (solo incarichi, senza permessi globali), `Global(area)`, `HasAny(area)`;
- usato dagli elenchi, che così marcano `can_edit` oggetto per oggetto senza una query ciascuno.

Altre funzioni: `RequireConfigure`, `RequireAnyConfigure` (per gli elenchi: basta una delega nell'area), `ConfigOf` (cosa gestisce, per `/me`), `ListConfigOwners`, `ConfigObjects`, `AddConfigOwner`, `RemoveConfigOwner` (solo `tenant.admin`, con audit `role.assign` e `role.unassign`; la revoca lascia l'incarico nella storia), `ConfigOwnerNames` (nomi dei responsabili, per i testi «chiedi a…»).

Il permesso di modulo dell'incarico d'area arriva con il ruolo, nel calcolo dei permessi al login (`orgPermissions`), e quindi anche ai token. Per le aree il cui permesso sarebbe troppo largo (`process.admin`, `portfolio.admin`) il ruolo non lo porta: decide solo il motore.

## Collegamento alle configurazioni

| Configurazione | Controllo | Elenchi e dettaglio |
|---|---|---|
| Processi | `requireProcess(ctx, tx, actor, ref)` in `process_admin.go`, `process_editor.go`, `versions.go`, `automation_log.go`, `automation_job.go`; creare e importare: area intera | `ListProcesses` mostra tutti a chi ha una delega, con `can_edit`; `GetProcess` è 403 per un processo non gestito |
| Valutazioni | `reviews/config.go`: `requireAdmin` (team, importazione, modelli nuovi: area intera), `requireType`, `requireTemplate`; creare o spostare un tipo vale solo sul proprio team (`requireTeamOrArea`) | `Types` e `Templates` danno `can_edit`; `/review-config` dà `can_edit` per l'area intera |
| Requisiti | `requirements/catalog.go`: `requireCatalog(key)` per bozza, scarto e pubblicazione; impostazioni, politica delle deroghe e importazione: area intera | `Catalogs` e `GetCatalog` danno `can_edit` |
| Approvazioni | `approval.CanAdministerIn(scope, actor, policyID, stage, subject, typeKey)` in modifica, creazione e riassegnazione | `PolicySummary.can_edit`; `managed_by` mostra i responsabili veri (`owner: true`, `people`), e solo se non ce ne sono ripiega sui ruoli come prima |
| DevSecOps | permesso `devsecops.admin` (vedi sopra) | invariati |
| Portale | `report/portal.go`: voci per chiave, impostazioni e ordine: area intera | `CatalogConfig` e `Entry.can_edit` |
| Governance | `governance/bodies.go`: `UpdateBody` per id, `CreateBody`: area intera | `Body.can_edit` |

Le rotte HTTP dei processi non chiedono più `process.admin` a monte (`pa` in `internal/api/processes/routes.go` e `internal/api/processes/guide.go` è `shared.InTenant`): il controllo sta nel motore, per oggetto. Le altre rotte di configurazione erano già `shared.InTenant`.

Rimangono come prima, perché non sono configurazione di un oggetto: la procedura «Coinvolgi un team» (serve `process.admin` o `tenant.admin`), la correzione della fase di una richiesta (`mayCorrectPhase`) e i team valutatori in sé (area intera delle valutazioni).

## API

| Rotta | Chi | Cosa |
|---|---|---|
| `GET /api/v1/config-owners?area=&kind=&key=` | chiunque sia nell'organizzazione | i responsabili (nomi e persone del gruppo), con quelli impliciti dei team valutatori (`implicit: true`) |
| `GET /api/v1/config-owners/objects?area=` | `tenant.admin` | gli oggetti a cui si può assegnare un responsabile |
| `POST /api/v1/config-owners` | `tenant.admin` | `{area, kind, key, group_id \| member_id, note}`; 422 se i dati non tornano, anche per un duplicato |
| `DELETE /api/v1/config-owners/{id}` | `tenant.admin` | revoca |
| `GET /api/v1/me/config` | chi è nell'organizzazione | cosa gestisce: `{admin, areas: [{area, all, objects}]}` |

`GET /api/v1/me` porta anche `active_tenant.config` (le stesse aree), così il menu e l'indice si decidono senza una seconda chiamata. È vuoto per chi amministra.

Il percorso della richiesta restituisce `owners` (nomi dei responsabili del processo) in `version_notice` e in `resume_offer`: l'interfaccia scrive «Chiedi a …» al posto di «Chiedi all'amministratore di processo», e ripiega sull'amministratore se `owners` è vuoto.

## Interfaccia

- **Responsabili** è una scheda di **Persone** (`pages/configuration/OwnersConfig.tsx`): per area, l'elenco per oggetto e il modulo «Aggiungi un responsabile» con il selettore unico (`EntitySelect` per gruppi e persone, `OptionSelect` per oggetto e tipo).
- **Le mie aree** in Impostazioni e la riga **Lo gestisce** (`components/OwnersUi.tsx`: `MyAreas`, `OwnerLine`, `ownerText`).
- Il menu (`nav.ts`) e l'indice (`configHub/configIndex.ts`, `Def.areas`) mostrano le voci anche a chi ha solo una delega. La regola pura è in `ownersModel.ts` (`managesAny`, `managesAll`, `myAreas`), senza chiamate di rete, così i test dell'indice girano da soli.
- «Chi approva» ha anche una pagina a sé, `/settings/who-approves`, per chi gestisce un iter e non ha la pagina dei processi.
- Gli elenchi disabilitano ciò che la persona non può cambiare: i processi non gestiti non hanno il link, i tipi e i modelli di altri team non hanno «Modifica», le voci del portale e gli organi usano il loro `can_edit`.
- Testi in `owners.ts`, `casa-owners.ts` (indice) ed `errors-responsabili.ts`.

## Test

- `internal/itest/configuration_owners_test.go` e `approvals_owners_path_test.go`: un membro con solo `element.read` responsabile di un solo processo (modifica e pubblica quello, non apre né modifica gli altri, vede l'elenco con `can_edit`); responsabile tramite gruppo; responsabile di un team valutatore (modello e tipo del suo team sì, quelli dell'altro no); responsabile di un catalogo; responsabile di un iter («Chi approva» e riassegnazione); area DevSecOps; revoca; amministratore e `process.admin`.
- `web/e2e/work/owners.spec.ts`: l'amministratore assegna dalla pagina Persone, la persona usa l'area, l'amministratore toglie.

## Cosa resta fuori

- Il responsabile di un team valutatore non crea tipi nuovi dall'interfaccia (l'API lo permette per il proprio team).
- Nessuna scadenza né approvazione a quattro occhi per le assegnazioni: ogni passo è nel registro di audit.
- La correzione della fase e «Coinvolgi un team» chiedono ancora `process.admin`.
- Non c'è una pagina «a chi ho dato cosa» per persona: la vista è per area.
