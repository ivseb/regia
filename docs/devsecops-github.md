# Connettore GitHub e GitHub Enterprise Server

Regia legge da GitHub quello che le pipeline producono già (repository, Release con i loro allegati, deploy, esiti dei controlli, pull request dei robot delle dipendenze) e lo collega alle applicazioni del catalogo. **Di norma non scrive su GitHub** e non esegue pipeline. Le eccezioni sono facoltative e da attivare a parte: le pull request di Regia (adozione guidata del §8 e configurazione di Renovate del §9: un branch nuovo, mai il branch principale) e l'avvio nel CI delle azioni consentite, fuori produzione (§9). Il disegno è in [replica/devsecops.md](../replica/devsecops.md) §2 e §4.

Dove: **Configurazione → GitHub** (pagina `/configurazione/integrazioni/github`, schede Integrazioni, Repository, Profili di pipeline, Sincronizzazioni; serve il permesso «Amministrare l'organizzazione»).

In breve: su GitHub si crea e si installa una GitHub App (§1–2, con un clic da Regia); in Regia si prova la connessione e si associano i repository (§3); si verifica come al §10; gli errori tipici sono al §11.

## 1. Creare la GitHub App

Una GitHub App è il modo consigliato: i permessi sono minimi e in sola lettura, il token dura un'ora e si rinnova da solo, nessuna persona presta il proprio account. Il token personale va bene solo per le prove.

### Con un clic (consigliato)

**Configurazione → GitHub → Nuova integrazione → Crea la App su GitHub.** Si scrive solo l'account o l'organizzazione dei repository (in *Che cos'è*: «Lo scopre Regia», «Un'organizzazione» o «Il mio account personale»); il resto lo prepara Regia (flusso *manifest* di GitHub):

1. Regia prepara la App «Regia lettura <organizzazione>» con i permessi in sola lettura della tabella qui sotto (più *Pull requests*, *Actions* e *Commit statuses*, che servono a leggere le pull request dei robot e gli esiti dei controlli), l'indirizzo del webhook e gli indirizzi di ritorno, e manda il browser su GitHub.
2. Su GitHub si controllano nome e permessi e si preme **Create GitHub App**.
3. GitHub torna a Regia con un codice monouso: Regia lo scambia con App ID, chiave privata e segreto del webhook e li salva cifrati, come quelli scritti a mano. La chiave non passa mai dal browser.
4. Regia apre la pagina d'installazione: si scelgono i repository (quelli delle applicazioni e il repository GitOps). Al ritorno Regia legge l'installation ID, verifica che l'installazione sia davvero della sua App e attiva l'integrazione.

Note:

- Gli indirizzi di ritorno si costruiscono da `REGIA_BASE_URL` (se manca, dall'indirizzo con cui hai aperto Regia): impostalo all'indirizzo pubblico di Regia. Il webhook nella App si attiva solo se quell'indirizzo è `https` e non locale; altrimenti la App nasce senza webhook e vale il job periodico.
- Un'integrazione esistente con un token mostra **Passa alla GitHub App**: lo stesso flusso, e il token resta in uso finché la App non è installata.
- Una App creata ma non ancora installata compare come «La App è creata ma non è ancora installata», con il pulsante per installarla. Le richieste di creazione valgono un'ora e sono legate alla persona e all'organizzazione di Regia che le ha avviate.
- Per GitHub Enterprise Server si scrive l'indirizzo dell'istanza in *Altre opzioni*: la App si crea sull'istanza.

Le stesse cose si possono fare a mano, come sotto.

### A mano

1. Su GitHub (o GitHub Enterprise Server): *Settings dell'organizzazione* → *Developer settings* → *GitHub Apps* → **New GitHub App**.
2. **Nome**: per esempio «Regia (lettura)». **Homepage URL**: l'indirizzo di Regia.
3. **Webhook**: lascialo disattivato per cominciare. Si attiva dopo, se GitHub riesce a raggiungere Regia (vedi il §4).
4. **Permessi del repository**, tutti **Read-only**:

   | Permesso | Serve per |
   |---|---|
   | Metadata | elenco dei repository (obbligatorio) |
   | Contents | Release e allegati, file degli ambienti nel repository GitOps |
   | Deployments | Deployments API |
   | Checks | check run dell'ultimo commit |
   | Pull requests | pull request unite e pull request dei robot (Renovate, Dependabot) |
   | Actions | esiti dei controlli quando i check run non si leggono |
   | Commit statuses | stati del commit, ultima scelta per i controlli |

   I primi quattro sono indispensabili; gli altri tre li chiede anche la App creata con un clic e servono a leggere le pull request dei robot e i controlli. Nessun permesso dell'organizzazione, nessun permesso in scrittura. La prova di connessione segnala sia i permessi indispensabili mancanti sia quelli di scrittura che Regia non usa.
5. *Where can this GitHub App be installed?* **Only on this account**.
6. **Create GitHub App**. Annota l'**App ID** in cima alla pagina.
7. *Private keys* → **Generate a private key**: GitHub scarica un file `.pem`. È l'unica copia: va in Regia e poi si cancella dal computer.

## 2. Installarla

1. Nella pagina della App: **Install App** → l'organizzazione.
2. Scegli **All repositories**, oppure solo i repository delle applicazioni e il repository GitOps.
3. Dopo l'installazione l'indirizzo è `…/settings/installations/<numero>`: quel numero è l'**installation ID**.

Con una GitHub App Regia elenca i repository **dall'installazione**: vede esattamente quelli scelti qui, privati compresi, anche sull'account di un utente. Per aggiungere o togliere un repository si cambia l'installazione su GitHub, poi **Scopri i repository** in Regia.

## 3. Configurarla in Regia

**Configurazione → GitHub → Nuova integrazione**, poi *Preferisci inserire a mano App ID, chiave o un token?* (con il flusso con un clic questi campi li compila Regia).

| Campo | Valore |
|---|---|
| URL base | `https://api.github.com` per github.com; per GitHub Enterprise Server l'indirizzo dell'istanza (`https://github.azienda.it`): Regia aggiunge `/api/v3` |
| Organizzazioni | una o più, separate da virgole (anche un account utente). Con la GitHub App contano i repository dell'installazione che appartengono a questi account. Con un token, su un account utente si vedono i privati solo se è l'utente del token; altrimenti solo i pubblici |
| Autenticazione | **GitHub App**: App ID, installation ID, contenuto del file `.pem`. Oppure **Token** per le prove (permessi `repo` e `read:org`, o un fine-grained token in lettura con Metadata, Contents, Deployments, Pull requests, Actions e Commit statuses: vedi sotto) |
| Profilo di pipeline | dove la pipeline deposita i suoi artefatti (vedi il §5). Senza profilo Regia usa solo i dati base delle Release: tag, data, autore |
| Repository GitOps | `org/nome` del repository con `envs/<ambiente>/`; se vuoto valgono quelli del profilo |
| Intervallo | ogni quanti minuti leggere (da 5 a 1440, predefinito 30) |
| Controllo verdetto | il check run che decide l'esito di un commit (es. `Verdict`, anche come `ci / Verdict`); se vuoto vale quello del profilo, e senza nessuno conta l'insieme dei controlli |
| Ambiente dei rilasci | l'ambiente delle Release quando il registro non lo dice (vuoto: la versione risulta solo pubblicata, e dove gira lo dicono i deploy) |
| Autori degli aggiornamenti | in *Rete, certificati e webhook*. Le pull request di `renovate[bot]` e `dependabot[bot]` si leggono sempre come aggiornamenti delle dipendenze; qui si aggiungono altri autori (uno per riga), per esempio l'utente di un Renovate self-hosted (§9) |

**Token fine-grained e controlli.** GitHub non offre il permesso «Checks» ai token fine-grained: sui repository privati la lettura dei check run risponde 403. Regia allora ripiega sugli esiti delle GitHub Actions del commit (permesso «Actions» in lettura) e, se mancano anche quelli, sugli stati del commit («Commit statuses» in lettura). La sincronizzazione lo segnala come avviso, non come errore, e la prova di connessione lo dice prima, provando un repository associato.

I segreti (chiave privata, token, segreto del webhook) sono cifrati con la chiave applicativa della cartella dati (`<data>/keys/secrets.key`) e **non tornano mai** dalle API: l'interfaccia dice solo se ci sono. Lasciando vuoto un campo segreto in una modifica, il valore salvato resta.

Poi:

1. **Prova la connessione.** Il messaggio dice con quale istanza e come ha parlato («Connessione riuscita con GitHub Enterprise Server 3.15 come GitHub App «Regia (lettura)». Organizzazione raggiungibile: acme.»), oppure cosa non va (credenziali rifiutate, organizzazione non visibile, certificato, rete).
2. **Repository → Scopri i repository.** Regia propone per ogni repository l'applicazione del catalogo con il nome o il codice più vicino, con il motivo (es. «il codice «CRM» è nel nome»). Le proposte si confermano una per una o in blocco; si può scegliere un'altra applicazione o ignorare un repository. **Solo i repository associati diventano servizi e si sincronizzano.** Il nome del servizio è quello del repository, modificabile.
3. **Sincronizzazioni → Sincronizza ora**, oppure si aspetta il job periodico.

### Rete interna e certificati

GitHub Enterprise Server sta spesso in una rete privata. Di default Regia chiama solo indirizzi pubblici, con lo stesso controllo dei webhook in uscita: l'indirizzo si verifica al momento della connessione, dopo il DNS, e i redirect (gli allegati delle Release) passano dallo stesso controllo.

- Per un GHES interno l'operatore imposta `REGIA_CONNECTOR_ALLOW_PRIVATE=true`. Da quel momento ogni integrazione può attivare **Rete interna**. Anche così restano bloccati gli indirizzi link-local, cioè i metadati del cloud.
- Se il certificato di GHES è emesso da una CA aziendale, incolla la CA (PEM) in **CA interna**.
- Regia non usa i proxy dalle variabili d'ambiente: la destinazione la decide la configurazione.

## 4. Webhook (facoltativi)

Il job periodico è il meccanismo principale, perché nelle reti aziendali i webhook spesso non arrivano. Se GitHub raggiunge Regia:

1. Nell'integrazione: **Genera il segreto del webhook**. Il segreto si mostra una volta; in alternativa lo si sceglie e lo si scrive nel campo.
2. Nella App (o in un webhook dell'organizzazione): *Webhook URL* = l'indirizzo mostrato nell'integrazione, `https://<Regia>/api/v1/devsecops/github/webhook/<id>`; *Webhook secret* = il segreto; eventi **Release**, **Deployment status**, **Check suite** e, per il repository GitOps, **Push**.

Regia verifica la firma `X-Hub-Signature-256`: senza firma, o con una firma errata, risponde `401`. Ogni consegna (`X-GitHub-Delivery`) vale una volta sola. L'evento avvia una sincronizzazione mirata: solo le Release, solo i deploy o solo i controlli di quel repository, oppure solo il repository GitOps.

## 5. Profili di pipeline

Un profilo è **configurazione, non codice**: dice dove una famiglia di template deposita i suoi artefatti e come tradurli negli oggetti di Regia. Si gestisce in **Configurazione → GitHub → Profili di pipeline**:

- si parte da un preset;
- si modifica il JSON nell'editor;
- **Valida** controlla il profilo senza salvarlo;
- ogni salvataggio con una definizione diversa crea una **nuova versione**;
- **Esporta** e **Importa un JSON** portano un profilo da un'istanza all'altra: un profilo con la stessa chiave riceve una nuova versione.

**Prova il profilo su un repository** legge da GitHub con la definizione dell'editor, anche non salvata, e mostra cosa ne uscirebbe: Release, allegati letti, controlli, CVE, SBOM, ambienti. Non salva niente.

Preset inclusi:

- **Template GitHub Actions + GitOps (Argo CD)**: workflow riusabili che allegano a ogni Release un registro di rilascio (`release-record.json`), gli esiti dei controlli (`ci-checks.json`), l'SBOM CycloneDX (`sbom.cdx.json`) e il report grype (`grype-report.json`); lo stato degli ambienti sta in `envs/<ambiente>/` di un repository GitOps letto da Argo CD.
- **Release GitHub con SBOM e vulnerabilità**: solo allegati in formato standard, più i check run e la Deployments API.

Struttura (estratto):

```json
{
  "format": "regia.pipeline-profile/v1",
  "release": {
    "environment": "prod",
    "tag_prefix": "v",
    "tag_filter": "v*",
    "record": {
      "asset": "release-record.json",
      "fields": {
        "version": "version",
        "digest": "digest",
        "change_number": "change",
        "approved_by": "gitops_pull_request.merged_by",
        "at": ["gitops_pull_request.merged_at", "finalized_at"]
      }
    },
    "checks": {
      "asset": "ci-checks.json",
      "sources": [
        { "kind": "map", "path": "ci_verdict" },
        { "kind": "list", "path": "check_runs", "name": "name", "outcome": "conclusion", "only_if_empty": true },
        { "kind": "single", "name": "sonar", "outcome": "sonar.quality_gate" }
      ],
      "outcomes": { "OK": "passed", "ERROR": "failed" }
    },
    "sbom": { "asset": "sbom.cdx.json", "format": "cyclonedx" },
    "vulnerabilities": { "asset": "grype-report.json", "format": "grype" }
  },
  "checks": { "verdict": "Verdict" },
  "deployments": { "disabled": true },
  "gitops": {
    "repositories": ["acme/shop-gitops"],
    "path": "envs/{environment}",
    "files": ["*.yaml", "*.yml"],
    "services": "services",
    "fields": {
      "version": ["annotations[\"ci/version\"]", "image.tag"],
      "image": ["image.repository", "image.name"],
      "commit": "annotations[\"ci/git-commit\"]"
    },
    "environment_names": { "production": "prod" }
  }
}
```

**Più tag per versione.** Un repository che pubblica due tag per ogni versione (per esempio `chart-0.3.1` e `v1.4.0`) conterebbe due rilasci, e le metriche DORA raddoppierebbero la frequenza. Alla **scoperta dei repository** Regia legge le Release recenti (al massimo 30 repository, prima gli associati), raggruppa i tag per prefisso davanti alla versione (`v[0-9]*`, `chart-[0-9]*`, `[0-9]*` senza prefisso) e, dove ce n'è più di uno, chiede quale è il rilascio vero. La risposta finisce nel profilo dell'integrazione come filtro del repository:

```json
"release": { "tag_prefix": "v", "tag_filters": { "ivan/smart-proxy": "v[0-9]*" } }
```

- `tag_filters` vale al posto di `tag_filter` per quel repository; il valore vuoto vuol dire «tutti i tag sono rilasci» e la domanda non torna.
- Se l'integrazione non ha profilo, se ne crea uno («Rilasci di …») e si collega; altrimenti si salva una nuova versione del profilo.
- I rilasci già letti dello schema scartato si tolgono (i deploy che li citavano restano, senza rilascio) e le metriche DORA si ricalcolano.
- Vale anche per il connettore Gitea (`PUT …/integrations/{id}/repositories/{repo}/tag-filter` con `{"pattern": "v[0-9]*"}`).

**Percorsi.** Sono semplici, senza un linguaggio:

| Forma | Esempio |
|---|---|
| chiavi separate da punti | `release.digest` |
| un elemento di un elenco | `checks[0].name` |
| una chiave con punti o barre | `annotations["ci/version"]` |
| un valore fisso | `=prod` |

Un elenco di percorsi vale per il primo che porta a un valore non vuoto.

**Campi del registro** (`release.record.fields`):
- versione, commit e artefatto: `version`, `commit`, `image`, `digest`, `environment`;
- change e persone: `change_number`, `change_title`, `requested_by`, `approved_by`, `approved_at`;
- riferimenti e data: `pull_request`, `at`;
- conteggi delle CVE al rilascio: `cves.critical`, `cves.high`, `cves.medium`, `cves.low`, `cves.fixable_critical`, `cves.fixable_high`. Se c'è il report delle vulnerabilità, i conteggi si calcolano da quello.

**Esiti dei controlli.**
- Fonti:
  - `map`: un oggetto nome → esito;
  - `list`: un elenco con i campi nome, esito, url, riassunto e modalità;
  - `single`: un solo controllo.
- Gli esiti si traducono in `passed`, `failed`, `skipped` e `not_run`, con la tabella `outcomes` del profilo prima di quella predefinita (`success` → `passed`, `failure` → `failed`…).

**Formati standard.**
- SBOM: CycloneDX e SPDX in JSON.
- Vulnerabilità: grype (il report completo o il solo elenco delle corrispondenze), trivy e il JSON del contratto.
- Una GHSA con una CVE equivalente si riporta come la CVE.
- Strato: `image` per i pacchetti di sistema, `app` per le dipendenze del codice.

**GitOps.**
- Per ogni ambiente, cioè ogni sottocartella di `envs/` oppure quelli elencati in `environments`, Regia legge i file che corrispondono a `files`.
- Con `services` un file contiene più servizi (nome → blocco). Senza, il file è un servizio con il nome del file.
- Un servizio si associa al repository per nome del servizio, nome del repository o nome dell'immagine.
- Ne esce un deploy `running` per ambiente, con l'istante dell'ultimo commit che ha toccato il file.
- I servizi senza repository associato compaiono tra gli avvisi della sincronizzazione.

## 6. Cosa legge, e quando

Il job controlla ogni minuto le integrazioni dovute e le esegue una alla volta. Per ogni integrazione gira una sola sincronizzazione per volta, anche con più processi. A ogni giro, per ogni repository associato, Regia legge:

| Cosa | Da dove | Ne esce |
|---|---|---|
| Release | le Release pubblicate, dalla più recente, e gli allegati indicati dal profilo | `Release`, `SBOM`, `VulnReport` |
| Deploy | Deployments API: ultimo stato di ogni deployment recente | `Deployment` (`pipeline`) |
| Controlli | check run dell'ultimo commit del branch predefinito, quando il verdetto (o tutto) è concluso | `CheckRun` |
| Ambienti | file di `envs/<ambiente>/` del repository GitOps | `Deployment` (`gitops`) |
| Commit | commit e pull request unite del branch predefinito che citano la chiave di un elemento (`HL-12`); al primo giro gli ultimi 90 giorni | commit legati agli elementi (lead time DORA, blocco «Codice») |
| Aggiornamenti | pull request aperte di `renovate[bot]`, `dependabot[bot]` e degli *Autori degli aggiornamenti* | aggiornamenti delle dipendenze (vista Vulnerabilità → Aggiornamenti) |

Il giro completo legge anche l'elenco dei repository: nuovi, scomparsi, proposte aggiornate. Commit e pull request dei robot si leggono nel giro completo (job periodico o «Sincronizza ora»), non con i webhook. Con più di 200 pull request aperte in un repository gli aggiornamenti non si leggono (l'elenco non sarebbe completo) e la sincronizzazione lo dice tra gli avvisi.

**Incrementale.** Regia tiene dei cursori e salva gli oggetti e i cursori di un repository nella stessa transazione, così un errore non perde dati e la volta dopo si riprova.

| Cursore | Effetto |
|---|---|
| Release già lette, con l'impronta degli allegati | un allegato aggiunto dopo la pubblicazione fa rileggere la Release |
| ultimo stato di ogni deployment | i deployment conclusi non si rileggono |
| commit dei controlli già riportati | i controlli di un commit si riportano una volta |
| commit del repository GitOps e sha di ogni file | si rileggono solo i file cambiati |

**Rileggi tutto** ignora i cursori; l'archiviazione riconosce i doppioni. Al primo giro si leggono al massimo le 50 Release più recenti per repository.

**Limiti di velocità.**
- Regia legge `X-RateLimit-*` da ogni risposta e lascia un margine.
- Davanti a un limite secondario (`Retry-After`) aspetta fino a un minuto.
- Oltre il minuto la sincronizzazione si ferma con lo stato «limite di velocità» e riprende dopo il reset.
- La pagina Sincronizzazioni mostra le richieste rimaste e l'ora del reset.

**Stato.** In Sincronizzazioni trovi:
- l'ultima esecuzione, la prossima e l'intervallo;
- le ultime 50 esecuzioni, con quante Release, SBOM, report, deploy e controlli sono arrivati, le richieste fatte a GitHub, gli errori per repository e gli avvisi (allegati mancanti, servizi GitOps senza repository).

## 7. Provarlo senza GitHub

```bash
make build
./bin/regia dev fake-github --addr 127.0.0.1:8122 --enterprise --key /tmp/finta-app.pem
./bin/regia serve --dev --http 127.0.0.1:8080        # in un altro terminale
```

Il finto GitHub ha un'organizzazione `esempio` con dati inventati: due servizi con Release complete, uno con la Deployments API, un repository GitOps e un repository che non corrisponde a nessuna applicazione. Il comando stampa:
- URL base;
- App ID e installation ID;
- il percorso della chiave privata;
- un token per le prove.

Con `--dev` la protezione SSRF è spenta, quindi `http://127.0.0.1` è ammesso.

## 8. Adozione guidata tramite pull request (facoltativa)

Dall'applicazione (scheda **Produzione → Pipeline e politica → Proponi la pipeline**, oppure da **Configurazione → DevSecOps → Politica → Chi la segue**) Regia genera i file per il repository e, se può, apre la pull request. Il disegno è in [replica/devsecops.md](../replica/devsecops.md) §3.4 e §7.

### La App «azioni» (facoltativa)

La App di lettura resta in sola lettura. Per aprire le pull request di adozione e di Renovate e per avviare nel CI le azioni consentite («Rilancia l'analisi», «Prepara la correzione», vedi il §9) Regia usa una **seconda App**, separata, da installare solo sui repository scelti.

Nel pannello dell'integrazione: **App per le azioni → Crea la App per le azioni**. Il flusso è lo stesso del §1 («Regia azioni <organizzazione>»), con questi permessi e senza webhook:

| Permesso | Livello | Serve per |
|---|---|---|
| Metadata | Read-only | obbligatorio |
| Actions | Read and write | avviare un workflow (`workflow_dispatch`) |
| Contents | Read and write | creare il branch delle pull request di Regia |
| Pull requests | Read and write | aprire le pull request e leggerne lo stato |
| Workflows | Read and write | proporre file in `.github/workflows/` |

- Le azioni del catalogo **senza un token proprio** partono con questa App; quelle con un token continuano a usare il token. Nella pagina delle azioni consentite la colonna dice con quale credenziale parte ogni azione.
- Le pull request di adozione e di Renovate le apre questa App; se manca, Regia usa la App di lettura (che allora deve avere i permessi qui sotto).
- **Scollega** toglie la App da Regia ma non da GitHub: per eliminarla del tutto si disinstalla là.

### Permessi facoltativi della GitHub App di lettura

Senza la App «azioni», servono solo per **aprire la pull request**. Senza, tutto il resto funziona e i file si **scaricano** (un archivio zip) per aprirla a mano.

| Permesso | Livello | Serve per |
|---|---|---|
| Contents | Read and write | creare il branch `regia/pipeline-…` e scrivere i due file |
| Pull requests | Read and write | aprire la pull request e leggerne lo stato (aperta, unita, chiusa) |

- Si aggiungono dalle impostazioni della App; l'amministratore dell'organizzazione deve **accettare** i nuovi permessi dell'installazione.
- La prova di connessione li riconosce: dice se la App può aprire pull request (e non li segnala come «permessi di scrittura che Regia non usa»). Con un token personale non si può saperlo prima: si prova al momento di aprire la pull request.
- Se mancano, aprire la pull request dà un errore chiaro e la procedura offre il download.
- Regia **non fa mai commit sul branch principale**, non unisce e non cancella.

### Cosa genera: solo file generici

Nessun contenuto dei tuoi template è noto a Regia: i riferimenti li scrivi tu, nella sezione **adoption** del profilo di pipeline (Configurazione → Politica pipeline → **Adozione**, oppure nel JSON del profilo).

```json
"adoption": {
  "workflow_path": ".github/workflows/regia-pipeline.yml",
  "config_path": ".github/pipeline.yml",
  "config_key": "checks",
  "params": [{ "key": "stack", "label": "Stack", "default": "node", "options": ["node", "java"] }],
  "templates": [
    { "key": "ci", "name": "Build e test", "default": true, "inherit_secrets": true,
      "uses": "organizzazione/pipeline/.github/workflows/ci.yml@v1",
      "with": { "stack": "{stack}", "application": "{application}" },
      "controls": ["test", "lint", "secrets"] },
    { "key": "sicurezza", "name": "Scansioni", "needs": ["ci"],
      "uses": "organizzazione/pipeline/.github/workflows/security.yml@v1",
      "controls": ["dependencies", "sast", "image"] }
  ]
}
```

- **`uses`** deve essere un workflow riusabile (`org/repo/.github/workflows/file.yml@versione`, oppure `./.github/workflows/file.yml`): qualunque altra cosa è rifiutata dalla validazione.
- **`with`**: i valori accettano `{application}`, `{service}`, `{repository}`, `{default_branch}` e i parametri della sezione `params`, scelti nella procedura.
- **`controls`**: i controlli della politica che il template esegue. Se la classe dell'applicazione ne richiede uno che nessun template scelto dichiara, la procedura avvisa.
- Il **workflow** generato contiene solo un job per template scelto che richiama il `uses:` (con `permissions: contents: read`); il **file dei controlli** (`.github/pipeline.yml` per default) elenca per ogni controllo della politica la modalità `off`, `warn` o `block` per la classe dell'applicazione. Chiave e percorsi sono configurabili.

### Procedura

1. **Cosa proporre**: template e parametri.
2. **Repository**: quello associato all'applicazione, o un altro già scoperto, oppure nessuno (solo file).
3. **Anteprima**: per ogni file lo stato (nuovo, da aggiornare, già uguale) e la differenza riga per riga con il branch predefinito.
4. **Apri la pull request** (con i permessi) oppure **Scarica i file**.

Una sola pull request di Regia può essere aperta per repository. Il suo stato si aggiorna da solo: ogni dieci minuti dal job del connettore, subito con il webhook **Pull request** (aggiungi l'evento alla App) e a richiesta da «Aggiorna lo stato». Quando la pull request è unita, gli esiti dei controlli arrivano con la prima esecuzione della pipeline e l'aderenza alla politica si aggiorna.

Provarla senza GitHub: `./bin/regia dev fake-github --enterprise --write` (il finto GitHub con i permessi in scrittura).

## 9. Renovate, aggiornamenti dei robot e azioni consentite

Tre funzioni di Vulnerabilità usano GitHub oltre alla lettura dei rilasci. Gli aggiornamenti dei robot si leggono e basta; la proposta di Renovate e le azioni consentite scrivono, e sono facoltative.

**Aggiornamenti dei robot.** A ogni giro completo Regia legge le pull request aperte di `renovate[bot]` e `dependabot[bot]` (e degli *Autori degli aggiornamenti* dell'integrazione) e le trasforma in aggiornamenti delle dipendenze: pacchetti, da quale versione a quale, tipo (patch, minor, major…). Non serve nessun job nel CI. Si vedono in **DevSecOps → Vulnerabilità → Aggiornamenti** e nella scheda dell'applicazione. Serve il permesso *Pull requests* in lettura.

**Renovate: lettura e proposta.** Nella scheda **Servizi e rilasci** dell'applicazione, la sezione **Renovate** di un servizio confronta la configurazione del repository con quella che Regia genera dalla politica:

- **Rileggi dal repository** legge dal branch principale `renovate.json`, `.github/renovate.json`, `.renovaterc.json` o `.renovaterc`: basta la App di lettura.
- **Proponi la configurazione** apre una pull request da un branch nuovo `regia/renovate-AAAAMMGG-xxxx`, con un solo commit. Mai scritture sul branch principale, mai unioni. Serve la App «azioni» (§8) o, senza, la App di lettura con *Contents* e *Pull requests* in scrittura.

**Azioni consentite.** Regia può avviare nel CI solo le azioni del suo catalogo, «Rilancia l'analisi» e «Prepara la correzione», mai in produzione. Su GitHub l'avvio è un `workflow_dispatch`.

1. Nel repository: un workflow in `.github/workflows/` (per esempio `.github/workflows/regia-rescan.yml`) con `on: workflow_dispatch` e gli input che Regia passa (`regia_operation` e gli altri: vedi [l'API DevSecOps](devsecops-api.md), § 4 ter).
2. In Regia: **Configurazione → Regole delle vulnerabilità → Azioni consentite → Aggiungi un'azione**. Motore **GitHub Actions**, l'integrazione, il file del workflow e il ramo (per esempio `main`).
3. La credenziale di avvio: la App «azioni» installata su quel repository (consigliato), oppure un token con il solo permesso *Actions* in scrittura, incollato nell'azione. Il token dell'azione, se c'è, vale al posto della App.
4. La sicurezza preme **Verifica i file** e **Approva** il contenuto. Se il file cambia, l'azione si ferma finché non viene riapprovato.

La pagina [Prepara le vulnerabilità](prepara-vulnerabilita.md) dice, applicazione per applicazione, quale di questi passi manca.

## 10. Verificare che funziona

1. **Prova la connessione** nel pannello dell'integrazione: il messaggio comincia con «Connessione riuscita con …» e dice come Regia ha parlato con GitHub («come GitHub App «Regia lettura acme»») e quali organizzazioni raggiunge. Sotto ci sono l'installazione («Installazione … su acme (repository scelti)»), le richieste rimaste e gli eventuali avvisi.
2. **Repository**: dopo **Scopri i repository** compaiono i repository dell'installazione, con le proposte. Il riepilogo dell'integrazione dice «GitHub App · N associati su M repository».
3. **Sincronizzazioni → Sincronizza ora**: l'esecuzione finisce «riuscita» e conta Release, SBOM, report, deploy e controlli. «con errori» vuol dire che un repository non si è letto: il motivo è nei dettagli.
4. Nella scheda dell'applicazione compaiono i rilasci e i controlli; se ci sono pull request di Renovate o Dependabot aperte, compaiono in Vulnerabilità → Aggiornamenti.
5. Con il webhook: in GitHub, *Recent Deliveries* della App mostra le consegne con risposta `200`; in Regia l'esecuzione ha l'origine «webhook».

## 11. Errori tipici

| Messaggio | Rimedio |
|---|---|
| «GitHub ha rifiutato le credenziali (401): token scaduto o revocato, oppure App ID o chiave privata errati» | Rigenera la chiave privata della App (o il token) e incollala nell'integrazione; controlla l'App ID. |
| «installazione … non trovata» | L'installation ID è sbagliato o la App è stata disinstallata: reinstallala e aggiorna l'installation ID nell'integrazione, oppure ricrea la App con un clic (§1). |
| «Permessi mancanti nella App: …» | Aggiungi i permessi in lettura nelle impostazioni della App; l'amministratore dell'organizzazione deve accettarli nell'installazione. |
| «non trovato su GitHub (404): … Controlla il nome e che la App o il token vedano quella risorsa» | Organizzazione o repository scritti male, oppure il repository non è tra quelli dell'installazione: aggiungilo su GitHub e premi **Scopri i repository**. |
| «Check run non leggibili su … (403)» | Token fine-grained: è un avviso, i controlli si leggono dalle Actions o dagli stati del commit. Per toglierlo usa la GitHub App. |
| «destinazione non consentita dalla protezione SSRF. Se GitHub Enterprise Server è nella rete interna, attiva «Rete interna» nell'integrazione» | Chiedi all'operatore `REGIA_CONNECTOR_ALLOW_PRIVATE=true`, poi attiva **Rete interna**. |
| «certificato TLS non valido: aggiungi la CA interna nell'integrazione» | Incolla la CA aziendale (PEM) in **CA interna**. |
| «La richiesta di creazione della App è scaduta o non è tua: ricomincia da Regia.» | Il flusso con un clic vale un'ora e per la persona che l'ha avviato: ricomincia da **Crea la App su GitHub**. |
| «L'installazione non appartiene a nessuna App creata da Regia in questa organizzazione.» | Hai installato un'altra App: installa quella proposta da Regia (pulsante **Installa la App su GitHub**). |
| «una sincronizzazione di questa integrazione è già in corso» | Aspetta che finisca: per ogni integrazione ne gira una sola. |
| Webhook con risposta `401` | Il segreto in GitHub non è quello di Regia: genera un nuovo segreto e copialo nella App. |
| «le credenziali di GitHub non permettono di scrivere nel repository: …» | Per adozione e Renovate serve la App «azioni» o *Contents* e *Pull requests* in scrittura. In alternativa scarica o copia il file e apri la pull request a mano. |
| «il repository ha già questa configurazione: non c'è niente da proporre» | Non è un errore: Renovate è già allineato. |
| «manca la credenziale di avvio: un token dell'azione o la App «Regia (azioni)» installata» | Crea la App per le azioni (§8) o imposta un token nell'azione. |
| «la App «Regia (azioni)» non può avviare il workflow: installala su questo repository, con «Actions» in scrittura» | Su GitHub: **Cambia i repository** dell'installazione della App «azioni» e aggiungi il repository. |
| «su GitHub il workflow sta in .github/workflows/» | Correggi il percorso del file nell'azione. |
| «Il file del workflow è cambiato: va riapprovato» | La sicurezza verifica i file e approva il nuovo contenuto. |
