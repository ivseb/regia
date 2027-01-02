# API DevSecOps per le pipeline

Come una pipeline qualunque (Jenkins, GitLab CI, Azure DevOps, GitHub Actions, script fatti in casa) invia a Regia i suoi risultati. Regia **non** esegue build né scansioni: riceve ciò che la pipeline produce già e lo collega ad applicazioni, richieste e requisiti.

Qui ci sono solo le rotte pensate per la pipeline e per gli strumenti del CI. L'indice di tutte le API per le integrazioni, con i token, i ruoli macchina e gli errori comuni, è in [API per le integrazioni](api.md). Una pipeline pronta da copiare, anche con il workflow riusabile, è in [Pipeline di CI](pipeline-integration.md).

## 1. Il token

1. Crea un membro tecnico (per esempio `ci@azienda.it`) con il ruolo **Pipeline** (i permessi `devsecops.write` e `devsecops.gate`), oppure usa il tuo profilo. Come si fa: [Il token API](api.md#il-token-api).
2. Da **Profilo → Token API** crea un token con il permesso «Inviare i dati delle pipeline» (`devsecops.write`) e, se la pipeline chiede il gate di rilascio, anche «Chiedere il gate di rilascio» (`devsecops.gate`). Durata massima 365 giorni.
3. Salvalo nei segreti della piattaforma di CI, per esempio `REGIA_TOKEN`, insieme all'indirizzo `REGIA_URL`.

### La chiave di una sola applicazione

Per collegare un'applicazione non serve un membro tecnico. In **Configurazione → Collegamenti delle pipeline → Collega un'applicazione** chi ne risponde (referente, sostituto o capo del team) o chi configura DevSecOps crea una chiave che comincia con `myk_`. Si usa come un token (`Authorization: Bearer`), ma:

- scrive soltanto per la sua applicazione: `application` si può omettere, e se nomina un'altra applicazione la risposta è 422 `validation.devsecops.key_other_app`. Il nome di un servizio che esiste già e non è di quell'applicazione dà 422 `validation.devsecops.key_service_taken`;
- apre soltanto gli invii: `branches`, `check-runs`, `commits`, `dependency-updates`, `deployments`, `findings`, `gate`, `releases`, `sboms`, `vuln-reports` e lo stato di un'azione avviata da Regia. Tutto il resto, letture comprese, dà 403 `auth.pipeline_key_only`;
- vale 90, 180 o 365 giorni. Al massimo cinque chiavi valide per applicazione, si vedono una volta sola e si tolgono dalla stessa pagina;
- resta valida se chi l'ha creata cambia ruolo o lascia l'azienda: è dell'applicazione, non della persona.

Come ogni pipeline, può citare il numero di una change o i codici degli elementi nei commit.

### Il token di una persona o di un membro tecnico

Vale solo nel tenant in cui è stato creato. Ogni invio finisce nel registro di audit con l'id del token.

## 2. Regole comuni

- `POST` con `Content-Type: application/json` e `Authorization: Bearer myt_…`.
- Ogni corpo ha `"format": "regia.devsecops/v1"`; gli altri campi sono quelli del contratto (`internal/modules/devsecops/contract/contract.go`). I campi sconosciuti si ignorano: una pipeline più nuova non si rompe su un Regia più vecchio.
- Il servizio si indica sempre con `service`: `{"name", "repository", "provider", "url", "application"}`. `name` è univoco nel tenant; `application` è il **codice** dell'applicazione nel catalogo (es. `API-CLI`) o la sua chiave (es. `ARC-5`). Basta indicarlo una volta: poi `{"name": "clienti-api"}` è sufficiente. Un'associazione fatta da Configurazione → DevSecOps prevale su quella dichiarata.
- Limite: 32 MB per invio, anche compresso con `Content-Encoding: gzip` (64 MB decompressi).
- Le date sono RFC 3339 (`2026-11-24T10:00:00Z`). Ometterle vuol dire «adesso», ma rende l'invio non ripetibile: meglio indicarle.
- **Idempotenza:** lo stesso oggetto inviato due volte non crea duplicati. Risposta `202` se l'invio ha cambiato qualcosa, `200` se era già stato ricevuto identico. Il corpo è un riepilogo:

```json
{"format": "regia.devsecops/v1", "result": {"kind": "release", "id": "…", "service": "clienti-api", "environment": "prod",
 "production": true, "created": true, "changed": true, "change": "CHG0045120", "request": "DEM-12",
 "verified_requirements": [{"requirement": "DEM-31", "impact": "DEM-9", "check": "secret_scan"}], "summary": "clienti-api 5.3.1 in prod"}}
```

- Errori in formato RFC 9457 (`application/problem+json`): `401` token mancante o non valido, `403` permesso mancante (o token di sola lettura), `422` dati non validi (`field` indica quale), `413` invio troppo grande.

## 3. Gli invii

### Prova di collegamento

`POST /api/v1/devsecops/pipeline-checks` richiede `devsecops.write`. Con una sessione amministrativa puoi convalidare gli stessi dati, ottenendo `validated=true` e `recorded=false`. Soltanto l’invio con il token del runner registra una ricevuta. Vedi la [guida al pilota CVE](cve-adoption.md).

```json
{"format":"regia.devsecops/v1","service":{"name":"ordini-api","repository":"shop/ordini"},"environment":"pre","version":"2.3.0"}
```

Il nome del servizio è univoco nell’organizzazione. Per due servizi nello stesso repository invia una prova per nome. Applicazione facoltativa. Ambiente e versione vanno passati insieme oppure omessi. Una mappatura incompatibile restituisce 422. La risposta 200 riporta nome, repository, applicazione dichiarata, ambiente, versione e ora della prova. `GET /api/v1/devsecops/pipeline-checks` restituisce fino a 100 ricevute recenti, una per servizio, con `element.read`. Le prove sono separate dalle installazioni e dalle scansioni. Il catalogo viene popolato con un invio effettivo.

Per `check-runs` conserva commit, `run_id` e orario originario. Un reinvio identico o precedente all’esito già registrato dello stesso controllo completato restituisce 200 con `changed=false`. Una correzione a parità di orario può modificare l’esito. La procedura di recupero richiede il confronto con la sorgente anche se il primo reinvio è stato accettato.

### Servizio — `POST /api/v1/devsecops/services`

Facoltativo: i servizi si creano da soli al primo dato. Serve per censire un repository prima che arrivi sulla pipeline.

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/services" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d '{"format":"regia.devsecops/v1","name":"clienti-api","repository":"digitale/clienti-api","provider":"github",
       "url":"https://git.azienda.it/digitale/clienti-api","application":"API-CLI"}'
```

### Archivia o ripristina un servizio — `PATCH /api/v1/devsecops/services/{id}`

Per togliere un servizio che non esiste più (nato da un nome sbagliato o da un repository dismesso). Serve chi può configurare DevSecOps, non il token della pipeline. Corpo: `{"archived": true, "note": "dismesso a novembre"}` (la nota è facoltativa); `{"archived": false}` ripristina; `{"application": "API-CLI"}` associa all'applicazione (si possono combinare).

Archiviare non cancella nulla: il servizio sparisce dagli elenchi e dai conteggi correnti (matrice degli ambienti, vulnerabilità aperte, aggiornamenti delle dipendenze, azioni consentite, pipeline, aderenza, campagne, contesto dell'applicazione) e non si possono avviare azioni su di lui; rilasci, deploy, DORA e audit restano com'erano. Se la pipeline continua a inviare dati per quel nome, Regia li accetta e li registra come prima, ma il servizio **resta archiviato**: si ripristina solo a mano, e in Configurazione l'ultimo invio (`last_seen_at`) mostra che sta ancora scrivendo. Archiviazione e ripristino vanno nel registro di audit (`devsecops.service.archive`, `devsecops.service.restore`).

### Inventario dichiarato — `POST /api/v1/devsecops/service-inventories`

Per i repository che non producono un artefatto ma **gestiscono molti servizi**, spesso di terze parti: un repository infrastrutturale, GitOps, un monorepo di deploy. La pipeline manda ogni volta l'elenco **completo** dei servizi che il repository gestisce, e Regia lo tiene allineato:

```json
{"format": "regia.devsecops/v1", "source": "casa-infra",
 "services": [{"name": "casa-gitea", "repository": "casa/casa-infra"}, {"name": "casa-traefik", "repository": "casa/casa-infra"}]}
