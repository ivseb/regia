# Servizi esterni

Il modulo `externals` censisce i servizi di terzi usati dalle applicazioni di un’organizzazione. Un servizio può essere dichiarato da una persona o rilevato da una pipeline. Le due fonti restano distinte, così un invio della pipeline non cancella le dichiarazioni manuali.

## Da dove entrano i dati

- [Architettura](../../api/externals/routes.go) espone `/api/v1/external-services`. La pagina legge il censimento con `GET`, anche filtrato per `application`. Per inserire o modificare una scheda segui `Create` e `Update` in [write.go](write.go). `Use` aggiunge o rimuove il collegamento dichiarato fra applicazione e servizio.
- [DevSecOps](../../api/devsecops/external_services.go) riceve i rilevamenti con `POST /api/v1/devsecops/external-services`. [found.go](found.go) registra gli indirizzi osservati per componente e ambiente. Solo un elenco con `complete: true` segnala che gli indirizzi assenti non sono più rilevati. [addresses.go](addresses.go) normalizza i nomi e cerca la corrispondenza più specifica.
- I contratti HTTP sono in [externals.json](../../../docs/openapi/externals.json) e [devsecops.json](../../../docs/openapi/devsecops.json). Il client web del censimento è [externalsApi.ts](../../../web/src/api/externalsApi.ts).

## Permessi e decisioni

[`manages`](types.go) riconosce chi gestisce il censimento tramite `architecture.write`, `devsecops.admin`, `devsecops.vuln` o `tenant.admin`. Anche chi guida un team può dichiarare un servizio indicando almeno una delle proprie applicazioni. [list.go](list.go) limita le schede visibili, verifica l’accesso al registro dei fornitori e calcola le azioni disponibili. In scrittura `lock` blocca la scheda e ricontrolla i diritti di modifica.

[gaps.go](gaps.go) calcola lo stato a partire da utilizzi, accordi, dati trattati e decisioni precedenti. Per esempio, un servizio ritirato che la pipeline rileva di nuovo richiede una verifica. [steps.go](steps.go) gestisce le decisioni inviate a `POST /api/v1/external-services/{id}/steps`, incluse l’unione di due schede e l’accettazione motivata di ciò che manca.

## Dati e prove

Le query di [lettura](internal/externalsql/services.sql) e [scrittura](internal/externalsql/write.sql) usano la transazione dell’organizzazione. `external_services` contiene le schede, `external_service_uses` gli utilizzi dichiarati e `external_service_sightings` i rilevamenti. Per rigenerare il codice sqlc segui la [guida alle query tipizzate](../../../docs/schema.md#query-tipizzate) con il pacchetto `externalsql`.

Dalla radice del progetto esegui la prova pertinente. [TestAssess](externals_test.go) copre gli stati e le informazioni mancanti. [TestExternalServices](../../itest/external_services_test.go) attraversa le API e il database.

```bash
go test ./internal/modules/externals -run '^TestAssess$'
go test -tags devtools ./internal/itest -count=1 -run '^TestExternalServices$'
```
