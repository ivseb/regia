# Valutazioni sul progetto e sul work package

Le valutazioni (`internal/modules/reviews`) si aprono anche sul progetto e sui work package, oltre che su richieste e impatti. Il modello di partenza «Demand snello, valutazioni nel progetto» le sposta lì. Guida utente: [Valutazioni](../assessments.md).

## Dati

Migrazione `0152_valutazioni_progetto.sql`:
- `review_types.scope`: `request`, `impact`, `project`, `work_package`;
- `ext_review`: `request_id` diventa facoltativo, nascono `project_id` e `work_package_id`. Vincolo `ext_review_subject_ck`: o richiesta (con impatto facoltativo) o progetto (con work package facoltativo);
- `ext_review_active_uq` è su `coalesce(impact_id, work_package_id, request_id, project_id)`: una sola valutazione attiva per tipo e oggetto.

Chi legge `ext_review.request_id` (cabina, dafare, report, privacy) continua a vedere solo le valutazioni delle richieste. Nel modulo, `reviewRow.RequestID` è l'oggetto principale (`coalesce(request_id, project_id)`), `ImpactID` quello per applicazione (`coalesce(impact_id, work_package_id)`) e `OnProject` dice quale dei due casi.

## Apertura

`open_review` (`reviews.go`, `actionOpen`):

| elemento della regola | ambito del tipo | apre |
| --- | --- | --- |
| richiesta | `request` / `impact` | per la richiesta / per ogni impatto del [perimetro corrente](projects.md) in `scope_impacts` che soddisfa `when` |
| impatto | `request` / `impact` | per la richiesta / per quell'impatto |
| progetto | `project` / `work_package` | per il progetto / per ogni work package non annullato che soddisfa `when` |
| work package | `project` / `work_package` | per il suo progetto / per quel work package |

Altre combinazioni non aprono niente (nota nella storia). A mano: `POST /api/v1/elements/{ref}/reviews {type, impact?}` vale anche su progetto e work package; sul progetto, per un tipo con ambito work package, `impact` è il work package. Errori `validation.reviews.scope_mismatch` e `validation.reviews.wp_not_of_project`.

Il titolo è «tipo · applicazione (o titolo del work package) · progetto». I compilatori sono i titolari del primo ruolo di `owner_roles` presente sul work package o sul progetto. Le condizioni e le precompilazioni del questionario vedono i fatti del work package e quelli del progetto con il prefisso `progetto.`.

## Validazione delle regole

Il motore passa al controllo delle azioni il tipo di elemento del processo (`engine.RuleType(ctx)`, impostato da `validateRefs`). `checkOpen` rifiuta un tipo aperto dal processo sbagliato con `validation.rule.review_scope` (`engine.RuleProblem` dà a un controllo un code proprio). Richiesta e impatto aprono i tipi `request` e `impact`, progetto e work package i tipi `project` e `work_package` (`scopesOn`).

Nell'editor a frase (`RuleSentence.tsx`) il menu dei tipi mostra solo quelli adatti al processo (`reviewScopeFits`); per un tipo con ambito work package compare «Solo per i work package con», condizione sui fatti del work package.

## Fatti per i cancelli

- **Work package:** gli stessi conteggi dell'impatto (`valutazioni`, `open_assessments`, `open_mandatory_assessments`, `unfavorable_assessments`, `late_assessments`, `prescrizioni`, `reviewer_teams`), più `applicazione`, `criticita`, `critical_function` e `data_classification` dell'applicazione, per le condizioni delle regole.
- **Progetto:** i conteggi di progetto e work package insieme, come la richiesta con i suoi impatti, più due coppie separate:
  - `open_mandatory_project_assessments`, `unfavorable_project_assessments`: il progetto nell'insieme;
  - `open_mandatory_work_package_assessments`, `unfavorable_work_package_assessments`: tutti i work package.