```

- un servizio nuovo compare;
- un servizio di quella fonte (`source`) che non è più nell'elenco si **archivia da solo**, con la nota «Non è più dichiarato nell'inventario»;
- un servizio che torna nell'elenco si ripristina, con il suo storico;
- con `"create_applications": true` ogni servizio diventa anche **un'applicazione del catalogo** (vedi sotto).

Regia tocca solo i servizi di quella fonte, mai gli altri, e non ripristina ciò che è stato archiviato a mano. Un elenco vuoto è rifiutato (422): quasi sempre è una pipeline che ha letto male, e archivierebbe tutto. La risposta dice che cosa è cambiato: `{"declared": 2, "created": [...], "restored": [...], "archived": [...]}`. Con regia-ci: `regia-ci inventory --source casa-infra --file elenco.txt` (un servizio per riga). SBOM e vulnerabilità di ogni servizio si inviano come sempre, per esempio con `regia-ci scan --sbom app.cdx.json --service casa-gitea --version-id 28.4.0` se la SBOM è un elenco di versioni dichiarate.

#### Applicazioni create dall'inventario

Il software di terze parti installato in casa (Gitea, Traefik, Frigate...) non ha un'applicazione nel catalogo, e senza finisce in fondo alle viste. Con `create_applications` l'inventario le crea:

```json
{"format": "regia.devsecops/v1", "source": "casa-infra", "create_applications": true, "origin": "third_party",
 "services": [{"name": "casa-gitea", "application": "GITEA", "application_name": "Gitea"}, {"name": "casa-traefik"}]}
```

- `create_applications` (predefinito falso): ogni servizio si associa a un'applicazione e, se non c'è, la crea. `origin`: `third_party` (predefinita con `create_applications`) o `internal`; vale per le applicazioni create, mai per quelle che già esistono.
- Per ogni servizio `application` è il **codice** dell'applicazione e `application_name` il suo titolo; mancanti, valgono entrambi il nome del servizio. Un'applicazione con quel codice (o quella chiave: `ARC-5`) già in catalogo si usa così com'è, senza cambiarne origine né altro; altrimenti si crea con ciclo di vita `run` (fase «In produzione»), nello stesso spazio e con lo stesso processo delle altre. Il token della pipeline (`devsecops.write`) non può creare applicazioni per nessun'altra via.
- Un servizio che una persona ha associato a mano a un'applicazione dall'interfaccia resta lì: l'inventario non la sposta e non ne crea un'altra.
- Regia ricorda quali applicazioni ha creato l'inventario (`ext_application.inventory_source`). Quando un servizio sparisce dall'elenco e l'applicazione **creata dall'inventario** non ha più servizi attivi, passa a ciclo di vita `retired`; quando un servizio torna, torna `run`. Le applicazioni che non ha creato l'inventario non si toccano mai. Un'applicazione `retired` esce dalla verifica di aderenza della pipeline e dall'elenco «senza dati» di «Ambienti»; resta nel catalogo, con la sua storia.
- La risposta aggiunge `applications_created`, `applications_retired` e `applications_restored` (i titoli). Nell'audit: `devsecops.application.create`, `devsecops.application.retire`, `devsecops.application.restore`.
- `POST vuln/results/preview` legge uno o più fogli Excel di Checkmarx (multipart, campo `file`, al massimo 10 file e 40 MB) e dice quali progetti contengono e dove andrebbero, senza scrivere. `POST vuln/results` li importa: stessi file più `choices`, un elenco JSON di `{project, branch, service, application}`. Serve il permesso di chi fa sicurezza; per creare una parte nuova serve anche quello di configurare DevSecOps.
- Le viste (`env-matrix`, `vuln/dashboard`, `vuln/items`, `vuln/by-env`, `vuln/cves`) accettano `origin=third_party` o `origin=internal` (vuoto: tutte; le vulnerabilità senza applicazione contano come `internal`). Il cruscotto aggiunge `kpis.third_party_open`, le vulnerabilità da correggere di applicazioni di terze parti.

Con regia-ci: `regia-ci inventory --source casa-infra --file elenco.txt --create-applications [--origin third_party]`. Nel file, colonne separate da tab: 1ª nome del servizio; 2ª e 3ª (versione, numero di componenti) ignorate; 4ª titolo dell'applicazione; 5ª codice dell'applicazione (le ultime due facoltative).

### Esito dei controlli — `POST /api/v1/devsecops/check-runs`

Uno per commit ed esecuzione (`run_id`). `mode`: `off`, `warn`, `block`; `outcome`: `passed`, `failed`, `skipped`, `running`, `not_run`. Un controllo bloccante fallito ma saltato da una persona ha `skip`.

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/check-runs" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d "{\"format\":\"regia.devsecops/v1\",\"service\":{\"name\":\"clienti-api\",\"application\":\"API-CLI\"},
       \"commit\":\"$GIT_COMMIT\",\"ref\":\"main\",\"run_id\":\"$BUILD_ID\",\"url\":\"$BUILD_URL\",\"verdict\":\"passed\",
       \"at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",
       \"checks\":[{\"name\":\"test\",\"mode\":\"block\",\"outcome\":\"passed\"},
                   {\"name\":\"secrets\",\"mode\":\"block\",\"outcome\":\"passed\"},
                   {\"name\":\"cves\",\"mode\":\"block\",\"outcome\":\"passed\"},
                   {\"name\":\"image\",\"mode\":\"block\",\"outcome\":\"failed\",\"skip\":{\"by\":\"m.rossi\",\"reason\":\"immagine base senza correzione\"}}]}"
```

Se `verdict` manca, si calcola: `failed` se un controllo `block` è fallito senza eccezione.

Campi facoltativi, per la pagina **Sviluppo**:
- `status`: `queued`, `running` o `completed` (il predefinito). Finché l'esecuzione non è finita non c'è un verdetto: non conta per il gate né per le metriche.
- `checks[].stage`: il nome della fase come la chiama la pipeline («Prove», «Collaudo automatico»). Le fasi si vedono nell'ordine in cui arrivano.
- `target` e `pull_request`: il ramo di destinazione e il numero della pull request.

### Rami e pull request — `POST /api/v1/devsecops/branches`

I rami su cui si lavora. Uno per servizio e `ref`: lo stesso ramo inviato di nuovo si aggiorna. Con i connettori GitHub e Gitea arrivano da soli; GitLab e gli altri sistemi li mandano dalla pipeline.

- `kind`: `branch` o `pull_request`. `number`, `title` e `url` valgono per una pull request.
- `target`: la destinazione. È il termine di paragone delle vulnerabilità.
- `state`: `open`, `draft`, `merged`, `closed`, `deleted`.
- `origin`: `person` o `bot`. L'autore non si manda: si seguono i rami, non le persone.
- `default`: è il ramo principale. `environment`: l'ambiente che il ramo alimenta. Questi rami restano in vista anche da fermi.
- `ahead` e `behind`: i commit avanti e indietro rispetto alla destinazione.
- `at`: l'ultima attività.

