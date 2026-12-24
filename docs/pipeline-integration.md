# Pipeline di CI

Per collegare test e qualità alla versione esatta, verificare una specifica API o recuperare gli eventi dopo una sospensione, consulta [Prove, specifiche API e recupero delle pipeline](test-artifacts.md).

Come collegare la pipeline a Regia, passo passo: inviare SBOM e analisi delle vulnerabilità, chiedere il gate prima del rilascio, mandare i risultati dei test, e lasciare che Regia rilanci l'analisi quando serve. Regia non esegue build né scansioni: legge quello che la pipeline produce.

La strada consigliata, per **tutti** i sistemi di CI, è il comando `regia-ci`: riconosce da solo il sistema (GitHub Actions, Gitea Actions, GitLab CI, Jenkins, Azure DevOps, Bitbucket Pipelines, CircleCI), ricava repository, commit, ramo, tag e versione, e fa gli invii. Per ogni sistema c'è un involucro sottile e un esempio completo nella cartella [`ci/`](../ci/README.md) del repository di Regia. Le strade sono tre, dalla più semplice:

1. **`regia-ci`** con l'involucro del proprio sistema (sezione 3).
2. **Il workflow riusabile** [`ivseb/regia-pipeline`](https://github.com/ivseb/regia-pipeline) su GitHub e Gitea, già in uso (sezione 3 bis).
3. **`curl` e `jq`**, per i sistemi senza Docker: gli esempi sono in [API DevSecOps per le pipeline](devsecops-api.md#4-uno-step-di-pipeline-completo) (sezione 3 ter).

## Onboarding in dieci minuti

1. **Il token.** In Regia crea il membro tecnico con il ruolo **Pipeline** e il suo token (sezione 1).
2. **I segreti.** Nel CI metti `REGIA_TOKEN` e `REGIA_URL` (sezione 2).
3. **Incolla.** Dal file di esempio del tuo sistema in [`ci/`](../ci/README.md) copia i momenti che ti servono: analisi dopo la build, cancello prima del deploy in produzione, dichiarazione del deploy. Cambia solo i passi di build e di deploy.
4. **Prova.** Come primo passo lancia `regia-ci info`: stampa che cosa ha riconosciuto (sistema, repository, commit, ramo, versione) senza usare la rete. Poi metti `--dry-run` davanti al comando (`regia-ci --dry-run scan --dir .`): mostra che cosa invierebbe senza inviare. Se tutto torna, toglilo.
5. **Guarda in Regia.** Dopo la prima esecuzione, in **DevSecOps → Dettagli tecnici → Vulnerabilità → Prepara le vulnerabilità** i passi dell'applicazione diventano «fatto»; nella pagina **Vulnerabilità** compaiono le vulnerabilità del servizio con la versione analizzata; nella scheda dell'applicazione vedi i rilasci, i deploy e le decisioni del gate. Dettagli in «Come verificare che funziona».

## 1. In Regia: il token

La via più breve è la guida: **Configurazione → Collegamenti delle pipeline → Collega un'applicazione**. Crea una chiave che vale solo per quell'applicazione, prepara le righe per il tuo sistema e aspetta il primo invio, dicendo che cosa è arrivato e che cosa manca. Se invece la stessa pipeline serve più applicazioni, usa un token comune:

1. Crea un membro tecnico con il ruolo **Pipeline** e, con quel membro, un token da **Profilo → Token API** con «Inviare i dati delle pipeline» (`devsecops.write`) e, se la pipeline chiede il gate, «Chiedere il gate di rilascio» (`devsecops.gate`). I dettagli: [Il token API](api.md#il-token-api).
2. Il nome del **servizio** in Regia è di solito il nome del repository. Se il servizio non c'è ancora, nasce al primo invio; poi lo si associa all'applicazione in **Configurazione → DevSecOps** (o lo si dichiara nell'invio con `application`).

## 2. Nel CI: i segreti

- `REGIA_TOKEN`: il token appena creato.
- `REGIA_URL`: l'indirizzo di Regia, per esempio `https://regia.azienda.it` (nel workflow riusabile è l'input `regia-url`).

Su GitHub: **Settings → Secrets and variables → Actions** del repository, oppure una volta sola nell'organizzazione. Su Gitea il segreto si può mettere una volta sola per l'utente o l'organizzazione proprietaria.

## 3. `regia-ci` e l'involucro del tuo sistema

`regia-ci` è un'immagine (`ghcr.io/ivseb/regia-ci:latest`, con `syft`, `grype` e `git` dentro; `:analyze`, più grande, ha anche gli strumenti per il codice sorgente) e, dal prossimo rilascio, anche un binario. L'involucro del sistema fa solo una cosa: lancia l'immagine passando le variabili del CI. Il token arriva sempre da un segreto.

I comandi:

| Comando | Cosa fa |
|---|---|
| `regia-ci info` | stampa che cosa ha riconosciuto, senza rete |
| `regia-ci scan (--image IMG \| --dir DIR \| --file F)` | SBOM con syft, analisi con grype, e invio di entrambi. Facoltativi `--environment` e `--branch`. Con `--dockerfile Dockerfile` analizza anche l'immagine di partenza e dice quali problemi arrivano da lì |
| `regia-ci analyze [--dir .] [--only secrets,config,code] [--rules REGOLE]` | cerca segreti, configurazioni sbagliate ed errori nel codice, e li invia. Vuole l'immagine `:analyze`: vedi [Segreti, configurazioni e codice](#segreti-configurazioni-e-codice) |
| `regia-ci sbom --file sbom.cdx.json`, `regia-ci vuln --file grype.json` | per chi ha già i file |
| `regia-ci branch` | racconta il ramo o la pull request in cui gira la pipeline: numero, titolo e destinazione li ricava dal CI. A mano: `--ref`, `--target`, `--title`, `--number`, `--state`, `--default` (il ramo principale), `--feeds AMBIENTE` |
| `regia-ci check --name NOME --outcome passed\|failed\|skipped\|running [--stage FASE] [--url U]` | l'esito di un controllo, anche mentre gira; `--stage` è il nome della fase come la chiami tu |
| `regia-ci findings --category secret\|code\|config\|license --file risultati.sarif` | segreti, errori nel codice, configurazioni e licenze, da un file SARIF o dal JSON di KICS, per chi ha già i file. I pezzi di codice si tolgono prima dell'invio |
| `regia-ci checkmarx --file results.json [--types sca,containers,config,secrets,code]` | i risultati di una scansione di Checkmarx One: vedi [Risultati di Checkmarx One](#risultati-di-checkmarx-one) |
| `regia-ci release --environment prod`, `regia-ci commits` | il rilascio e i commit |
| `regia-ci release --state candidate\|approved\|published\|withdrawn [--change CHG --provisional] [--planned-for DATA]` | una versione non ancora uscita. Quando arriva il numero definitivo: `--change CHG-2240 --change-alias TMP-318` |
| `regia-ci deploy --environment prod --status waiting [--note TESTO]` | approvata e non ancora installata. `--status removed`: lì non gira più |
| `regia-ci deploy --environment anteprima-214 --temporary [--expires-at DATA]` | un ambiente temporaneo, legato al ramo in cui gira la pipeline |
| `regia-ci deploy --environment prod [--status succeeded\|failed] [--health healthy\|degraded] [--address URL] [--change CHG] [--approved-by N]` | dichiara il deploy: dove risponde l'installazione e chi ha autorizzato l'arrivo sono facoltativi |
| `regia-ci deploy --environment prod --platform openshift-prod --exposure internal --address https://ordini.azienda.it` | dice anche dove gira e chi la raggiunge. `--address` si ripete; se gli indirizzi non sono tutti uguali, ognuno dice il suo: `--address "https://sito.it internet"` |
| `regia-ci gate --environment prod [--change X]` | chiede il gate: esce con 0 se passa o avvisa, 1 se è bloccato, 2 per un errore |
| `regia-ci junit --file junit.xml [--environment ci]` | manda i test (serve `REGIA_APPLICATION`) |
| `regia-ci op-status --status running\|succeeded\|failed` | dice a Regia come va l'azione che ha avviato; non fa nulla se `REGIA_OPERATION` è vuoto |

Le variabili: `REGIA_URL` e `REGIA_TOKEN` (segreto) servono sempre. Facoltative: `REGIA_SERVICE` (predefinito il nome del repository), `REGIA_APPLICATION`, `REGIA_VERSION` (predefinita il tag senza `v`, altrimenti `git-` e i primi sette caratteri dello sha), `REGIA_ENVIRONMENT`, `REGIA_OPERATION` (la richiesta avviata da Regia). Per `deploy`: `REGIA_PLATFORM`, `REGIA_EXPOSURE` e `REGIA_ADDRESS`. Piattaforma ed esposizione di solito sono le stesse per tutto ciò che si installa in un ambiente: conviene scriverle **una volta sola**, come variabili del gruppo, dell'organizzazione o del modello condiviso, e non in ogni progetto. `--dry-run` davanti a qualunque comando non invia nulla.

### Segreti, configurazioni e codice

`regia-ci analyze` lancia tre strumenti aperti sul codice sorgente e manda a Regia ciò che trovano:

| Che cosa cerca | Strumento | Licenza |
|---|---|---|
| segreti nel codice | [2ms](https://github.com/Checkmarx/2ms) 5.5.0 | Apache 2.0 |
| configurazioni (Dockerfile, Kubernetes, Terraform e altre) | [KICS](https://github.com/Checkmarx/kics) 2.2.3 | Apache 2.0 |
| errori nel codice | [Opengrep](https://github.com/opengrep/opengrep) 2.2.0 | LGPL 2.1 |

- **Trovare qualcosa non ferma la pipeline.** Lo decide il gate di Regia, con le sue regole e le sue eccezioni. Il comando esce con un errore solo se un'analisi non è riuscita: le altre arrivano lo stesso.
- **Il valore di un segreto non esce dalla pipeline** e non finisce nel suo registro. Regia riceve regola, file e riga.
- **Se un segreto funziona ancora** si sa solo chiedendolo a chi l'ha rilasciato. Di partenza non si chiede niente a nessuno; con `--validate-secrets` lo strumento prova ogni segreto trovato presso il suo fornitore, quindi serve la rete e quel fornitore vede la prova.
- **Le regole per gli errori nel codice le scegli tu**, con `--rules`: un file, una cartella o un indirizzo. Senza, quell'analisi si salta e il comando lo dice. Regia non ne porta di sue perché quelle pubbliche più usate hanno una licenza che ne limita l'uso: leggila prima di adottarle.
- **Si guarda il codice com'è adesso**, non la storia del repository. Un segreto tolto dal file può essere ancora nei commit di prima.
- Le cartelle `.git`, `node_modules` e `vendor` si saltano.
- Gli strumenti hanno versione e impronta fisse nell'immagine. Dopo la prima costruzione l'analisi di segreti e configurazioni funziona senza Internet.

Con l'azione di GitHub, il modello di Azure DevOps, la libreria di Jenkins e `others/regia.sh` l'immagine giusta si sceglie da sola quando il comando è `analyze`. Su GitLab c'è `.regia-analyze`; su Bitbucket, CircleCI e Gitea si scrive `ghcr.io/ivseb/regia-ci:analyze`. Se i programmi si copiano fuori dall'immagine, come su GitHub e Gitea, Opengrep vuole una macchina con glibc: Debian e Ubuntu vanno bene, Alpine no.

### Risultati di Checkmarx One

Se la pipeline lancia già Checkmarx One, basta un passo in più. Il suo programma scrive i risultati in un file con `--report-format json`; `regia-ci` lo legge, lo traduce e lo invia.

```bash
regia-ci checkmarx --file results.json --types sca,config,secrets,code
```

- **`--types` dice quali analisi sono state fatte**: `sca` (librerie), `containers` (immagini), `config`, `secrets`, `code`. Il file non lo dice, e senza `--types` partono solo i tipi con almeno un risultato: quando di un tipo non resta più niente, i problemi vecchi resterebbero aperti.
- Il valore dei segreti e i pezzi di codice non partono.
- Lo stato deciso in Checkmarx arriva come indicazione. La decisione si prende in Regia.
- È scritto sul formato pubblico del programma di Checkmarx e provato con dati inventati, non ancora con un'istanza vera.

Chi non ha una pipeline importa i fogli Excel: vedi [I risultati di Checkmarx](devsecops.md#i-risultati-di-checkmarx).

Ogni sottosezione qui sotto mostra il pezzo minimo; l'esempio completo (analisi, cancello, deploy, azioni di Regia) è nel file indicato. Lo stato di verifica di ogni file è nella tabella di [`ci/README.md`](../ci/README.md): GitHub e Gitea sono da provare nel Home lab, gli altri sono scritti seguendo la documentazione del sistema e non ancora provati su un'istanza vera.

### 3.1 GitHub Actions

Esempio completo: [`ci/github/example.yml`](../ci/github/example.yml). Il pezzo minimo, dopo la build:

```yaml
- uses: actions/checkout@v4
- uses: ivseb/regia/ci/github@main
  with:
    comando: scan --image ghcr.io/azienda/app:${{ github.sha }}
    regia-url: https://regia.azienda.it
    regia-token: ${{ secrets.REGIA_TOKEN }}
    docker-socket: "true"      # serve a scan --image su un'immagine costruita nel job
```

Altri input facoltativi: `service`, `application`, `version`, `environment`.

### 3.2 Gitea Actions

Esempio completo: [`ci/gitea/example.yml`](../ci/gitea/example.yml). Il job deve poter usare Docker, ma solo per copiare i programmi (regia-ci, syft, grype) fuori dall'immagine: poi girano nel job, dove c'è la cartella del progetto.

```yaml
- uses: actions/checkout@v4
- name: Installa regia-ci
  run: |
    id=$(docker create ghcr.io/ivseb/regia-ci:latest) && mkdir -p "$RUNNER_TEMP/regia-ci"
    docker cp "$id:/usr/local/bin/." "$RUNNER_TEMP/regia-ci/" && docker rm "$id" >/dev/null
    echo "$RUNNER_TEMP/regia-ci" >> "$GITHUB_PATH"
- env:
    REGIA_URL: https://regia.azienda.it
    REGIA_TOKEN: ${{ secrets.REGIA_TOKEN }}
  run: regia-ci scan --dir .
```

Non usare `docker run -v "$PWD:/work"`: quando il runner esegue i job in un contenitore (il caso normale con act_runner) la cartella montata arriva vuota. Per questo `scan` rifiuta una SBOM senza componenti, a meno di `--allow-empty`.

Serve Gitea 1.23 o successivo perché Regia possa avviare il workflow.

### 3.3 GitLab CI

Esempio completo: [`ci/gitlab/example.gitlab-ci.yml`](../ci/gitlab/example.gitlab-ci.yml). Il modello definisce i job nascosti `.regia-scan`, `.regia-gate` e `.regia-deploy`. Nel progetto definisci le variabili CI/CD `REGIA_URL` e `REGIA_TOKEN` (mascherata):

```yaml
include:
  - remote: https://raw.githubusercontent.com/ivseb/regia/main/ci/gitlab/regia.gitlab-ci.yml

analisi:
  extends: .regia-scan
  stage: test
  variables:
    REGIA_SCAN_ARGS: "--image $CI_REGISTRY_IMAGE:$CI_COMMIT_SHORT_SHA"
```

### 3.4 Jenkins

Esempio completo: [`ci/jenkins/Jenkinsfile.example`](../ci/jenkins/Jenkinsfile.example). Metti [`ci/jenkins/vars/regia.groovy`](../ci/jenkins/vars/regia.groovy) in una shared library, crea le credenziali «Secret text» `regia-token` e la variabile `REGIA_URL`:

```groovy
@Library('regia') _
pipeline {
  agent any
  environment { REGIA_URL = 'https://regia.azienda.it' }
  stages {
    stage('Analisi') { steps { regia('scan --dir .') } }
  }
}
```

### 3.5 Azure DevOps

Esempio completo: [`ci/azure-devops/example.azure-pipelines.yml`](../ci/azure-devops/example.azure-pipelines.yml). Copia [`ci/azure-devops/regia.yml`](../ci/azure-devops/regia.yml) nel repository, crea le variabili `REGIA_URL` e `REGIA_TOKEN` (segreta):

```yaml
steps:
  - template: regia.yml
    parameters:
      comando: scan --dir .
```

### 3.6 Bitbucket Pipelines

Esempio completo: [`ci/bitbucket/example.bitbucket-pipelines.yml`](../ci/bitbucket/example.bitbucket-pipelines.yml). Le variabili `REGIA_URL` e `REGIA_TOKEN` (protetta) sono nelle impostazioni del repository:

```yaml
- step:
    name: Regia, analisi
    image: ghcr.io/ivseb/regia-ci:latest
    script:
      - regia-ci scan --dir .
```

### 3.7 CircleCI

Esempio completo: [`ci/circleci/example.config.yml`](../ci/circleci/example.config.yml). Le variabili `REGIA_URL` e `REGIA_TOKEN` sono nelle impostazioni del progetto:

```yaml
jobs:
  analisi:
    docker:
      - image: ghcr.io/ivseb/regia-ci:latest
    steps:
      - checkout
      - run: regia-ci scan --dir .
```

### 3.8 Qualunque altro sistema con Docker

Lo script [`ci/others/regia.sh`](../ci/others/regia.sh) lancia l'immagine passando tutte le variabili `REGIA_*`. Se il sistema non è riconosciuto, imposta a mano `REGIA_SERVICE` e `REGIA_VERSION` e controlla con `regia-ci info`:

```bash
ci/others/regia.sh scan --dir .
```

### 3.9 Repository infrastrutturali (molti servizi, nessun artefatto)

Un repository GitOps, Terraform o un monorepo di deploy non produce un artefatto: installa e aggiorna molti servizi, spesso di terze parti. In Regia ogni servizio gestito diventa una riga, con le sue vulnerabilità. La pipeline del repository fa due cose a ogni giro (a ogni modifica e una volta al giorno, perché le vulnerabilità nuove escono senza commit):

1. per ogni servizio prepara una SBOM CycloneDX con i componenti e le versioni dichiarate (o la ricava dalle immagini) e la invia: `regia-ci scan --sbom app.cdx.json --service NOME --version-id VERSIONE`;
2. dichiara l'elenco completo: `regia-ci inventory --source NOME-DEL-REPOSITORY --file elenco.txt` (un servizio per riga). Con `--create-applications` ogni servizio diventa anche un'applicazione del catalogo, di terze parti (`--origin internal` per il contrario): le viste la etichettano «Di terze parti» e il filtro «Origine» la isola o la nasconde. Il file può avere colonne separate da tab: nome del servizio, due colonne ignorate (versione, componenti), titolo e codice dell'applicazione (facoltativi; senza, valgono il nome del servizio).

Altri due aiuti per questi repository: `regia-ci updates --file aggiornamenti.json` manda l'elenco completo degli aggiornamenti delle dipendenze (anche quelli di Renovate ancora da approvare, `state: pending_approval`), e `regia-ci deploy --ref TESTO` dichiara lo stesso deploy più volte senza creare doppioni (Regia lo riconosce da `TESTO#ambiente` invece che dall'esecuzione).

Per i servizi di terze parti la pipeline può calcolare anche l'effetto di ogni aggiornamento proposto («cosa risolvo aggiornando»), e mandarlo nel campo `impact` della voce di `regia-ci updates`. Per ogni aggiornamento che cambia un'immagine: analizza con syft e grype l'immagine che gira e quella proposta, poi confronta le due liste per coppia vulnerabilità+pacchetto. Le coppie solo nella vecchia sono quelle che si chiudono (`closes`), quelle solo nella nuova compaiono (`adds`), quelle in entrambe restano (`remains`); ognuno si conta per gravità (`critical`, `high`, `other`). `target` è il riferimento dell'immagine analizzata e `analyzed_at` l'ora dell'analisi. Senza `impact` l'aggiornamento risulta «non analizzato»; l'elenco è autorevole, quindi una voce rimandata senza `impact` perde quello salvato. Esempio di voce: `{"ref":"renovate/frigate","impact":{"closes":{"critical":8,"high":40,"other":72},"adds":{"critical":0,"high":0,"other":3},"remains":{"critical":2,"high":9,"other":599},"target":"ghcr.io/blakeblackshear/frigate:0.19.0"},"packages":[...]}`. Dettaglio dei campi in `docs/devsecops-api.md`.

Con l'elenco Regia si tiene allineata da sola: un servizio aggiunto al repository compare, uno tolto si archivia, uno che torna si ripristina; con `--create-applications` lo stesso vale per le applicazioni create dall'inventario (ritirate quando non hanno più servizi attivi, di nuovo in esercizio al ritorno di un servizio), mentre quelle già in catalogo non si toccano mai. Un elenco vuoto non si invia. Da sapere: partendo dalla sola versione dichiarata, il riconoscimento delle vulnerabilità dipende da quanto bene il nome del componente (il CPE) corrisponde al catalogo; conviene controllare servizio per servizio che cosa è coperto.

### Rami e pull request

La pagina **Sviluppo** vuole sapere quali rami esistono. Le strade sono due.

- **Con il connettore GitHub o Gitea** arrivano da soli: Regia legge i rami e le pull request a ogni sincronizzazione.
- **Con gli altri sistemi, GitLab compreso,** li racconta la pipeline: un passo `regia-ci branch` all'inizio di ogni esecuzione, e uno con `--state merged` (o `closed`, `deleted`) quando il ramo si chiude. Senza il secondo passo il ramo esce comunque dalla vista, dopo 30 giorni senza lavoro.

Per mandare l'elenco intero in una volta, per esempio ogni notte: `regia-ci branch --file rami.json --complete`. I rami che mancano dall'elenco si considerano chiusi.

### Servizi di altri

Se le prove dal browser salvano la registrazione di rete (un file HAR), un passo basta a dire quali servizi esterni usa l'applicazione:

```bash
regia-ci external --har prova.har --own esempio.it,esempio.com --environment staging --complete
```

`--own` elenca i domini nostri, che non vengono mandati. Dal file parte solo il nome dei server, mai percorsi, parametri o contenuti. Senza prove dal browser si passa un elenco, un indirizzo per riga, con `--file`, oppure un indirizzo alla volta con `--address`. Con `--complete` gli indirizzi che mancano dall'elenco risultano tolti. Leggi [Servizi esterni](devsecops.md#servizi-esterni).

### Azioni avviate da Regia

Regia sa avviare da sola solo GitHub Actions, Gitea Actions e GitLab CI (sezione 5). Negli esempi, il job «Rilancia l'analisi» riceve `REGIA_OPERATION`, chiama `op-status --status running`, poi `scan`, poi `op-status --status succeeded` o `failed`. Sugli altri sistemi lo stesso job serve se lo lanci tu a mano o da API.

Per un repository infrastrutturale con Renovate c'è un terzo tipo, **Aggiornamenti con Renovate** (`renovate`): dalla pagina di Regia si chiede a Renovate di rigirare adesso sul repository (**Cerca aggiornamenti**) o di aprire la pull request di un aggiornamento trovato ma in attesa di approvazione (**Chiedi la proposta**, sulle righe «Da approvare»). Regia non scrive nel repository: avvia un workflow del repository, ed è il workflow, col suo token, a spuntare le caselle dell'issue «Dependency Dashboard». Il workflow riceve `regia_operation`, `task` (`check` oppure `approve`) e, per `approve`, `update_branch` (il ramo di Renovate, letto dal database di Regia). Esempio per Gitea: [`ci/gitea/renovate-actions.yml`](../ci/gitea/renovate-actions.yml), con i segreti `REGIA_TOKEN` e `RENOVATE_TOKEN` (scrittura sulle issue). Quando la richiesta riesce, lo stato dell'aggiornamento in Regia passa da «Da approvare» ad «Aperta» solo al prossimo invio dell'elenco (`regia-ci updates`), dopo il giro di Renovate.

## 3 bis. Il workflow riusabile su GitHub e Gitea

Alternativa già in uso, che resta com'è. Il workflow `vulnerabilita.yml` di `ivseb/regia-pipeline` genera lo SBOM CycloneDX con syft, lo analizza con grype e manda a Regia sia lo SBOM (`POST /api/v1/devsecops/sboms`) sia il report (`POST /api/v1/devsecops/vuln-reports`). Analizza un'immagine pubblicata oppure, senza immagine, il sorgente.


Un solo job copre tre momenti:

- **dopo il rilascio:** la versione appena pubblicata;
- **ogni settimana:** la versione in produzione, perché le CVE nuove escono anche senza commit nuovi;
- **quando lo chiede Regia:** «Rilancia l'analisi» (sezione 5).

File `.github/workflows/regia-vulnerabilita.yml` nel repository dell'applicazione:

```yaml
name: Vulnerabilità (Regia)

on:
  workflow_run:
    workflows: ["Rilascio"]        # il workflow che pubblica l'immagine
    types: [completed]
  schedule:
    - cron: "41 6 * * 1"
  workflow_dispatch:
    inputs:
      regia_operation: { type: string, required: false }
      cve: { type: string, required: false }
      package: { type: string, required: false }
      fix_branch: { type: string, required: false }
      environment: { type: string, required: false }

permissions:
  contents: read

jobs:
  vulnerabilita:
    if: >-
      github.event_name != 'workflow_run' ||
      (github.event.workflow_run.conclusion == 'success' &&
       github.event.workflow_run.event != 'pull_request' &&
       startsWith(github.event.workflow_run.head_branch, 'v'))
    uses: ivseb/regia-pipeline/.github/workflows/vulnerabilita.yml@main
    with:
      service: pagamenti-gateway
      regia-url: https://regia.azienda.it
      image: ghcr.io/azienda/pagamenti-gateway
      version: ${{ github.event_name == 'workflow_run' && github.event.workflow_run.head_branch || '' }}
      regia-operation: ${{ inputs.regia_operation }}
    secrets:
      regia-token: ${{ secrets.REGIA_TOKEN }}
```

Per ora si usa `@main`, la versione aggiornata del workflow con tutti gli input qui sotto. Quando ci sarà un tag stabile basterà sostituire `@main` con il tag.

Gli input:

| Input | Obbligatorio | Cosa |
|---|---|---|
| `service` | sì | il nome del servizio in Regia |
| `regia-url` | sì | l'indirizzo di Regia |
| `image` | no | l'immagine senza tag; il tag è la versione. Vuoto: si analizza il sorgente |
| `version` | no | la versione, anche con il prefisso (`v2.8.1`); vuota, la sceglie `version-from` |
| `version-from` | no | `releases` (predefinito: l'ultimo rilascio pubblicato), `tags` (il tag più alto), `commit` (l'ultimo commit del ramo principale, versione `git-1a2b3c4`) |
| `tag-pattern` | no | i tag dei rilasci veri, come glob (`v[0-9]*`) |
| `tag-prefix` | no | il prefisso da togliere dal tag (`v`) |
| `environment` | no | l'ambiente in cui gira la versione analizzata (`prod`), quando lo si sa: per esempio l'analisi settimanale della produzione. Se Regia non ha mai visto deploy del servizio in quell'ambiente, l'analisi fa da dichiarazione; se li ha visti, valgono i deploy |
| `branch` | no | il ramo, per le analisi dei rami (`develop`, `release/2.6`): in Regia sono «in arrivo», senza scadenze e fuori dai numeri; nella matrice compaiono solo i rami duraturi (**Prepara → Ambienti e rami**) |
| `regia-operation` | no | la richiesta di Regia (`OP-12`) quando è Regia ad avviare il workflow |
| `runner` | no | `ubuntu-latest` (predefinito) o l'etichetta di un runner self-hosted |

Un errore di Regia (token, rete) fa fallire il job: così si vede subito. Il riepilogo dell'esecuzione mostra quante vulnerabilità ci sono per gravità.

### Gitea Actions

Nel repository `ivseb/regia-pipeline` c'è `gitea/vulnerabilita.yml`: si copia in `.gitea/workflows/` e si adattano `SERVIZIO` e `REGIA_URL`. Analizza il sorgente al commit di `main` (versione `git-1a2b3c4`) a ogni push, ogni settimana e quando lo chiede Regia. Accetta gli stessi input di `workflow_dispatch` del workflow per GitHub, e dice a Regia quando parte e com'è finita. Manda anche il ramo analizzato e, quando l'analisi la chiede Regia per un ambiente, quell'ambiente. Serve Gitea 1.23 o successivo perché Regia possa avviarlo.

## 3 ter. curl e jq: l'ultima strada

Gli stessi invii si fanno con `curl`: lo step completo (SBOM, analisi, rilascio) è in [Uno step di pipeline completo](devsecops-api.md#4-uno-step-di-pipeline-completo), e il contratto di ogni chiamata in [API DevSecOps per le pipeline](devsecops-api.md). Per i CI senza connettore manda anche i commit (`POST /api/v1/devsecops/commits`): così la scheda delle richieste sa in che rilascio è andato il codice. Il deploy si dichiara con `POST /api/v1/devsecops/deployments`: con `curl` il campo `external_ref` va composto a mano e deve contenere anche l'ambiente (vedi gli errori tipici).

## 4. Gate di rilascio e test

**Prima del deploy in produzione**, la pipeline chiede il via libera:

```bash
code=$(curl -sS -o gate.json -w '%{http_code}' -X POST "$REGIA_URL/api/v1/devsecops/gate" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" \
  -d "{\"format\":\"regia.devsecops/v1\",\"application\":\"PAY\",\"service\":\"pagamenti-gateway\",
       \"environment\":\"prod\",\"version\":\"$VERSION\",\"commit\":\"$GIT_COMMIT\",\"change\":\"$CHANGE\"}") || true
jq -r '"Gate: \(.result) — \(.summary)"' gate.json
[ "$code" = "200" ] || { echo "Rilascio bloccato da Regia"; exit 1; }
```

Con `regia-ci` è una riga sola: `regia-ci gate --environment prod` (aggiungi `--change CHG0045120` se hai il numero del change). Esce con 0 se il gate passa o avvisa, con 1 se è bloccato, con 2 se c'è un errore.

Con `curl`, `200` vuol dire `pass` o `warn`, `409` vuol dire `fail`. Le regole si scrivono in **Configurazione → Gate di rilascio**; all'inizio conviene la modalità «avvisa», che non blocca mai. Tutto il resto: [Il gate di rilascio](devsecops-api.md#4-bis-il-gate-di-rilascio).

**Dopo i test**, il file JUnit:

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/testing/junit?application=PAY&version=$VERSION&environment=ci&change=$CHANGE" \
  -H "Authorization: Bearer $REGIA_TOKEN" -H 'Content-Type: application/xml' \
  --data-binary @build/test-results/junit.xml
```

Con `regia-ci` (serve `REGIA_APPLICATION`): `regia-ci junit --file build/test-results/junit.xml --environment ci`.

Vedi [API dei test automatici](api-test.md).

## 5. «Rilancia l'analisi» e «Prepara la correzione»

Regia può avviare nel CI tre azioni, e solo quelle: **Rilancia l'analisi** (`rescan`), **Prepara la correzione** (`prepare_fix`) e **Aggiornamenti con Renovate** (`renovate`, vedi sopra). Mai in produzione: la produzione passa solo dal gate. Per `renovate` non c'è un ambiente: chiedere a Renovate di proporre non tocca la produzione, apre al più una pull request.

In Regia, chi fa sicurezza va in **Configurazione → Regole delle vulnerabilità → Azioni consentite**:

1. **Aggiungi un'azione:** l'azione, il **motore** (GitHub Actions, Gitea Actions o GitLab CI), l'**integrazione** del connettore, il **file del workflow** (per esempio `.github/workflows/regia-vulnerabilita.yml`) e il **ramo** (`main`). **Crea l'azione.**
2. **Credenziale di avvio**, separata da quella di lettura:
   - su GitHub non serve se l'organizzazione usa la App «azioni» (vedi [Connettore GitHub](devsecops-github.md)); altrimenti un token con il solo permesso «Actions» in scrittura;
   - su Gitea un token con la scrittura sul repository;
   - su GitLab un *trigger token* del progetto.
   Senza credenziale l'azione resta «Solo lettura».
3. **Verifica i file:** Regia legge il file in ogni repository e ne mostra il contenuto (lo SHA). **Approva** quello giusto. Se il file cambia, l'azione si ferma («File cambiato») finché non si approva il nuovo contenuto.
4. In **Limiti** si cambiano le richieste all'ora per servizio (6) e per organizzazione (60) e i minuti in cui una riuscita vale ancora (30).

Nel CI il workflow riceve gli input `regia_operation`, `cve`, `package`, `fix_branch` ed `environment` (per `renovate`: `regia_operation`, `task` e `update_branch`; su GitLab come variabili `REGIA_OPERATION` e simili) e dice a Regia com'è andata con `POST /api/v1/devsecops/ops/requests/{OP-12}/status`. Il workflow riusabile lo fa da solo quando riceve `regia-operation`. Con `regia-ci` si chiamano `regia-ci op-status --status running` all'inizio e `regia-ci op-status --status succeeded` (o `failed`) alla fine: senza `REGIA_OPERATION` non fanno nulla, quindi stanno bene anche nelle esecuzioni normali. Gli esempi in [`ci/`](../ci/README.md) hanno già il job pronto. Per «Prepara la correzione» il correttore lavora sul ramo `fix_branch` e manda il resoconto `POST /api/v1/devsecops/fix-attempts`, che chiude la richiesta.

Da quel momento compaiono i pulsanti **Rilancia l'analisi** e **Prepara la correzione** nel dettaglio di una vulnerabilità, nella vista per CVE, nelle campagne e nell'elenco dei servizi della pagina DevSecOps. Li usano il team dell'applicazione, la sicurezza e il fornitore sulle applicazioni che gli sono affidate.

## Come verificare che funziona

1. Lancia il workflow a mano (su GitHub: **Actions → Vulnerabilità (Regia) → Run workflow**). Il job finisce verde.
2. In Regia apri **DevSecOps → Dettagli tecnici → Vulnerabilità → Prepara le vulnerabilità**: per l'applicazione, i passi 2 (SBOM e scansione) e 3 (scansione settimanale) diventano «fatto» dopo il primo invio di un rilascio e di una scansione periodica. Vedi [Prepara le vulnerabilità](vulnerability-prep.md).
3. Nella pagina **Vulnerabilità** compaiono le vulnerabilità del servizio, con la versione analizzata.
4. Per le azioni: premi **Rilancia l'analisi** su un servizio e guarda la vista **Operazioni**: la richiesta passa a «In corso» e poi «Riuscita», con il link all'esecuzione nel CI. Il passo 4 di «Prepara» diventa «fatto».

## Errori tipici

| Sintomo | Perché | Rimedio |
|---|---|---|
| `401 auth.invalid_token` | token sbagliato, scaduto o revocato | crea un token nuovo e aggiorna il segreto `REGIA_TOKEN` |
| `403` con `params.perm` `devsecops.write` | il token non ha «Inviare i dati delle pipeline» | crealo dal membro con il ruolo «Pipeline» |
| `403` sul gate con `devsecops.gate` | il token ha solo `devsecops.write` | crea il token con anche «Chiedere il gate di rilascio» |
| `422` sul servizio o sull'applicazione | il servizio non esiste ancora (per i commit) o il codice dell'applicazione è sbagliato | manda prima un rilascio o `POST /services`; controlla il codice nel catalogo |
| il job passa ma in Regia non c'è nulla | il token è di un'altra organizzazione | il token vale solo dove è stato creato |
| «Rilancia l'analisi» non compare | l'azione non è «Pronta» per quel servizio | in Azioni consentite: credenziale di avvio, file verificato e approvato |
| operazione «Bloccata»: «Il file del workflow è cambiato» | qualcuno ha modificato il workflow | la sicurezza rilegge con «Verifica i file» e approva il nuovo contenuto |
| operazione «Respinta»: troppe richieste | superato il limite all'ora | aspetta, o alza i limiti in Azioni consentite |
| operazione «In corso» per ore | il workflow non manda lo stato | passa `regia-operation` al workflow riusabile, aggiungi `regia-ci op-status`, o la chiamata `…/status` |
| `regia-ci info` non riconosce il sistema | l'immagine non vede le variabili del CI | passale all'immagine (l'involucro lo fa già) o imposta a mano `REGIA_SERVICE` e `REGIA_VERSION` |
| due deploy dello stesso run si sovrascrivono | hanno lo stesso `external_ref`: Regia li prende per lo stesso deploy | `regia-ci` ci mette già l'ambiente; con `curl` aggiungilo a mano (per esempio `$RUN_ID-prod`) |
| su Gitea l'avvio fallisce | Gitea più vecchio della 1.23, o token senza scrittura | aggiorna Gitea; rifai il token |
