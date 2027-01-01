# Configurazione delegata

Una persona, un gruppo o un’unità può ricevere la responsabilità di un’area o di un singolo oggetto, per esempio un processo. Questa guida indica dove verificare i permessi, quali effetti produce una modifica e come controllarne la storia.

## Responsabili e permessi

1. **Individua l’incarico.** Gli incarichi sono in `role_assignments`. La vista `config_assignments` ne espone l’area e l’eventuale oggetto. In [ConfigManagerRoles](../../internal/platform/rbac/config_managers.go) trovi i ruoli «Gestore …» e i permessi assegnati sull’intera area. Un incarico su un singolo oggetto lascia invariati i permessi globali. Vedi [Responsabili della configurazione](config-owners.md).
2. **Verifica i permessi effettivi.** Per i membri interni [`orgPermissions`](../../internal/platform/auth/service.go) applica le [regole dell’organizzazione](../../internal/platform/rbac/responsibilities.go). Normalmente `process.admin` implica `requirements.admin`. Con `Mandates` attivo servono incarichi espliciti per `requirements.admin`, `devsecops.admin` e `projects.plan`, salvo il permesso totale o `tenant.admin`. Il solo `architecture.write` non concede `devsecops.admin`.
3. **Controlla l’oggetto sul server.** [`CanConfigure`](../../internal/engine/config/config_owner.go) considera amministrazione, permesso globale, incarichi sull’area o sull’oggetto e, per le valutazioni, la responsabilità del team. Per gli elenchi, `RequireAnyConfigure` restituisce il perimetro da applicare. Per una scrittura su un oggetto preciso usa `RequireConfigure`.
4. **Distingui la visibilità delle richieste.** La [riservatezza](confidentiality.md) dipende da `elements.confidential_root_id` e `element_visibility`. Segui [`CanRead`](../../internal/engine/visibility/can_read.go) e [`ConfOK`](../../internal/engine/visibility/confidentiality.go). Se un figlio ha un proprio elenco di visibilità, la propagazione dal genitore si ferma lì.

Le prove [TestSeparateMandates](../../internal/platform/rbac/responsibilities_test.go) e [TestSeparatePermissions](../../internal/itest/access_separate_permissions_test.go) coprono le regole sui permessi.

## Configurazione nell’interfaccia

Le domande «Cosa vuoi fare?» in [questions.ts](../../web/src/configHub/questions.ts) collegano le azioni alle pagine disponibili per la persona e per i moduli attivi. In [configIndex.ts](../../web/src/configHub/configIndex.ts) `Def.keywords` aggiunge sinonimi alla ricerca e `Def.editPerms` consente di segnalare le voci in sola lettura. I testi delle domande sono nei cataloghi `web/src/i18n/{it,en}/configHub-questions.ts`. Le prove sono in [index.test.ts](../../web/test/index.test.ts) e [settings-what-to-do.spec.ts](../../web/e2e/settings/settings-what-to-do.spec.ts).

Segui il [glossario](../../web/src/i18n/GLOSSARIO.md). Nelle fasi del processo un gate si chiama «controllo». Per i rilasci DevSecOps resta «gate». Un override è una «deroga».

## Processi e richieste in corso

### Correggere una fase

In [fix.go](../../internal/engine/lifecycle/fix.go), `mayCorrectPhase` verifica i permessi globali, l’incarico sul processo e i ruoli ammessi per il tipo di elemento. `portfolio.admin` vale sui tipi elencati in `portfolioTypes`.

`PhaseCorrectionOf` restituisce le fasi già attraversate ancora presenti nella versione dell’elemento. Esclude la fase corrente e quelle finali. Da una fase in corso sono ammesse solo le precedenti nel percorso. L’anteprima riporta anche le approvazioni in attesa, il richiedente e gli effetti previsti.

- I [gestori HTTP](../../internal/api/demand/request_path.go) espongono l’anteprima con `GET /api/v1/elements/{ref}/correct-phase` e nel campo `phase_correction` del percorso. La pagina usa [FixRequestStage.tsx](../../web/src/pages/demand/FixRequestStage.tsx).
- `POST /api/v1/elements/{ref}/correct-phase` richiede `to` e `reason`. `CorrectPhase` ricontrolla la destinazione, scrive lo stato con `process.WriteState`, annulla le approvazioni in attesa, registra la motivazione nella storia e nell’evento `element.correct_phase` e avvisa chi segue la richiesta.
- La correzione esegue le funzioni registrate in `Hooks.Corrected`. Salta le regole di uscita e ingresso e le reazioni ordinarie di `AfterTransition`.

Vedi [TestFixStage](../../internal/itest/engine_stage_correction_test.go) e [stage-correction.spec.ts](../../web/e2e/projects/stage-correction.spec.ts).

### Pubblicare una versione

In [versions.go](../../internal/engine/process/versions.go), `ChangedExits` individua i cambiamenti ai passaggi in uscita, ignorando ordine ed etichette. `DefaultTransitionRule` propone lo spostamento automatico delle fasi iniziali e di quelle con passaggi modificati presenti in entrambe le versioni. L’anteprima di pubblicazione restituisce `exits_changed`. Il controllo della bozza con `POST /api/v1/processes/{ref}/check` restituisce `moving`. Al momento della pubblicazione l’interfaccia invia la regola scelta. Senza una regola esplicita le richieste restano sulla versione in uso.

Vedi [TestVersionsUnit](../../internal/itest/engine_versions_in_force_test.go), [TestPublicationChangedOutputs](../../internal/itest/engine_publish_exits_test.go) e [move-exits.spec.ts](../../web/e2e/governance/move-exits.spec.ts).

## Approvazioni

[`AdminPerm`](../../internal/engine/approval/admin.go) associa l’iter al permesso d’area. Per esempio, serve `requirements.admin` per `@exception` e `devsecops.admin` per `@vuln_exception` e `@gate_override`. `CanAdministerIn` considera anche l’incarico sul singolo iter.

- [Chi approva](who-approves.md) descrive le versioni delle politiche. Le richieste aperte conservano la versione in `approval_requests.policy_version`.
- [Sostituti per assenza](substitutes.md) spiega le deleghe temporanee e i controlli su sovrapposizioni, catene e cicli.
- [Riassegnare un passo fermo](reassign-step.md) descrive `POST /api/v1/approvals/steps/{id}/reassign`, con motivazione, storia e registro.

Per chi usa Regia è disponibile la [guida alle approvazioni](../approvals.md).

## Modifiche sensibili, ripristino e avvisi

- [Quattro occhi](four-eyes.md) descrive come [`FourEyes.SubmitOrApply`](../../internal/engine/config/four_eyes.go) gestisce le proposte. Per una proposta in attesa il server risponde con 202. Può approvarla chi ha i diritti sull’oggetto, escluso chi l’ha presentata.
- [Azioni pronte](ready-actions.md) e [Coinvolgi un team](involve-team.md) descrivono le procedure con anteprima e conferma.
- [Torna a questa versione](restore-version.md) descrive il ripristino di processi, iter e impostazioni dal registro.
- [Registro leggibile](config-log.md) spiega le aree di `audit.AreaOf`, le etichette verificate da [TestEveryActionHasLabel](../../internal/platform/audit/labels_test.go) e la lettura con `GET /api/v1/config-audit`.
- [Calendario aziendale](company-calendar.md) e [Avvisi dell’organizzazione](org-notices.md) descrivono le impostazioni per calendari e notifiche.
