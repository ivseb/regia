# Calendario aziendale

Parte della [configurazione delegata](delegated-configuration.md). Guida per chi usa: [Calendario aziendale](../company-calendar.md).

Prima di questa funzione il calendario era solo il pacchetto `internal/platform/calendar`: sabato, domenica e festività nazionali italiane scritte nel codice. Ora ogni organizzazione ha un calendario predefinito che si comporta **esattamente** così se nessuno configura niente, e può averne altri per sede, team o persona.

## Dati (migrazione 0170)

| Tabella | Contenuto |
|---|---|
| `work_calendars` | `name` (unico per organizzazione, senza maiuscole), `country` (codice a due lettere, oggi solo `IT`; vuoto = nessuna festività nazionale), `national` (usa le festività del paese), `work_weekdays` (1 = lunedì ... 7 = domenica), `is_default` (uno solo per organizzazione, indice unico parziale) |
| `work_calendar_days` | giorni speciali: `kind` (`holiday` festività, `patron` santo patrono, `closure` chiusura aziendale, `working` giorno lavorato in via eccezionale), `name`, `date_from`, `date_to`, `yearly` (ogni anno: contano mese e giorno) |
| `work_calendar_links` | destinatari: `org_unit_id`, `team_id` o `member_id` (uno solo, `check`); un destinatario ha un solo calendario (indici unici) |

Tutte hanno `tenant_id`, RLS e la politica `tenant_isolation` (`enable_tenant_rls`). La migrazione crea il calendario predefinito (Italia, lunedì-venerdì, festività nazionali) per ogni organizzazione esistente e aggiunge `organization` al vincolo `config_owners_area_check`. Le organizzazioni nuove lo ricevono da `calendar.Provision` (in `api.Provisioners()`). Se la riga manca (test, import vecchi) `calendar.Load` usa il calendario integrato `calendar.Default` e l'API mostra un predefinito virtuale con id `default`; il primo `PUT /calendars/default` crea la riga.

Un periodo può scavalcare la fine dell'anno (`2026-12-24` → `2027-01-06` con `yearly`). Durata massima: un anno.

## Pacchetto `internal/platform/calendar`

- Funzioni di sempre, invariate: `Day`, `Parse`, `Holiday`, `Workday`, `NextWorkday`, `EndAfter`, `Workdays`, `AfterEnd`, `AddWorkdays`, `Late`. Valgono per `calendar.Default` e restano per dove non c'è un'organizzazione.
- `Calendar` (file `org.go`): stessi metodi dei precedenti, più `Why(t)` (perché un giorno non è lavorativo: `weekend`, `national`, `holiday`, `patron`, `closure`, `working`), `Nominal()` (giorni lavorativi a settimana: le ore settimanali si dividono per questo numero), `WeekDay(t)`, `Month(t)` (anteprima). Un `*Calendar` nil vale il predefinito. Un giorno `working` vince su tutto; poi chiusura, patrono, festività; poi festività nazionali; poi la settimana. Senza giorni speciali il percorso è lo stesso di prima (nessun costo in più).
- `Set` (file `store.go`): `calendar.Load(ctx, tx)` legge **una volta per richiesta** calendari, giorni, destinatari e, solo se qualche calendario ha destinatari, l'albero delle unità, l'appartenenza delle persone e dei team. Poi `set.ForMember(id)`, `set.ForTeam(id)`, `set.ForOrgUnit(id)`, `set.Default()` sono ricerche in memoria.
- Nessuna query per giorno: ogni `Calendar` prepara una tabella dei giorni speciali per anno (con mutex) alla prima richiesta di quell'anno.

## Come una persona o un team ricade in un calendario

Le sedi sono le unità organizzative (`org_units`, albero con `parent_id`; le persone ci stanno tramite `unit_members`, e anche i team sono unità dello stesso albero). Non c'è un nuovo campo sulle persone.

- Persona: calendario scelto per la persona → quello della sua unità (la più vicina; se è in più unità, quella con il nome che viene prima a parità di distanza; si risale alle unità superiori) → predefinito.
- Team: calendario scelto per il team → quello della sua unità (e superiori) → predefinito.

## Dove si usa

