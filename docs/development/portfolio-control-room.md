# Cabina di portafoglio

Pagina `/control-room`, nel menu «Portafoglio» (`/ranking` ci rimanda): graduatoria, budget, capacità dei team e scenari insieme. Nel codice e nelle API il nome è «cabina». Il codice sta in `web/src/pages/governance/ControlRoom.tsx`, `CampaignSummary.tsx` e `control-room-calc.ts` (calcoli puri, provati in `web/test/control-room-calc.test.ts`). La roadmap ha la sua pagina, il pacchetto della seduta sta nella seduta.

## Con una campagna decide la campagna

Se c'è una campagna di demand aperta o chiusa per un esercizio non ancora finito, la graduatoria ne riporta l'esito e non ha una linea di taglio: due conti sugli stessi soldi si smentirebbero. La sceglie `PortfolioCampaign` (`campaignsql/outcome.sql`): prima quelle aperte, poi quella dell'esercizio che alimenta il portafoglio, poi la più vicina.

`Campaigns.FollowRanking` (`internal/modules/demand/campaign_outcome.go`) mette `campaign` nella graduatoria e `race` in ogni richiesta: `inside`, `over`, `not_now` o `paid` (la paga qualcun altro). `cut` è nullo e `funded` segue la gara. A campagna chiusa vale la baseline della chiusura: rifare i conti sulle bozze, già portate all'importo deciso, farebbe sembrare che la richiesta chiedesse proprio quello. Con `?budget_cents=` si sta provando un altro budget, e la linea di taglio torna.

La pagina nasconde budget, cursore, scenari e proposta di spostamento; la capacità dei team si conta sulle richieste che ottengono un importo.

## Una chiamata sola

`GET /api/v1/portfolio/control-room?unit=&period=&budget_cents=` (`internal/api/governance/control_room.go`) restituisce tutto: la graduatoria di sempre (`ranking`), il plafond dell'esercizio (`plafond`), per ogni richiesta sponsor, unità, rischio di esecuzione e sforzo per team (`rows`), le date previste (`windows`), la capacità settimanale dei team e il carico del resto del piano (`weeks`, `teams`, da `planning.PortfolioLoad`) e gli scenari. Nessuna chiamata per riga.

La linea di taglio, il budget residuo, i team in sovraccarico e la fine prevista si ricalcolano nel browser (`evalCut`) mentre si sposta la linea: il carico di un team in una settimana è `base + somma degli sforzi delle richieste sopra la linea`, contro la capacità (festività e assenze già tolte dal server).

## Budget

L'origine, in ordine: stanziamento dell'area e del periodo (`allocation`), esercizio collegato (`fiscal_year`), valore a mano (`manual`), simulazione (`simulation`). Se nulla di tutto questo c'è e l'esercizio in corso ha un plafond, la base è il suo residuo (`plafond`) senza che nessuno lo attivi; «Collega la graduatoria al plafond» lo rende stabile. «Aggiungi/Togli k€» e il campo del budget sono simulazioni nella pagina, non salvano nulla.

## Scenari

Tabella `portfolio_scenarios` (migrazione 0059, RLS come le vicine). Uno scenario è nome + linea di taglio + budget (+ le chiavi delle richieste dentro al salvataggio). Il confronto rivaluta ogni linea sulla graduatoria di oggi. `POST/DELETE /api/v1/portfolio/scenarios` richiede `portfolio.admin`; al massimo 20 per tenant, un nome già usato sostituisce lo scenario.

### Simulare uno spostamento

`SimulatePortfolio.tsx` parte dalle chiavi comprese nel taglio e aggiunge la richiesta scelta se esterna. `simulation.ts` proietta lo spostamento in settimane e ne segue i successori nel perimetro. I conflitti e le dipendenze incerte vanno verificati prima di ripianificare. Il salvataggio passa `item_keys` e il riepilogo opzionale `simulation` di `internal/modules/portfolio/scenario.go`, con richiesta, scarto, sovraccarico, conflitti e date. La simulazione non scrive sulle richieste e non cambia la graduatoria.

## Misurare il risultato

La scheda **Benefici e risultati** usa `GET` e `POST /api/v1/elements/{id}/outcome`. Il percorso di prova riproduce le azioni di `Benefits.tsx`.

1. Con `plan` registra indicatore, unità, fonte, valore iniziale, obiettivo e responsabile. Se manca una data manuale, verifica la prima consegna in produzione collegata. Può coprire solo parte della richiesta.
2. Leggi i promemoria da `GET /api/v1/portfolio/checkpoints`. Con `measure` usa la revisione corrente del piano, una scadenza maturata a 30, 60 o 90 giorni, il valore e l’evidenza. Verifica anche il rifiuto di una misura anticipata.
3. Controlla `approval_id` sulla rilevazione. Se presente, l’esito passa per **Approvazioni** e il percorso diretto `decide` viene respinto. La [regola sui benefici](who-approves.md) riguarda le nuove rilevazioni.

Per seguire l’esempio della demo vedi [Portafoglio e budget](../guide/03-portfolio-budget.md).

## Pacchetto della seduta

Nella pagina della seduta (`web/src/pages/committees/MeetingPack.tsx`), quando c'è almeno un punto. `GET /api/v1/portfolio/meetings/{id}/pack`: l'ordine del giorno con importo, punteggio, posizione in graduatoria, esito delle valutazioni e requisiti verificati. `POST .../verbale` crea la pagina in Knowledge (`knowledge.CreatePage`, primo spazio scrivibile o `space`) e la collega con la relazione «documenta» (`knowledge.Link`) alle richieste decise; per seduta e giorno la pagina è una sola (rigenerare aggiunge solo i collegamenti). Il pulsante compare a seduta iniziata. Il verbale è un testo di partenza: l'approvazione ufficiale resta quella della seduta (Governance). «Stampa il pacchetto» usa `#print-root` e `web/src/control-room-print.css`.

## Telefono

I controlli della cabina hanno bersagli da 44 px.

## Non c'è ancora

Il «rischio di esecuzione» è derivato (oltre la scadenza normativa, non pianificata, senza stima, non valutata), non un campo del rischio del registro. La proposta di spostamento guarda un team alla volta e non tiene conto delle dipendenze tra impatti.