Con `"complete": true` l'elenco è intero, e i rami che mancano si considerano chiusi.

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/branches" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d '{"format":"regia.devsecops/v1","service":{"name":"clienti-api"},
       "items":[{"ref":"feature/ricerca","kind":"pull_request","number":214,"title":"Ricerca dei clienti","target":"develop",
                 "state":"open","origin":"person","ahead":12,"at":"2026-12-07T15:40:00Z"}]}'
```

### Servizi esterni — `POST /api/v1/devsecops/external-services`

Gli indirizzi di servizi non nostri trovati in una parte di un'applicazione. Quelli che Regia non conosce entrano in **Servizi esterni**, da descrivere; quelli già noti si riconoscono dall'indirizzo, anche se è un sottodominio.

- `items[].address`: il nome del server, per esempio `login.esempio.com`. Percorsi e parametri si scartano: possono contenere dati.
- `items[].way`: `call` se l'applicazione lo chiama, `page` se il suo codice gira nelle pagine. Facoltativo.
- `environment`: dove è stato trovato. Senza, vale la build.

Con `"complete": true` l'elenco è intero per quella parte e quell'ambiente: gli indirizzi che mancano risultano tolti.

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/external-services" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d '{"format":"regia.devsecops/v1","service":{"name":"clienti-web"},"environment":"staging","complete":true,
       "items":[{"address":"login.esempio.com","way":"call"},{"address":"cdn.esempio.net","way":"page"}]}'
```

### Segreti e rilievi nel codice — `POST /api/v1/devsecops/findings`

Ciò che un'analisi trova e che non riguarda una libreria. `category`: `secret`, `code`, `config`, `license`. Il risultato va in `report` (un file **SARIF** 2.1.0) oppure in `findings`, un elenco semplice con `rule`, `severity`, `file`, `line`, `summary` e `url`.

Ogni invio è il quadro completo di quella categoria per quel ramo (`branch`) o quella versione (`version`): ciò che non c'è più si chiude da solo. **Il valore di un segreto non si manda e non si conserva mai**: Regia tiene la regola, il file e la riga.

Per ogni rilievo di `findings` si possono aggiungere, tutti facoltativi:

- `validity`: per un segreto, `valid` se funziona ancora, `invalid` se non funziona più, `unknown` se non si sa. In un file SARIF si legge da `properties.validationStatus`.
- `expected` e `actual`: per una configurazione, che cosa ci dovrebbe essere e che cosa c'è.
- `platform` (Dockerfile, Terraform, Kubernetes) e `group`, l'argomento della regola.
- `tool_state`: che cosa ne ha deciso chi usa lo strumento, per esempio `not_exploitable`. Regia lo mostra ma non chiude niente da sola: la decisione si prende in Regia.
- `fingerprint`: un identificativo che resta uguale se la riga si sposta.

In `report` va bene anche il **JSON di KICS** così com'è: dice atteso e attuale, che nel suo SARIF non ci sono.

```bash
jq -n --slurpfile r risultati.sarif '{format:"regia.devsecops/v1", service:{name:"clienti-api"}, category:"secret", branch:"main",
  scanned_at:(now|todate), report:$r[0]}' \
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/findings" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-
```

### Percorso — `POST /api/v1/devsecops/lifecycles`

Le tappe di un servizio, dal ramo alla produzione, con i nomi di chi lo gestisce. Di solito non serve: Regia le ricava da rami, ambienti e rilasci. Serve quando un passaggio non lascia traccia, come l'approvazione di uno store. `stages[].kind`: `branch`, `environment`, `approval`, `release`; `ref` è il ramo o l'ambiente.

```json
{"format": "regia.devsecops/v1", "service": {"name": "app-clienti"},
 "stages": [{"name": "main", "kind": "branch", "ref": "main"}, {"name": "Prova interna", "kind": "environment", "ref": "prova-interna"},
            {"name": "Approvazione dello store", "kind": "approval"}, {"name": "Store", "kind": "environment", "ref": "store"}]}
```

### SBOM — `POST /api/v1/devsecops/sboms`

Il documento CycloneDX (JSON, 1.4-1.6) o SPDX (JSON, 2.2-2.3) va in `document` così com'è; il formato si riconosce da solo (o `"sbom_format": "cyclonedx" | "spdx"`). Si tengono purl, nome, versione, licenza e ambito dichiarato dei componenti e, se il documento li riporta, le dipendenze (CycloneDX `dependencies`, SPDX `relationships`), non il documento. Le dipendenze permettono a Regia di dire se un pacchetto vulnerabile è diretto o transitivo e chi lo porta: senza, il percorso risulta «non disponibile» (gli SBOM ricevuti prima di questa funzione non le hanno: basta rimandarli). Senza `version` serve il `digest` di un artefatto già rilasciato.

```bash
syft "$IMAGE" -o cyclonedx-json > sbom.cdx.json
jq -n --slurpfile doc sbom.cdx.json --arg v "$VERSION" --arg d "$DIGEST" \
  '{format:"regia.devsecops/v1", service:{name:"clienti-api"}, version:$v, digest:$d, document:$doc[0]}' \
| gzip | curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/sboms" \
  -H 'Content-Type: application/json' -H 'Content-Encoding: gzip' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-
```

### Vulnerabilità — `POST /api/v1/devsecops/vuln-reports`

Due modi:
- `report`: l'output JSON di **grype** (`-o json`) o di **trivy** (`--format json`) così com'è;
- `vulnerabilities`: l'elenco del contratto (`id`, `aliases`, `package`, `purl`, `version`, `fixed_in`, `severity`, `layer`: `image` o `app`; facoltativi `url` dell'avviso e `summary`, il titolo o riassunto dell'avviso che Regia mostra nel triage).

Le **immagini di base** si possono analizzare a parte e mandare insieme, in `base_images`: per ognuna `image` (`node:24-alpine`), `file` (il Dockerfile che la usa) e `report` oppure `vulnerabilities`. Così Regia dice quali problemi si chiudono aggiornando l'immagine e non il codice. Se `report` comprende già l'immagine costruita, aggiungi `"includes_image": true`: ciò che la costruzione ha già aggiornato non si conta. Chi manda l'elenco del contratto può scrivere `image` e `image_file` su ogni vulnerabilità.

L'analisi di un ramo (develop, release/1.4, una pull request) porta anche `branch`: Regia la confronta con la destinazione e in **Sviluppo** dice quante vulnerabilità il ramo porta o chiude, senza scadenze e senza contarle negli ambienti. Nella scheda dell'applicazione compaiono solo i rami duraturi (predefiniti: `main`, `master`, `develop`, `release/*`, `hotfix/*`; si cambiano in **Configurazione → DevSecOps**). Gli ambienti contano l'ultima analisi della versione che ci gira.

L'analisi che sa in quale ambiente gira la versione (per esempio quella periodica della produzione) può dirlo con `environment`. Se Regia non ha mai visto deploy del servizio in quell'ambiente, l'analisi fa da dichiarazione: la versione risulta in quell'ambiente. Se li ha visti, valgono i deploy e `environment` non sposta nulla. Il nome si confronta anche con gli alias dell'ambiente (`production` per `prod`), e un ambiente segnato «da ignorare» (per esempio `github-pages`) non conta.

Una vulnerabilità vale una volta per servizio e componente, qualunque sia lo scanner; un GHSA con una CVE correlata vale come la CVE. Il controllo giornaliero della versione in produzione si invia allo stesso modo: diventa «CVE di oggi».

```bash
grype "$IMAGE" -o json > grype.json
jq -n --slurpfile r grype.json --arg v "$VERSION" --arg d "$DIGEST" \
  '{format:"regia.devsecops/v1", service:{name:"clienti-api"}, version:$v, digest:$d, scanner:"grype",
    scanned_at:(now|todate), report:$r[0]}' \
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/vuln-reports" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-
```

