# Guide pratiche

I tredici capitoli seguono una richiesta dall’idea alla produzione. Puoi cominciare dal compito che ti interessa. I primi undici capitoli comprendono dodici filmati sottotitolati, due dei quali su sicurezza e rilasci. Il caso Voltaria chiude la serie con quattordici schermate. [Leggi in inglese](en/README.md).

**Prima di ripetere una prova**, controlla organizzazione, ruolo e moduli attivi. Nella demo i nomi dei processi e alcune voci di catalogo sono quelli scelti da Demo S.p.A. I video preparano i dati di ciascun esercizio separatamente. Usa le chiavi della tua prova, anche quando il titolo coincide.

## I capitoli

1. [Primo sguardo](01-primo-sguardo.md) · Trova le priorità in Da fare e cerca una chiave con Ctrl+K o ⌘K.
2. [Dalla richiesta all'approvazione](02-richieste.md) · Invia dal portale Business, distingui verifiche e interventi e controlla il progetto dopo la firma dello sponsor.
3. [Portafoglio e budget](03-portafoglio-budget.md) · Confronta scenari, capacità e stanziamenti. Misura i benefici dopo la consegna.
4. [Progetti: dal piano ai work package](04-progetti.md) · Dagli impatti assegna i work package. Controlla copertura delle firme e verifica indipendente.
5. [Il lavoro dei team: board, sprint e ore](05-lavoro-dei-team.md) · Dall’epic pianifica le storie, avvia lo sprint e registra le ore.
6. [Rilasci e sicurezza](06-rilasci-sicurezza.md) · Segui le decisioni di sicurezza, pianifica una versione e verifica la consegna e la certificazione in due filmati.
7. [Test: casi, piani ed esecuzione](07-test.md) · Dal rilascio trova il ciclo UAT, confronta le revisioni e apri un difetto dal passo fallito.
8. [Rischi, incidenti e conformità](08-rischi-conformita.md) · Classifica un incidente, prova la soglia e risali alla prova di un controllo.
9. [Architettura: catalogo, dipendenze e diagrammi](09-architettura.md) · Controlla copertura e dipendenze, genera il C4 e confronta una variante con il catalogo.
10. [Documenti e conoscenza](10-documenti.md) · Scrivi in privato, condividi, cerca, esporta in PDF o DOCX e verifica le letture.
11. [Amministrazione: persone, ruoli e processi](11-amministrazione.md) · Verifica ruoli, firme e regole. Simula il portale e torna al profilo Admin.
12. [Un anno di lavoro: l'esempio Voltaria](12-esempio-voltaria.md) · Segui quindici richieste per 9,5 milioni di euro fino al rilascio e al collaudo.
13. [Discovery e Vision](13-discovery.md) · Dalle interviste a due Demand, uno approvato e uno sospeso.

## Per seguire i passi sul proprio computer

Le guide usano l'organizzazione di esempio «Demo S.p.A.», che l'immagine demo contiene già:

```bash
docker run -d --name regia-demo -p 8080:8080 ghcr.io/ivseb/regia:demo
```

Si entra da <http://localhost:8080>. Le persone dell'esempio hanno tutte l'indirizzo `<nome>@demo.test` (per esempio `dm@demo.test` per il demand manager, `sponsor@demo.test` per lo sponsor) e la password pubblica della demo, scritta nel [README](../../README.it.md#provarlo). Ogni capitolo dice con chi entrare.

## Come sono fatti i video

I video non sono registrati a mano: uno script usa l'interfaccia sui dati di esempio e la riprende, in italiano e in inglese. Quando l'interfaccia cambia si rigenerano. Come si fa è scritto in [`web/guide/LEGGIMI.md`](../../web/guide/LEGGIMI.md).
