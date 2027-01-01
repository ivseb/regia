# Fondi per i progetti

Un'azienda può dare a ogni reparto i soldi per i lavori piccoli e le attività di sempre, e tenere a parte quelli per i progetti grandi. I progetti grandi competono: chi vince riceve i soldi, magari meno di quanti ne chiede, magari su più anni, magari un po' alla volta.

Regia chiama **fondo** i soldi messi da parte per i progetti. È facoltativo: senza fondi ogni richiesta la paga il suo reparto, come sempre. Ogni pezzo (fondo, anni dopo, periodi di sblocco, gara) si usa anche da solo.

## Preparare l'anno

In **Finanza → Aree** chi gestisce i budget divide l'anno tra i reparti e i fondi.

- **Crea un fondo:** nome, chi decide a chi vanno i soldi (un organo, oppure le regole di approvazione dei budget), chi lo segue, e da quale costo Regia lo propone a chi scrive una richiesta. I fondi possono essere più di uno.
- **Periodi di sblocco:** da quando a quando, in quell'anno, si sbloccano i soldi approvati dei progetti. Le date di inizio e di fine le sceglie chi gestisce i budget; si salvano appena si cambiano e valgono per tutti i progetti, anche per quelli pagati da un reparto. Un anno senza periodi dà subito tutti i soldi. L'anno nuovo parte dai periodi di quello prima, da cambiare o togliere.
- **Anno già assegnato:** finché nessun budget è approvato e nessun importo è stato spostato, Finanza può rifare la divisione anche oltre la soglia degli spostamenti. La pagina lo dice prima di salvare, e chi guida un'area che cambia riceve un avviso. Dopo, sopra la soglia si usa **Porta qui altri soldi** nell'area o nel fondo che li riceve: decide chi è indicato nelle regole.

Un fondo si toglie solo se non ha dato né promesso soldi e se nessuna campagna aperta lo mette in gara.

## Chiedere i soldi

In «Budget e costi» della richiesta si scrive quanto costa ogni voce, quest'anno e, se serve, negli anni dopo. In **Chi paga** si sceglie tra il fondo e il reparto: Regia propone il fondo se il costo di tutti gli anni supera la soglia. Paga uno dei due, non entrambi.

I soldi degli anni dopo non si prendono adesso: quando il budget è approvato restano **promessi**.

## La gara

Una [campagna](demand-campaign.md) può mettere in gara i soldi di un fondo (**Fasi e scadenze → Soldi in gara**). Una campagna nuova prende da sola il fondo, se ce n'è uno solo. Nel **Censimento** competono le richieste che vogliono quei soldi; quelle pagate da un reparto stanno in fondo, fuori dalla gara.

Chi gestisce la campagna può proporre meno di quanto una richiesta chiede e scrivere che cosa resta fuori. Una proposta a zero è un «non ora», con il perché. La linea rossa dice dove i soldi finiscono e si sposta mentre si discute.

Alla chiusura, i budget ancora in bozza di chi è dentro prendono l'importo proposto: da lì si firmano. Chi scrive il budget dopo parte dall'importo deciso, e paga il fondo anche se la richiesta, ridotta, costa meno della sua soglia.

## I soldi del progetto

Nella panoramica del progetto, **Soldi del progetto** dice chi li ha dati, quanti ne erano stati chiesti, che cosa resta fuori, e anno per anno quanti sono assegnati, promessi, sbloccati e spesi.

Quando ci sono periodi di sblocco, il progetto riceve i soldi dell'anno in rate. Le rate nascono uguali e insieme devono coprire tutto l'assegnato. Si sbloccano una dopo l'altra, anche in anticipo o in ritardo.

Chi gestisce i budget può modificare e sbloccare le rate. Chi segue un fondo può farlo solo per gli anni in cui quel fondo paga da solo il progetto. Se nello stesso anno pagano più fondi, oppure contribuisce un reparto, la rata comprende i soldi di tutti e la gestisce Finanza. Quando inizia il periodo, la rata compare in **Da fare** di chi segue il fondo che la paga per intero. Se manca un responsabile unico, compare in **Da fare** di Finanza.

Prima di sbloccare si legge quanto costa il piano e quanto è approvato, e se il progetto non è ancora partito. Vale anche per i soldi sbloccati a mano, senza periodi.

Se si spende **più di quanto è stato sbloccato** la spesa si registra lo stesso, perché le fatture arrivano comunque. La pagina lo dice, e chi segue il fondo (o chi gestisce i budget) e chi guida il progetto ricevono un avviso: uno solo finché non si sblocca altro.

Se Finanza cambia i periodi, le rate non ancora sbloccate prendono le date nuove. Quelle già sbloccate restano com'erano.

I soldi già sbloccati prima di accendere i periodi restano tali.

## L'anno dopo

Preparando l'anno nuovo, in **Aree** compaiono i soldi **già promessi**: Finanza li conferma o li toglie, e chi segue il lavoro riceve un avviso. Per ogni fondo si sceglie se l'avanzo passa all'anno nuovo o torna a Finanza, e si legge quanto resta per le richieste nuove.

Se per lo stesso lavoro c'è già un budget approvato in quell'esercizio, la conferma aggiunge i soldi promessi solo se lo stanziamento coincide. Con stanziamenti diversi la promessa resta aperta e il budget approvato rimane com'è. Per spostare anche i soldi già approvati occorre prima far approvare una revisione sullo stanziamento della promessa.

## Per chi sviluppa

- **Codice:** `internal/modules/finance/funds` (fondi, periodi, promesse, rate), `internal/modules/finance/later_years.go` (importi degli anni dopo), `internal/modules/demand/campaign_race.go` (la gara).
- **API:** `/api/v1/budget/funds`, `/budget/periods/{id}/funds`, `/budget/fiscal-years/{id}/release-periods`, `/budget/promises/{id}/confirm|remove|restore`, `/projects/{ref}/money`, `/demand/campaigns/{id}/proposals/{element}`.
- **Web:** `web/src/pages/budget/` (`Funds`, `ReleasePeriods`, `Promises`, `Payer`), `web/src/pages/campaigns/RaceRow.tsx`, `web/src/pages/projects/ProjectMoney.tsx`.
- **Migrazioni:** `0650_project_funds.sql`, `0651_release_periods.sql`. Un fondo ha un nodo per ogni periodo nell'albero del budget (`budget_allocations.fund_id`); le rate sbloccate sono righe di `project_budget_tranches`, le stesse dello sblocco a mano.
- **Prove:** `internal/itest/finance_funds_test.go`, `internal/itest/finance_fund_payers_test.go`, `web/e2e/governance/project-fund.spec.ts`.
