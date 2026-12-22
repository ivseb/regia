# Visita guidata, termini spiegati e «Chi sei per Regia»

Per chi vede Regia la prima volta: le funzioni sono collegate, ma l'app è divisa per moduli e le persone pensano per ruoli e per domande. Tre aiuti, nessuna funzione di dominio nuova e nessuna migrazione. Guida per chi usa Regia: [Come si collegano le cose](../how-it-works.md).

## Visita guidata «La storia di una richiesta»

Undici passi che portano di pagina in pagina seguendo una richiesta vera: richiesta, valutazioni, impatti, approvazione, progetto, epic e story, commit e produzione, rilascio, vulnerabilità, certificazione, riepilogo. Il passo delle vulnerabilità apre il cruscotto `/devsecops/vulnerabilities` se DevSecOps è acceso. L'elenco dei passi è `VISITA_STEPS` in `web/src/pages/guided/visita.ts`: l'invito «Una visita in N passi» lo conta da lì.

- **Stato:** `web/src/pages/guided/visita.ts`, piccolo e caricato subito (`startVisita`, `goVisita`, `stopVisita`, `useVisita` con `useSyncExternalStore`). Il passo sta in `sessionStorage` (`regia.visita`): un ricaricamento non lo perde.
- **Fumetto:** `web/src/pages/guided/GuidedTour.tsx`, caricato da `shell.tsx` solo a visita aperta. È un `role="dialog"` **non modale** (`aria-modal="false"`): la pagina sotto resta leggibile e usabile. Il fuoco va sul titolo a navigazione finita, se non è già nel fumetto; il titolo è `aria-live`. Esc esce, le frecce cambiano passo. Sul telefono è un riquadro in basso alto al massimo metà schermo; da 768 px sta in basso a destra.
- **Esempio:** `loadExample` cerca `DEM-3` (la richiesta della demo); se non c'è o non è una richiesta prende la prima `business_request`. Poi legge il percorso (epic), il progetto della richiesta (`/demand/requests/{ref}/project`), la produzione (`/elements/{ref}/production`: una story già in produzione e il suo rilascio) e la certificazione del change. Ogni dato che manca, o che la persona non può vedere, fa restare il passo sulla pagina corrente con una nota («spiega a parole»). Senza richieste nessun passo cambia pagina.
- **Dati della demo:** in fondo a `scripts/dev-demo-data.sh`, `scripts/dev-demo-project.sh` fa approvare DEM-3 dal comitato investimenti in una seduta straordinaria di ieri (e la toglie dall'ordine del giorno della prossima). La richiesta passa in Pianificazione e diventa il progetto (impostazione «dalla richiesta approvata», altrimenti `POST /demand/requests/{ref}/project`), con un work package per ogni applicazione impattata: il passo «Il progetto» apre la sua scheda «Work package». Gira dopo gli altri script, che trovano DEM-3 ancora in attesa del comitato.
- **Dove porta:** `targetOf` (funzione pura). Le schede della richiesta si aprono con `?scheda=` e la barra delle schede si porta in vista (`#tab-<scheda>`, segnata con un bordo finché si resta sul passo); sulla story la sezione «Codice».
- **Da dove parte:** «Come funziona Regia» in fondo al menu (anche sul telefono), il pannello «?» (`keyboard.tsx`), la palette dei comandi e l'intestazione di «Da fare».
- **Testi:** area `visita` (`i18n/{it,en}/tour.ts`).

## Termini spiegati con il «?»

`TermHint` in `web/src/components/help.tsx`: un «?» accanto al tipo nell'intestazione della scheda (richiesta, impatto, progetto, work package, epic, story: `TERM_OF_TYPE` in `ElementPage.tsx`). Al clic o con Invio apre una definizione di una riga e il link a «Come si collegano le cose» (`DOCS_COME_FUNZIONA#glossario`). È un pulsante con `aria-expanded` e `aria-controls`; il riquadro segue il pulsante nel DOM (con Tab si arriva al link), Esc lo chiude e rimette il fuoco sul «?». Il glossario è lo stesso di `<Term>` (`help.term.<k>`), con in più `help.name.<k>`; termini nuovi: progetto, work package, spazio, ciclo di test, gate, change, rilascio, certificazione. La pagina della documentazione ripete le stesse definizioni: se ne cambia una, si cambiano tutte e due.

## «Chi sei per Regia» in «Da fare»

`GET /api/v1/me/profile` (`internal/api/profile/roles.go`, rotta in `todoRoutes` di `internal/api/todo/todo.go`): sola lettura con la RLS di chi chiede. Legge gli incarichi (`role_assignments`): sull'organizzazione e sugli oggetti (`element_id`), anche tramite i gruppi (`member_groups`) e le unità (`member_unit_ids`), e i team (`unit_members` sulle unità di tipo team). `ProfilesOf` (funzione pura, `internal/api/profile/roles_test.go`) li traduce in profili, in quest'ordine: `admin`, `demand_manager`, `decider` (sponsor, referente di business), `project_manager` (anche PMO e `portfolio_manager`), `team` (membro o referente del team), `finance`, `assurance` (valutatori, architetti, compliance, DPO, rischi, incidenti, auditor), `requester`. `editor` e `viewer` da soli non danno un profilo.

`web/src/pages/todo/TodoRole.tsx` mostra «Per Regia sei: …» e per ogni profilo il prossimo passo e la pagina da cui partire, solo se il modulo è acceso. Non nasconde moduli. Testi nell'area `dafare-ruolo`.

## Test

`go test ./internal/api/profile -run TestProfilesOf`; `web/e2e/setup/guided-tour.spec.ts` (DEM-3 di pagina in pagina, progetto compreso, pannello «?», tastiera, ricaricamento, 375 px con axe, organizzazione senza richieste, «?» dei termini) e `web/e2e/work/todo-role.spec.ts` (profili di dm, lead, sponsor, sicurezza, finanza; avvio della visita).