| Conto | Calendario |
|---|---|
| Capacità dei team (`planning.Load`, `PortfolioLoad`, assenze in `absences.go`) | del team |
| Ore attese del foglio ore (`work.GetTimesheet`: `workday`, `holiday`, `capacity` di ogni giorno) | della persona |
| Capacità nel report delle ore (`work.fillCapacity`, per persona e per team) | di ogni persona (il team somma quelle dei suoi membri) |
| Scadenze degli SLA delle valutazioni (`reviews`: scadenza all'invio, ripresa dopo i chiarimenti, solleciti, giorni di ritardo) | predefinito dell'organizzazione (`orgCal`) |

La capacità settimanale di un team è la capacità piena per i giorni lavorativi della settimana, divisa per i giorni lavorativi di una settimana normale del calendario (`Nominal`): con lunedì-venerdì è come prima.

## Chi configura

`engine.CanConfigure(…, "organization", "", "")`: `tenant.admin`, `finance.write`, oppure un incarico sull'area `organization` con il ruolo «Gestore organizzazione» (solo area intera, nessun oggetto). L'area è nei cataloghi di Persone → Responsabili (`owners.area.organization`). Leggere l'elenco e l'anteprima è per chiunque sia nell'organizzazione; `can_edit` dice se si può modificare.

## API

| Rotta | Cosa fa |
|---|---|
| `GET /api/v1/calendars` | elenco (predefinito per primo) con giorni e destinatari, e `can_edit` |
| `POST /api/v1/calendars` | nuovo calendario `{name, country, national, week, days, links}` |
| `PUT /api/v1/calendars/{id}` | sostituisce un calendario; `default` è il predefinito (che non ha destinatari) |
| `DELETE /api/v1/calendars/{id}` | elimina; chi lo usava torna al predefinito; il predefinito non si elimina |
| `POST /api/v1/calendars/preview` | `{calendar, month: "AAAA-MM"}` → giorni del mese con `workday`, `kind`, `name`; non scrive niente |

Se un destinatario aveva già un altro calendario, passa a quello nuovo: l'audit lo registra in `reassigned`.

## Audit

`calendar.create`, `calendar.update`, `calendar.delete` (entità `work_calendar`). Il payload ha `before` e `after` **completi** (calendario, giorni e destinatari) e, se serve, `reassigned`: basta per ripristinare. Etichette in `settings-calendars-audit.ts`.

## Interfaccia

Pagina Configurazione → Calendari (`web/src/pages/Calendars.tsx`, `calendarsApi.ts`): elenco, nome e paese, giorni della settimana, giorni speciali, destinatari (selettori comuni: unità, team, persone), anteprima del mese, modifica → «Cosa cambia» → salva con `configHub/Draft.tsx` e `differences.ts`. Voce nell'indice (`configHub/configIndex.ts`, `areas: ["organization"]`), domanda «Aggiungere una chiusura aziendale o il santo patrono», voce di menu.

## Test

- `internal/platform/calendar/org_test.go`: il predefinito coincide con le funzioni del pacchetto giorno per giorno; patrono annuale, chiusura, sabato lavorativo, periodo a cavallo d'anno; validazione.
- `internal/itest/calendar_test.go`: con il predefinito i conti sono quelli di oggi; patrono e chiusura tolgono giorni a capacità e ore attese solo della sede; sabato lavorativo; scadenza che salta la chiusura; spostamento dei destinatari; permessi; audit con prima e dopo; isolamento tra organizzazioni; provisioning.
- `web/e2e/work/calendars.spec.ts`.

## Cosa resta fuori

- Le festività degli altri paesi: si aggiungono come giorni del calendario (`country` ammette qualsiasi codice, ma oggi solo `IT` ha un elenco).
- Le pianificazioni dei progetti (`planning/graph.go`, `projects`) e i calcoli di avanzamento e valore guadagnato (`report`, `finance`) usano ancora il calendario predefinito integrato, senza chiusure.
- Le scadenze delle valutazioni usano il calendario predefinito dell'organizzazione, non quello del team valutatore (i team valutatori non hanno una sede).
- Non si può scegliere un altro calendario come predefinito.
