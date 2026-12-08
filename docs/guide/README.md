# Guide pratiche

Per cominciare a usare Regia un argomento alla volta. Ogni capitolo racconta un compito vero, dall'inizio alla fine, con le persone che lo fanno: ha un video di pochi minuti con le didascalie e il testo passo per passo per chi preferisce leggere. Esistono anche [in inglese](en/README.md).

I capitoli seguono il percorso di una richiesta, dall'idea alla produzione. Si possono leggere in ordine oppure aprire solo quello che serve al proprio ruolo.

## I capitoli

1. [Primo sguardo](01-primo-sguardo.md): il menu, «Da fare» e come le cose si collegano. Per tutti.
2. [Dalla richiesta all'approvazione](02-richieste.md): il portale, il triage, i pareri dei team, la decisione dello sponsor. Per chi chiede e per il demand manager.
3. [Portafoglio e budget](03-portafoglio-budget.md): la graduatoria, la linea di taglio, gli scenari, il budget per area. Per PMO e finanza.
4. [Progetti: dal piano ai work package](04-progetti.md): il progetto che nasce dalla richiesta, il piano, le milestone, i work package. Per i project manager.
5. [Il lavoro dei team: board, sprint e ore](05-lavoro-dei-team.md): la board, il backlog, lo sprint, il foglio ore. Per i team.
6. [Rilasci e sicurezza](06-rilasci-sicurezza.md): che cosa chiede una decisione, il cruscotto, le vulnerabilità e le eccezioni, i rilasci e la certificazione. Per chi rilascia e per la sicurezza.
7. [Test: casi, piani ed esecuzione](07-test.md): i casi di test, il ciclo, l'esito passo per passo, il difetto. Per chi collauda.
8. [Rischi, incidenti e conformità](08-rischi-conformita.md): il registro dei rischi, l'incidente e le notifiche, i controlli, la revisione degli accessi. Per rischi e conformità.
9. [Architettura: catalogo, dipendenze e diagrammi](09-architettura.md): le applicazioni, chi dipende da chi, la mappa, i diagrammi C4. Per gli architetti.
10. [Documenti e conoscenza](10-documenti.md): gli spazi, le pagine, i link agli elementi, le conferme di lettura. Per tutti.
11. [Amministrazione: persone, ruoli e processi](11-amministrazione.md): le persone e i ruoli, chi approva, i processi e le regole, il registro delle modifiche. Per chi amministra.
12. [Un anno di lavoro: l'esempio Voltaria](12-esempio-voltaria.md): tutto il percorso in un caso solo, da dodici richieste per nove milioni a un rilascio in produzione.

## Per seguire i passi sul proprio computer

Le guide usano l'organizzazione di esempio «Demo S.p.A.», che l'immagine demo contiene già:

```bash
docker run -d --name regia-demo -p 8080:8080 ghcr.io/ivseb/regia:demo
```

Si entra da <http://localhost:8080>. Le persone dell'esempio hanno tutte l'indirizzo `<nome>@demo.test` (per esempio `dm@demo.test` per il demand manager, `sponsor@demo.test` per lo sponsor) e la password pubblica della demo, scritta nel [README](../../README.it.md#provarlo). Ogni capitolo dice con chi entrare.

## Come sono fatti i video

I video non sono registrati a mano: uno script usa l'interfaccia sui dati di esempio e la riprende, in italiano e in inglese. Quando l'interfaccia cambia si rigenerano. Come si fa è scritto in [`web/guide/LEGGIMI.md`](../../web/guide/LEGGIMI.md).