Un cancello è un gate del processo con queste condizioni, come quello della richiesta. I cancelli di fase del piano (`plan_phases`, con l'approvazione) non cambiano.

## Interfaccia

- Scheda «Valutazioni» del progetto e del work package: `ReviewsSection` con `on` = `project` | `work_package`.
- Scheda della valutazione: con `on_project` la riga dice «Progetto» e, se il work package non ha applicazione, il work package.
- Configurazione → Valutazioni → Tipi: i due ambiti nuovi; «Quando si apre» propone i processi del progetto e del work package per i tipi di quegli ambiti.
- Testi in `web/src/i18n/{it,en}/assessments-project.ts`.

## Requisiti

`requirements.FromReview`: una valutazione sul progetto mette i requisiti sulla prima richiesta confluita nel progetto (`project_requests`) e sull'impatto d'origine del work package. Senza richiesta d'origine non crea requisiti: le prescrizioni restano sulla valutazione.

## Modello «Demand snello, valutazioni nel progetto»

- Codice: `internal/modules/reviews/lean_model.go` (`ApplyLean`, `LeanDefinition`), pacchetto `starter/assessments_project.json`.
- Tipi nuovi: `security_review_wp`, `design_review_wp`, `application_dpia` (ambito work package) e `project_compliance_opinion` (ambito progetto), con i team e i modelli di questionario di partenza. I tipi sulla richiesta restano.
- `work_package_standard`: regole su `enter:Proposto` e gate `valutazioni` sui passaggi verso «In corso».
- `project_standard`: gate `valutazioni` sui passaggi verso «In esecuzione».
- Insieme al modello regolato (`oncePerProject`), o se il processo del progetto apre già le sue valutazioni, i tre tipi sul work package nascono ma nessuna regola li apre: sicurezza, architettura e privacy si valutano già una volta per il progetto (`dropPerApplicationRules`). L'ordine in cui si applicano i modelli non conta.
- `demand_standard`: nuova versione senza gate con `valutazioni_*`, senza regole `open_review`, senza `analisi_tecnica` verso «Prioritizzazione», e con la fase «Valutazione» che diventa «Stima di massima» (passaggi, regole `enter:`/`exit:` e fase iniziale seguono). Il testo per il richiedente nel portale è in `report/portal.go`.
- Idempotente: un tipo già presente non si tocca, un processo già allineato non riceve versioni, uno con una bozza aperta si salta.
- **Primo avvio:** modello `lean_demand` in `avvioCatalogo` (`Lean: true`), dopo le Provision. L'anteprima elenca i tipi di valutazione (`review_type`) e le nuove versioni dei processi (`version`). «Cosa è applicato» mostra i processi come modificati: «Ripristina» li riporta all'originale.
- **Riga di comando:** `regia tenant apply-model --slug X --model lean_demand` (`cmd/regia/tenant.go`, `api.ApplyModel`, `tenant.Apply`). Le Provision ricevono il primo amministratore; versioni e audit (`setup.model.apply`, `cli: true`) sono del sistema. Documentazione in [operativo](../operations.md#applicare-un-modello-a-unorganizzazione-esistente).
- Il comportamento di `demand_standard` e del modello banca/assicurazione non cambia.

## Prove

- `internal/itest/reviews_project_assessments_test.go`: apply-model due volte, versione precedente conservata, audit di sistema, «Quando si apre», validazione dell'ambito, regola del work package (security solo sull'applicazione critica), apertura a mano sul progetto, scheda della valutazione, cancello del work package e del progetto.
- `web/e2e/demand/project-assessments.spec.ts`: organizzazione nuova, modello dal primo avvio, regola sul work package, cancello del progetto, 375 px con axe.
- Organizzazioni di prova: `classica` nel seed (`scripts/dev-seed.sh`) resta sul modello classico; `scripts/dev-demo-lean.sh <url> <slug>` crea pochi dati in un'organizzazione portata al modello snello.