### Rilascio — `POST /api/v1/devsecops/releases`

Il registro del rilascio in un ambiente (di solito la produzione). Uno per servizio, ambiente e versione: lo stesso rilascio inviato di nuovo aggiorna la riga. Crea anche il deploy nell'ambiente.

Per dichiarare il contenuto della versione usa il campo facoltativo `"included_keys": ["WEB-23", "WEB-41"]` nel messaggio di rilascio. La distinta deve essere completa e può contenere fino a 500 chiavi. Con `[]` dichiari una distinta vuota. Se il contenuto è ignoto ometti il campo. Le chiavi nei commit restano indicazioni da verificare. Per interpretare la consegna vedi [Rilasci](releases.md).

`environment` è facoltativo. Senza, la versione è solo **pubblicata**: Regia la registra e non crea né l'ambiente né il deploy. Quando poi arriva un deploy di quella versione, o lo stesso rilascio con l'ambiente, risulta installata lì. Fino a questa versione un rilascio senza ambiente finiva in produzione: se la tua pipeline ci contava, ora deve scrivere `"environment": "prod"`.

- `change_number`: il numero di change. Si collega alla richiesta di Regia se coincide con una chiave (`DEM-12`) o con il campo della richiesta scelto in Configurazione → DevSecOps.
- `change_aliases`: numeri provvisori dello stesso change; il change con quel numero prende il numero definitivo e il provvisorio resta come alias.
- `change_provisional`: il numero è provvisorio. La pagina Rilasci lo dice, finché non arriva quello definitivo con il provvisorio in `change_aliases`.
- `state`: `candidate`, `approved`, `published` (il predefinito) o `withdrawn`. Una versione candidata o approvata non è ancora uscita: si vede nel rilascio che si prepara e non conta nelle metriche.
- `planned_for`: quando è previsto l'arrivo in produzione.
- `cves_at_release`: i conteggi al momento del rilascio (altrimenti valgono quelli del primo report della versione). Conta ogni CVE una volta, anche se sta in più pacchetti: è così che conta Regia quando la confronta con oggi.
- `checks`: gli esiti dei controlli del commit rilasciato (altrimenti l'ultimo esito ricevuto per `commit`).

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/releases" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d "{\"format\":\"regia.devsecops/v1\",\"service\":{\"name\":\"clienti-api\",\"application\":\"API-CLI\"},
       \"version\":\"$VERSION\",\"commit\":\"$GIT_COMMIT\",\"image\":\"$IMAGE\",\"digest\":\"$DIGEST\",\"environment\":\"prod\",
       \"change_number\":\"$CHANGE\",\"requested_by\":\"$REQUESTER\",\"approved_by\":\"$APPROVER\",
       \"approved_at\":\"$APPROVED_AT\",\"release_url\":\"$RELEASE_URL\",\"at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\",
       \"cves_at_release\":{\"critical\":0,\"high\":1,\"medium\":4,\"low\":2,\"fixable_critical\":0,\"fixable_high\":0}}"
```

**Requisiti verificati dall'evidenza.** Un requisito con criterio «da evidenza» e una chiave di controllo si verifica da solo quando arriva un rilascio dell'applicazione con quel controllo in `block` superato senza eccezioni. La chiave può essere il nome del controllo (`secrets`), `release.<nome>` (`release.secrets`) o una chiave del catalogo di partenza: `secret_scan` (= `secrets`) e `sca_block` (= `cves`, `sca`, `dependencies`). Per i controlli delle vulnerabilità (`cves`, `sca`, `dependencies`, `vulnerabilities`, `image`) serve anche zero CVE critiche o alte correggibili in `cves_at_release`, se dichiarate. Se il change è collegato a una richiesta si verificano gli impatti di quella richiesta, altrimenti tutti gli impatti aperti dell'applicazione. Le verifiche sono firmate (metodo `automatic`, raccoglitore `devsecops`) e il riepilogo le elenca in `verified_requirements`.

### Deploy — `POST /api/v1/devsecops/deployments`

Una versione in esecuzione (o tentata) in un ambiente. Con `external_ref` (es. l'id della sincronizzazione di Argo CD) gli aggiornamenti di stato dello stesso deploy aggiornano la riga; senza, il deploy è identificato da servizio, ambiente, versione e istante. `status`: `running`, `succeeded`, `failed`, `rolled_back`, `waiting`, `removed`.

- `waiting`: la versione è approvata e non ancora installata. L'ambiente continua a mostrare quella che gira, e accanto quella che aspetta. `note` dice che cosa si aspetta.
- `removed`: in quell'ambiente la versione non gira più.

Un deploy riuscito crea l'**installazione** del servizio in quell'ambiente, o ne cambia la versione. Campi facoltativi:
- `url`: l'indirizzo a cui risponde. Se sono più d'uno, `addresses`: un elenco di `{"url": "…", "exposure": "…"}`.
- `exposure`: chi lo raggiunge, `internet`, `restricted` (VPN o accesso), `internal` o `isolated`. `platform`: il nome della piattaforma su cui gira; se Regia non la conosce, nasce con quel nome.
- `change_number`, `change_title`, `change_aliases`: il change che ha autorizzato l'arrivo in questo ambiente. Se la versione non era mai stata pubblicata, Regia la registra, così la certificazione del change la contiene.
- `requested_by`, `approved_by`, `approved_at`: chi l'ha chiesto e chi l'ha approvato.
- `health`: `healthy`, `degraded` o `unknown`, se chi installa lo sa.
- `temporary`, `branch`, `expires_at`: l'ambiente nasce da un ramo e si spegne. Ha una tabella sua e resta fuori dai numeri degli altri. Se il ramo si chiude o la scadenza passa e nessuno lo spegne, Regia lo segnala.

Indirizzi, esposizione e piattaforma si aggiornano a ogni deploy riuscito (`succeeded`). Regia li prende da sola, tranne quando deve decidere una persona, che lo trova in **Che cosa si raggiunge da Internet → Da completare**:
- contraddicono ciò che qualcuno ha scritto a mano;
- l'applicazione risulterebbe meno esposta di prima;
- passerebbe a una piattaforma con davanti una protezione che oggi non ha.

Un campo che manca non cancella niente. Un deploy più vecchio dell'ultimo arrivato non cambia questi dati. Se in Regia la piattaforma viene rinominata o unita a un'altra, il nome usato dalla pipeline continua a valere.

Se mancano, valgono il change e l'approvazione del rilascio della stessa versione: le pipeline che li inviano con il rilascio non devono cambiare nulla. Un aggiornamento di stato che non li ripete non li cancella.

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/deployments" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d "{\"format\":\"regia.devsecops/v1\",\"service\":{\"name\":\"clienti-api\"},\"environment\":\"staging\",
       \"version\":\"$VERSION\",\"status\":\"succeeded\",\"source\":\"gitops\",\"external_ref\":\"argocd/clienti-api-staging/$SYNC_ID\",
       \"at\":\"$(date -u +%Y-%m-%dT%H:%M:%SZ)\"}"
```

Gli ambienti si creano al primo utilizzo, con i nomi che arrivano; `prod` e `production` sono di produzione (configurabile). Regia propone il tipo dal nome (sviluppo, integrazione, collaudo, preproduzione, produzione) e in **Prepara → Ambienti e rami** si correggono tipo e ordine, si aggiungono alias (un deploy su `Production` finisce in `prod`) e si segnano «da ignorare» gli ambienti che non sono applicativi (`github-pages`): non compaiono nella matrice né nei numeri. La versione in produzione di un servizio è l'ultimo deploy riuscito (o in corso) in un ambiente di produzione.

### Commit — `POST /api/v1/devsecops/commits`

Per le pipeline senza connettore (Jenkins, Azure DevOps, Bitbucket…): i commit che citano la chiave di un elemento (`HL-12` nel messaggio o nel branch) si legano a quell'elemento, come fanno i connettori GitHub e Gitea. Da qui vengono il blocco «Codice» della scheda, gli elementi della pagina del rilascio, «In produzione dal…» e il lead time DORA dal primo commit. Vale anche la chiusura con le parole chiave (`fixes HL-12`), se è accesa ([Rilasci](releases.md)).

- `service`: il servizio, già registrato (con un rilascio, un controllo o `POST /services`); se è sconosciuto la risposta è 422.
- `commits`: al massimo 1000 per invio. Per ognuno `sha` e `at` sono obbligatori; poi `message` (messaggio intero), `branch`, `author` (nome, mai l'email), `url`, e per una pull request unita `source: "pull_request"` con `pr_number`.
- `files`, facoltativo: i file cambiati dal commit, al massimo 300, ognuno con `path` (obbligatorio), `status` (`added`, `modified`, `removed`, `renamed`) e le righe `additions` e `deletions`. Solo nomi e numeri, mai il contenuto. Si conservano per i commit legati a un elemento e servono alla [regressione per rischio](test-management.md#regressione-per-rischio); rimandare un commit già inviato aggiunge i file che mancano.
- I commit senza chiavi, o con chiavi di elementi che non esistono, si ignorano. Lo stesso commit inviato di nuovo non crea niente (200).

```bash
git log --since="$LAST_SENT" --format='%H%x1f%an%x1f%aI%x1f%B%x1e' |
  jq -R -s --arg s clienti-api 'split("\u001e") | map(select(length>1) | ltrimstr("\n") | split("\u001f")
    | {sha:.[0], author:.[1], at:.[2], message:.[3]}) | {format:"regia.devsecops/v1", service:{name:$s}, commits:.}' |
  curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/commits" \
    -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-
```

La risposta dice quanti commit sono arrivati e quanti collegamenti nuovi agli elementi sono nati.

### Correzione — `POST /api/v1/devsecops/fix-attempts`

Il resoconto di un tentativo di correzione delle vulnerabilità, mandato dallo strumento che la prepara (il correttore del CI, Renovate, una persona). Regia non rifà il lavoro: applica la **politica delle correzioni** (Configurazione → Regole delle vulnerabilità) e dà un verdetto **verde**, **giallo** o **rosso** con i motivi. Il giallo e il rosso aspettano una firma, e finché manca il gate di rilascio (§ 4 bis, regola «Vulnerabilità») non lascia passare quella versione.

- `ref`: identifica il tentativo (il ramo o la pull request). Lo stesso `ref` dello stesso servizio aggiorna lo stesso tentativo: stato, versione, controlli, e il verdetto si ricalcola.
- `status`: `proposed`, `ready`, `merged` (unita al ramo principale), `released`, `failed`, `abandoned`. Una correzione **ritirata** dall'interfaccia resta ritirata: il CI non la rimette in gioco.
- `base_version` (la versione in produzione da cui parte) e `version` (quella nuova). Servono al **ricontrollo**: quando arrivano la scansione e lo SBOM della nuova versione, Regia verifica che le CVE dichiarate corrette non ci siano più, che non ne siano comparse di critiche o alte, e che le librerie cambiate siano quelle dichiarate.
- `changes`: le librerie mosse, ognuna con `package`, `from`, `to`, `strategy` e, per le dipendenze indirette, `parent`. Strade: `lockfile` (dentro gli intervalli già dichiarati), `direct` (dipendenza diretta, stessa versione principale), `parent` (aggiornato il pacchetto che porta la dipendenza indiretta), `major` (nuova versione principale), `override` (forzata una dipendenza indiretta), `base_image`, `os_packages`, `remove`.
- `checks`: i controlli prima e dopo (`name`, `before`, `after`: `passed`, `failed`, `skipped`); `tests` e `coverage`: `{before, after}`; `code_changed`: `{files, lines}` del codice dell'applicazione oltre alle dipendenze.
- `fixed`: le CVE (o GHSA) che il tentativo dichiara di correggere; `remaining`: quelle che restano.
- `overrides`: le forzature presenti nei file **dopo** la correzione. Una forzatura che entra nel ramo principale apre un «override da togliere»; si chiude quando un resoconto successivo manda `overrides` senza quel pacchetto. Ometti il campo se non lo sai.
- Facoltativi: `engine`, `url`, `branch`, `summary`, `at`.

```bash
jq -n --arg v "$VERSION" --arg base "$PROD_VERSION" --arg ref "$CI_MERGE_REQUEST_IID" \
  '{format:"regia.devsecops/v1", service:{name:"clienti-api"}, ref:$ref, base_version:$base, version:$v, status:"ready",
    engine:"correttore", changes:[{package:"jackson-databind", from:"2.17.0", to:"2.17.2", strategy:"direct"}],
    checks:[{name:"test", before:"passed", after:"passed"}], tests:{before:412, after:414}, coverage:{before:78.4, after:78.6},
    fixed:["CVE-2026-41201"], overrides:[]}' \
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/fix-attempts" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-
```

Il riepilogo dice il numero della correzione e il verdetto («correzione FX-12 di clienti-api: pronta, verdetto verde»).

### Pacchetti da non toccare — `GET /api/v1/devsecops/fix-locks?repository=…`

Le librerie delle correzioni in corso (proposte, pronte, unite ma non ancora rilasciate) di un repository (o `service=`), e la regola pronta per Renovate: finché la correzione non è rilasciata, Renovate non apre altre pull request su quei pacchetti. Permesso `devsecops.write` o `element.read`.

```json
{"locks": [{"package": "path-to-regexp", "service": "pagamenti-gateway", "fix": "FX-3", "status": "proposed", "url": "…"}],
 "renovate": {"packageRules": [{"matchPackageNames": ["path-to-regexp"], "enabled": false, "description": "…"}]}}
```

### Configurazione di Renovate — `GET /api/v1/devsecops/renovate-config?repository=…`

Il `renovate.json` che Regia genera per un servizio (`repository=` o `service=`, il nome o l'id) dalla **politica di Renovate** (Configurazione → Regole delle vulnerabilità): giorni di stabilità e unione da sé secondo la criticità dell'applicazione, orari, raggruppamento, approvazione delle versioni principali, divieto degli override e, se attivo, il blocco dei pacchetti sotto correzione (gli stessi di `fix-locks`). A parità di politica, blocchi e [vincoli di compatibilità del repository](renovate-integration.md#vincoli-di-compatibilità-del-repository), il file è identico byte per byte e il CI può confrontarlo con quello del repository. Permesso `devsecops.write` o `element.read`.

Con `format=file` la risposta è il solo file, pronto da salvare; senza, un JSON con `service`, `application`, `criticality`, `path`, `config`, `locks` e `comparison` (il confronto con l'ultimo file del repository noto a Regia: `unknown`, `aligned`, `different`, `invalid`).

```bash
curl -fsS "$REGIA_URL/api/v1/devsecops/renovate-config?repository=pagamenti/gateway&format=file" \
  -H "Authorization: Bearer $REGIA_TOKEN" -o renovate.json.regia
diff -q renovate.json renovate.json.regia || echo "renovate.json diverso da quello di Regia"
```

Regia non scrive mai sul ramo principale: dove il repository è collegato a un connettore GitHub o Gitea, «Proponi la configurazione» nel dettaglio dell'applicazione apre un ramo `regia/renovate-…` e una pull request; altrove si copia il file. Guida completa: [Renovate](renovate-integration.md).

### Aggiornamenti delle dipendenze — `POST /api/v1/devsecops/dependency-updates`

Il contratto neutro per gli aggiornamenti aperti dal robot (Renovate, Dependabot o altro): uno step del CI, o il robot stesso dopo il suo giro, manda **l'elenco completo** delle pull request di aggiornamento ancora aperte di un servizio. Quelle che non compaiono più si considerano chiuse. Regia le mostra nel dettaglio dell'applicazione con da quanto tempo aspettano, e in rosso quelle che toccano un pacchetto bloccato da una correzione in corso o che introducono un override.

- `updates` (al massimo 300): ognuno con `ref` (obbligatorio: il ramo o il numero della pull request), `title`, `url`, `update_type` (`patch`, `minor`, `major`, `digest`, `pin`, `lockfile`, `other`), `state` (`open`, predefinito: c'è la pull request; `pending_approval`: il robot l'ha trovato e la apre solo quando qualcuno la chiede dal suo cruscotto, con `dependencyDashboardApproval` di Renovate; un valore diverso è rifiutato con 422), `opened_at`, `automerge`, `override` (la pull request aggiunge o cambia overrides/resolutions) e `packages` (`name`, `from`, `to`, `dep_type`). Un `dep_type` `overrides`, `resolutions` o `pnpm.overrides` conta come override anche senza il campo. `impact` (facoltativo) è il confronto tra l'immagine che gira e quella proposta, calcolato dalla pipeline: `closes`, `adds` e `remains` (le vulnerabilità che l'aggiornamento chiude, quelle che fa comparire e quelle che restano), ognuno con `critical`, `high`, `other` (interi tra 0 e 1.000.000, altrimenti 422), più `target` (il riferimento analizzato, per esempio l'immagine; al massimo 300 caratteri) e `analyzed_at` (se manca vale l'ora dell'invio). L'elenco è autorevole: una voce rimandata senza `impact` perde quello salvato. Regia lo mostra, per ogni aggiornamento, nella scheda del software di terze parti.
- `config` (facoltativo): `{path, content}` il file di configurazione del robot così com'è nel repository; Regia lo confronta con quello che genera.
- Facoltativi: `engine` (per esempio `renovate`), `at`.

```bash
jq -n --arg repo "$CI_PROJECT_PATH" --rawfile cfg renovate.json \
  '{format:"regia.devsecops/v1", service:{name:"pagamenti-gateway", repository:$repo}, engine:"renovate",
    config:{path:"renovate.json", content:$cfg},
    updates:[{ref:"renovate/jsonwebtoken-9.x", title:"Aggiorna jsonwebtoken alla 9.0.3", update_type:"patch",
              opened_at:"2026-12-01T03:00:00Z", packages:[{name:"jsonwebtoken", from:"9.0.2", to:"9.0.3"}]}]}' \
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/dependency-updates" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-
```

Per una voce `pending_approval` l'`url` è di solito l'issue del cruscotto del robot (Dependency Dashboard). Quando la pull request si apre basta rimandare la stessa voce (stesso `ref`) con `state: open`: resta lo stesso aggiornamento, con la data del primo avvistamento. Il riepilogo dice quanti aggiornamenti sono in attesa (compresi quelli da approvare, contati a parte), e quanti da guardare. Con regia-ci: `regia-ci updates --file aggiornamenti.json [--engine renovate] [--allow-empty]` (un array JSON di aggiornamenti; un array vuoto chiude tutti gli aperti e si invia solo con `--allow-empty`). In Regia si vedono nella vista **Aggiornamenti** della pagina Vulnerabilità e nella sezione Renovate del dettaglio dell'applicazione.

#### Senza job nel CI: le PR dei robot lette dai connettori

Se il repository è associato a un connettore GitHub o Gitea, lo step non serve: a ogni sincronizzazione (insieme ai commit) il connettore legge le pull request **aperte** (fino a 200: oltre, la lettura si salta con un avviso, per non chiudere per errore gli aggiornamenti che non si vedono) e tiene quelle di `renovate[bot]`, `dependabot[bot]` e degli autori in più dell'integrazione («Autori degli aggiornamenti», `update_authors`: su Gitea di solito l'utente del Renovate self-hosted). Da titolo, corpo e branch ricava i pacchetti (la tabella di Renovate, colonna «Type» compresa; le righe «Updates `x` from … to …» di Dependabot) e il tipo, confrontando le versioni da/a (altrimenti dal titolo: `digest`, `pin`, `lockfile`; `other` se non si capisce). Il `ref` è il nome del branch della pull request, lo stesso che manderebbe il CI: niente doppioni. Il connettore manda un elenco completo **per motore** (`renovate`, oppure `dependabot` se l'autore o il branch lo dicono) e chiude solo gli aggiornamenti dello stesso motore: quelli mandati dal CI con un altro `engine` restano aperti. Consegna solo quando l'insieme è cambiato dall'ultima volta (un'impronta nei cursori del repository), quindi il registro non si riempie a ogni giro; un errore nella lettura delle pull request è un avviso e non ferma il resto della sincronizzazione.

## 4. Uno step di pipeline completo

Al rilascio in produzione: SBOM, scansione, rilascio. Con `set -e` un errore di Regia ferma lo step: se Regia non deve fermare il rilascio, aggiungi `|| echo "Regia non raggiungibile"` alle chiamate.

```bash
set -euo pipefail
syft "$IMAGE" -o cyclonedx-json > sbom.cdx.json
grype "sbom:sbom.cdx.json" -o json > grype.json
post() { curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/$1" -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-; }
svc='{"name":"clienti-api","application":"API-CLI"}'
jq -n --argjson s "$svc" --slurpfile d sbom.cdx.json --arg v "$VERSION" \
  '{format:"regia.devsecops/v1", service:$s, version:$v, document:$d[0]}' | post sboms
jq -n --argjson s "$svc" --slurpfile r grype.json --arg v "$VERSION" \
  '{format:"regia.devsecops/v1", service:$s, version:$v, scanner:"grype", scanned_at:(now|todate), report:$r[0]}' | post vuln-reports
jq -n --argjson s "$svc" --arg v "$VERSION" --arg c "$GIT_COMMIT" --arg ch "$CHANGE" \
  '{format:"regia.devsecops/v1", service:$s, version:$v, commit:$c, environment:"prod", change_number:$ch, at:(now|todate)}' | post releases
```

Prima del rilascio la pipeline chiede il via libera al **gate di rilascio** (§ 4 bis). Esiste anche l'interrogazione più semplice dei soli requisiti (§ 4 quater).

## 4 bis. Il gate di rilascio

Prima del deploy la pipeline chiede a Regia se può rilasciare. Regia valuta le **regole dell'ambiente** (Configurazione → Gate di rilascio), registra la decisione (esito, motivi, audit, storia dell'applicazione e della richiesta) e risponde `pass`, `warn` o `fail` con i motivi leggibili e i link alle pagine.

- **Permesso:** `devsecops.gate`, solo nel ruolo di sistema «Pipeline» (e in un token creato apposta). Un token con il solo `devsecops.write` riceve `403`.
- **Domanda:** `POST /api/v1/devsecops/gate`, JSON con `"format": "regia.devsecops/v1"`:

| campo | significato |
|---|---|
| `application` | codice del catalogo (`API-CLI`) o chiave (`ARC-3`); si può omettere se c'è `service` già associato |
| `service` | nome del servizio (facoltativo): limita le regole sulle CVE e sui controlli a quel servizio |
| `environment` | ambiente di destinazione (`prod`, `staging`…): **obbligatorio** |
| `change` | numero di change (`CHG0045120`) o chiave della richiesta; si collega alla richiesta come per i rilasci |
| `request` | chiave della richiesta di Regia (`DEM-12`), se la conosci già |
| `version`, `commit` | versione e commit che si rilasciano: scelgono la scansione e i controlli da valutare |

- **Risposta:** `200` con `pass` o `warn`, `409` con `fail` (stesso corpo: `curl -f` ferma lo step da solo). `422` se manca qualcosa o l'applicazione non esiste, `403` senza permesso.

```json
{"format": "regia.devsecops/v1", "result": "fail", "raw_result": "fail", "mode": "block", "environment": "prod",
 "application": {"key": "ARC-5", "code": "PAY", "title": "Modulo pagamenti", "url": "https://regia.azienda.it/e/ARC-5?scheda=gate"},
 "request": {"key": "DEM-9", "title": "Portale clienti B2B", "url": "https://regia.azienda.it/e/DEM-9?scheda=gate"},
 "version": "2.5.1", "summary": "Il rilascio è bloccato: 2 regole non soddisfatte.",
 "reasons": [
   {"rule": "3f9a1c2b", "kind": "vulnerabilities", "label": "Vulnerabilità", "status": "fail",
    "message": "pagamenti-gateway 2.5.1: 1 CVE critiche o alte con correzione disponibile.", "url": "https://regia.azienda.it/e/ARC-5?scheda=produzione"},
   {"rule": "a07d55e1", "kind": "checks", "label": "Controlli della pipeline", "status": "pass", "message": "pagamenti-gateway (0000000038ef): superati secrets, test."}],
 "decision_id": "01a2…", "url": "https://regia.azienda.it/e/ARC-5?scheda=gate", "checked_at": "2026-11-24T10:00:00Z"}
```

Un motivo può avere anche `detail`: i nomi e i codici dietro la frase, per esempio quali requisiti mancano.

I link sono assoluti se l'organizzazione ha un indirizzo pubblico (`REGIA_BASE_URL`), altrimenti percorsi (`/e/ARC-5?scheda=gate`).

**Esiti.** Ogni regola dà `pass`, `warn` (regola con livello «avvisa» non soddisfatta) o `fail` (regola che blocca non soddisfatta). L'esito è il peggiore. Per l'ambiente la modalità può essere `warn` (un `fail` diventa `warn`: non blocca mai, ideale per cominciare), `block` oppure `off`; un ambiente senza regole passa con `mode: "none"`. `raw_result` è l'esito prima della modalità e dell'override.

**Regole possibili**, per ambiente: requisiti di progetto verificati o in deroga valida (se la richiesta non ha impatti ma ha requisiti, il gate non passa a vuoto: li conta come «senza applicazione» e avvisa o blocca secondo il livello della regola; senza richiesta contano i work package dell'applicazione già iniziati e non chiusi, perché quelli ancora da pianificare o proposti non possono essere nel rilascio); nessuna CVE critica, critica o alta, oppure critica, alta o media (con o senza correzione, con una soglia tollerata) nell'ultima scansione della versione: con la terza scelta anche le medie fermano il rilascio; change approvato (il change è autorizzato in Regia, cosa che basta anche senza richiesta di demand, per esempio per un correttivo o un'emergenza; oppure la richiesta è in una delle fasi scelte); finestra di rilascio (giorni, orari, fuso, blocchi del calendario, più i blocchi condivisi dell'organizzazione e, a richiesta, la finestra e la classe del change: vedi sotto); controlli della pipeline superati nell'ultimo esito del commit; condizioni libere nel linguaggio dei processi, sui dati dell'applicazione o della richiesta.

**Finestra di rilascio e change.** La regola ha tre interruttori, tutti spenti in partenza (parametri `use_change_window`, `emergency_ignores_window`, `emergency_ignores_blackout`). Il change è quello indicato dalla pipeline (`change`) o dal rilascio pianificato, e conta solo se è autorizzato in Regia.
- `use_change_window`: un change autorizzato con una finestra (campi `finestra_inizio` e `finestra_fine`) passa dentro la sua finestra, anche fuori dai giorni e dalle ore della regola, e non passa fuori: «Dentro la finestra autorizzata del change CHG-12 (gio 10/12, 20:00–23:00)». Un change senza finestra, o non autorizzato, segue la regola di sempre. Un change standard senza finestra propria segue quella del suo modello, se il modello ne ha una.
- `emergency_ignores_window`: un change di classe Emergenza autorizzato passa a qualsiasi ora.
- `emergency_ignores_blackout`: lo stesso per i blocchi dei rilasci.

I **blocchi** restano più forti della finestra. Valgono sia quelli scritti nella regola (`blackouts`) sia quelli condivisi dell'organizzazione, che si gestiscono dal calendario dei change (`GET`, `POST /api/v1/change-blackouts`, `PUT`, `DELETE /api/v1/change-blackouts/{id}`: dal, al, motivo e ambienti; senza ambienti valgono per tutti; li modifica chi configura il gate e ogni modifica va nel registro di audit). Nel corpo `{"from": "2026-12-24", "to": "2026-12-26", "label": "Chiusura natalizia", "environments": ["prod"]}`.

**Condizioni del CAB.** Se il change è autorizzato ma l'ultima approvazione ha ancora condizioni aperte, la regola «change approvato» fallisce con una riga per condizione: «Condizione del CAB aperta: rollback provato in collaudo (responsabile A. Bassi, entro 15/12/2026)». Una condizione soddisfatta non blocca più.

**Idempotenza.** La stessa domanda con lo stesso esito entro cinque minuti vale una decisione sola.

**Override.** Un rilascio bloccato si supera solo con una motivazione e l'approvazione di chi è indicato in Configurazione → Gate di rilascio (chi lo chiede non lo approva). Approvato, vale per la stessa applicazione, lo stesso ambiente e la stessa versione, per le ore scelte (al massimo quelle dell'ambiente): il gate risponde `pass` con `"overridden": true` e i motivi superati marcati. Da interfaccia: scheda «Gate di rilascio» dell'applicazione.

**Evidenze GRC.** Se il tenant ha mappato i controlli della pipeline sui controlli di conformità, un rilascio con un controllo `block` superato (e una decisione di gate superata, non per override) registra da sola un'evidenza con scadenza; ripetere l'invio non la duplica.

Esempio, **prima del deploy in produzione** (si ferma lo step se il gate dice `fail`):

```bash
curl -sS -o gate.json -w '%{http_code}' -X POST "$REGIA_URL/api/v1/devsecops/gate" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d "{\"format\":\"regia.devsecops/v1\",\"application\":\"API-CLI\",\"service\":\"clienti-api\",\"environment\":\"prod\",
       \"version\":\"$VERSION\",\"commit\":\"$GIT_COMMIT\",\"change\":\"$CHANGE\"}" > code.txt || true
jq -r '"Gate: \(.result) — \(.summary)", (.reasons[] | select(.status != "pass") | "  - \(.label): \(.message) \(.url // "")")' gate.json
[ "$(cat code.txt)" = "200" ] || { echo "Rilascio bloccato dal gate di Regia"; exit 1; }
```

Con `curl -fsS` (senza `-o`) lo step si ferma al primo `409`, ma non stampa i motivi: per averli serve la forma sopra. Se Regia non deve fermare il rilascio quando non risponde, ignora gli errori di rete (`code.txt` vuoto) e fermati solo su `409`.

Le regole del gate, gli approvatori degli override e la mappatura delle evidenze si configurano in **Configurazione → Gate di rilascio**; le decisioni e gli override si leggono nella scheda «Gate di rilascio» dell'applicazione e della richiesta.

### Consultare il gate dal pannello Rilasci

Il [pannello Rilasci](releases.md#verificare-le-destinazioni-del-rilascio) consulta `POST /api/v1/devsecops/gate/release` con il permesso `element.read`. Questa chiamata esegue un’anteprima o consulta lo storico. La decisione che autorizza il deploy continua a passare da `POST /api/v1/devsecops/gate`.

Invia al massimo 60 verifiche per richiesta, ognuna con un `check_id` univoco nel lotto, fino a 128 byte e senza spazi alle estremità. Per esempio, la stessa versione di un servizio è già installata in un ambiente e attesa in un altro.

```json
{
  "items": [
    {"check_id":"a","application":"API-CLI","service":"clienti-api","version":"2.1","change":"CHG-12","environment":"prod-a","installed":true},
    {"check_id":"b","application":"API-CLI","service":"clienti-api","version":"2.1","change":"CHG-12","environment":"prod-b","installed":false}
  ]
}
```

Per ogni identificativo la risposta contiene un elemento in `items`. Usa `check_id` per ricongiungerlo alla richiesta e leggi prima `check_status`.

- `evaluated` indica una verifica eseguita. Per una destinazione in attesa leggi `result`, `blocked` e `reasons`. Per una destinazione installata usa `recorded` e `accepted`. Se `accepted.how` vale `no_decision`, manca una decisione storica per quella destinazione.
- `no_policy` indica che mancano regole attive. `unavailable` indica che la verifica non è disponibile. In entrambi i casi ignora i campi di valutazione. Una risposta mancante o ambigua lascia la destinazione senza esito.
- Un lotto oltre il limite o con identificativi ripetuti riceve `422`. Per i client precedenti, le voci prive di identificativo continuano a ricevere soltanto le valutazioni eseguibili.

## 4 quater. Il gate dei soli requisiti

Per una pipeline che deve solo sapere se i requisiti di progetto sono verificati, senza inviare dati e senza registrare una decisione del gate: `GET /api/v1/release-gate`, permesso `release.read` (il ruolo «Pipeline di rilascio», token in sola lettura).

```bash
curl -fsS "$REGIA_URL/api/v1/release-gate?application=API-CLI&request=DEM-12" -H "Authorization: Bearer $REGIA_TOKEN"
```

```json
{"allowed": false,
 "application": {"id": "…", "key": "ARC-5", "code": "API-CLI", "title": "API clienti"},
 "impacts": [{"impact": "DEM-31", "impact_title": "…", "request": "DEM-12", "request_title": "…", "phase": "In sviluppo",
              "summary": {"requisiti": 6, "requisiti_aperti": 2, "requisiti_da_verificare": 1, "requisiti_verificati": 3,
                          "requisiti_in_deroga": 0, "deroghe_scadute": 0, "pronto_al_rilascio": false, "mancanti": ["…"]}}],
 "reasons": ["…"], "checked_at": "2026-12-04T10:00:00Z"}
```

`application` è il codice o la chiave dell'applicazione; `request` è facoltativo e limita la domanda agli impatti di quella richiesta. `allowed` è la risposta; `reasons` spiega in parole perché no. Ogni chiamata finisce nel registro di audit (`release_gate.check`).

## 4 ter. Le operazioni avviate da Regia

Regia può avviare nel CI solo le azioni del catalogo (Configurazione → Regole delle vulnerabilità → Azioni consentite): quelle della tabella. Non scrive codice e non tocca la produzione: una richiesta verso un ambiente di produzione è respinta, la produzione passa solo dal gate di rilascio (§ 4 bis).

| Azione | Che cosa fa il workflow | Input in più |
|---|---|---|
| `rescan` | rifà l'analisi, della versione o di un ramo | `branch`, se è di un ramo |
| `prepare_fix` | prepara la correzione su un ramo | `cve`, `package`, `fix_branch` |
| `renovate` | cerca aggiornamenti, o apre la proposta di uno in coda | `task`, `update_branch` |
| `rerun` | rilancia la pipeline di un ramo | `branch`, `commit` |
| `rebuild_image` | ricostruisce l'immagine con le basi aggiornate | `version` |
| `close_update` | chiude una proposta | `branch`, `pull_request` |
| `merge_update` | unisce una proposta, con le regole della piattaforma | `branch`, `commit`, `pull_request` |
| `prepare_release` | prepara la versione successiva, senza installarla | |
| `remove_environment` | spegne un ambiente temporaneo | `environment`, `version` |

`merge_update` e `prepare_release` hanno un permesso a parte: il responsabile del team che ha l'applicazione, chi ha «Gestire i rilasci» e l'amministratore. `merge_update` parte solo se i controlli dell'ultimo commit che Regia conosce sono riusciti; il workflow deve unire quel `commit` e nessun altro. Nessuna azione è obbligatoria: chi unisce e rilascia dalla piattaforma o dalla pipeline continua a farlo, e Regia lo viene a sapere dagli eventi.

Come il CI deve essere pronto:
- **Il file e il ramo li fissa la sicurezza** nel catalogo, non chi chiede. Su GitHub è un workflow in `.github/workflows/` con l'evento `workflow_dispatch`; su Gitea (Gitea Actions, dalla 1.23) lo stesso, in `.gitea/workflows/` o `.github/workflows/`; su GitLab la pipeline del progetto avviata con un *trigger token*.
- **Il file si approva per contenuto**: Regia legge lo SHA del blob al ramo configurato (contents API di GitHub e di Gitea, files API di GitLab) con la credenziale di lettura dell'integrazione. Se il file cambia, la richiesta si blocca finché la sicurezza non approva il nuovo SHA.
- **La credenziale di avvio è separata** da quella di lettura e facoltativa: su GitHub la App «azioni» o un token con il solo permesso «Actions» in scrittura sul repository, su Gitea un token con la scrittura sul repository, su GitLab un trigger token. Regia la conserva cifrata e non la restituisce mai; senza, Regia lì può solo leggere.
- **Idempotenza e limiti**: la stessa azione con gli stessi parametri sullo stesso servizio, se è in corso o è riuscita da poco (finestra configurabile, 30 minuti in partenza), restituisce la richiesta esistente. Oltre il limite per servizio (6 all'ora) o per organizzazione (60 all'ora) la richiesta è respinta con il motivo.

Gli input che il workflow riceve (su GitLab come variabili `REGIA_OPERATION`, `REGIA_CVE`, `REGIA_PACKAGE`, `REGIA_FIX_BRANCH`, `REGIA_ENVIRONMENT`):
- `regia_operation`: il numero della richiesta (`OP-12`), sempre;
- `cve`, `package` e `fix_branch` per `prepare_fix`. `fix_branch` (`regia/op-12`) è il ramo su cui preparare la correzione: il resoconto `POST /api/v1/devsecops/fix-attempts` con quel `ref` (o `branch`) si collega da solo alla richiesta e la chiude;
- `environment`: l'ambiente indicato nella richiesta, se c'è (mai uno di produzione).

```yaml
on:
  workflow_dispatch:
    inputs:
      regia_operation: { required: true, type: string }
      cve: { required: false, type: string }
      package: { required: false, type: string }
      fix_branch: { required: false, type: string }
      environment: { required: false, type: string }
```

### Stato dell'esecuzione — `POST /api/v1/devsecops/ops/requests/{OP-12}/status`

Il workflow dice com'è andata (permesso `devsecops.write`, lo stesso token degli invii). Corpo: `status` (`running`, `succeeded`, `failed`), `url` dell'esecuzione e `detail` facoltativi. Uno stato finale non cambia più (422 `validation.devsecops.ops_closed`); lo stesso stato ripetuto non fa nulla. Una richiesta avviata e senza notizie da sei ore non blocca più quelle uguali.

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/ops/requests/$REGIA_OPERATION/status" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  --data "{\"status\":\"succeeded\",\"url\":\"$RUN_URL\"}"
```

Le richieste partono dai pulsanti dei [pannelli DevSecOps](devsecops.md) e, per «Rilancia l'analisi» e «Prepara la correzione», anche dal portale del fornitore; il catalogo delle azioni consentite lo gestisce la sicurezza in **Configurazione → Regole delle vulnerabilità**. Guida: [Pipeline di CI](pipeline-integration.md#5-rilancia-lanalisi-e-prepara-la-correzione).
