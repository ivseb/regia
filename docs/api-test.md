# API dei test automatici

La pipeline manda a Regia i risultati dei test automatici nel formato **JUnit XML**: quello di Surefire e Gradle (Java), Jest e Vitest (JavaScript), pytest, .NET e molti altri. Ogni test diventa un caso automatico con la sua storia, e con il numero di change entra nella certificazione del rilascio e nel gate. Come si usano poi in Regia: [Gestione dei test](test-management.md#test-automatici-da-junit). Token e regole comuni: [API per le integrazioni](api.md).

## `POST /api/v1/testing/junit`

- **Permesso:** `devsecops.write` (il ruolo «Pipeline») oppure `testing.execute` («Eseguire i test»).
- **Corpo:** il file XML così com'è, con `Content-Type: application/xml`. Si può comprimere con `Content-Encoding: gzip`. Al massimo 32 MB (64 MB decompressi) e 5000 test per file.
- **Parametri nell'indirizzo:**

| Parametro | Obbligatorio | Cosa |
|---|---|---|
| `application` | sì | l'applicazione del catalogo: codice (`ORD`), chiave (`APP-12`) o id |
| `version` | no | la versione provata |
| `environment` | no | l'ambiente (`ci`, `staging`…) |
| `change` | no | il numero di change: lega i test alla certificazione e al gate |
| `cycle` | no | il nome del ciclo; senza, «Automatici · versione · ambiente» |
| `space` | no | lo spazio di lavoro dei casi nuovi; senza, quello scelto in configurazione o quello dei casi già esistenti |

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/testing/junit?application=ORD&version=$VERSION&environment=ci&change=$CHANGE" \
  -H "Authorization: Bearer $REGIA_TOKEN" \
  -H 'Content-Type: application/xml' \
  --data-binary @target/surefire-reports/TEST-risultati.xml
```

Più file? Uniscili sotto un solo `<testsuites>`, oppure manda una chiamata per file con lo stesso `cycle`.

**Risposta** `202`:

```json
{"cycle": {"id": "…", "name": "Automatici · 2.4.0 · ci", "version": "2.4.0", "environment": "ci",
           "change_number": "CHG0045120", "application": "ORD"},
 "tests": 412, "passed": 409, "failed": 2, "skipped": 1, "cases_created": 3, "duplicate": false}
```

- Ogni test ha un identificativo `classname.name` (`it.azienda.OrdiniTest.creaOrdine`). La prima volta nasce il caso, nella cartella «Automatici / nome della suite».
- Ogni test diventa un'**esecuzione** nel ciclo. `<failure>` o `<error>` è un fallimento, con il messaggio nella storia del caso; `<skipped>` è «non applicabile».
- Lo stesso file mandato di nuovo non crea niente: `"duplicate": true`.

## Errori tipici

| Risposta | Perché | Rimedio |
|---|---|---|
| `403` `auth.forbidden` | il token non ha `devsecops.write` né `testing.execute` | crea il token dal membro con il ruolo «Pipeline» |
| `415` `request.content_type` | manca `Content-Type: application/xml` | aggiungi l'intestazione |
| `422` `validation.testing.not_ready` | l'organizzazione non ha ancora i tipi della gestione dei test | chi gestisce l'istanza esegue `regia tenant provision --slug <organizzazione>` |
| `422` `validation.testing.junit` | il file non è un JUnit XML (la radice deve essere `<testsuites>` o `<testsuite>`) | controlla il percorso del file nel CI |
| `422` `validation.testing.junit_empty` | il file non ha test | il passo dei test non ha prodotto risultati |
| `422` `validation.testing.junit_too_many` | più di 5000 test | dividi il file |
| `422` `validation.testing.junit_space` | non c'è uno spazio di lavoro per i casi nuovi | passa `space=` o sceglilo nella configurazione dei test |
