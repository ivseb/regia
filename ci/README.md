# Regia nella pipeline: gli involucri per ogni sistema di CI

La logica sta nel comando `regia-ci` (immagine `ghcr.io/ivseb/regia-ci:latest`, con `syft`, `grype` e `git` dentro). Qui ci sono gli involucri sottili che lo lanciano nei vari sistemi, e per ognuno un esempio completo con quattro momenti:

1. **analisi** dopo la build (SBOM e vulnerabilità);
2. **cancello** prima del deploy in produzione;
3. **dichiarazione** del deploy riuscito;
4. **azioni avviate da Regia** («Rilancia l'analisi»).

La guida completa è [Pipeline di CI](../docs/integrazione-pipeline.md).

## Quale file usare

| Sistema | File | Stato |
|---|---|---|
| GitHub Actions | [`github/action.yml`](github/action.yml), esempio [`github/esempio.yml`](github/esempio.yml) | da provare nel Home lab |
| Gitea Actions | [`gitea/esempio.yml`](gitea/esempio.yml), azioni su Renovate [`gitea/renovate-azioni.yml`](gitea/renovate-azioni.yml) | provato nel Home lab il 6/12/2026 (info, analisi e invio); cancello, deploy e azioni di Regia no |
| GitLab CI | [`gitlab/regia.gitlab-ci.yml`](gitlab/regia.gitlab-ci.yml), esempio [`gitlab/esempio.gitlab-ci.yml`](gitlab/esempio.gitlab-ci.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Jenkins | [`jenkins/vars/regia.groovy`](jenkins/vars/regia.groovy), esempio [`jenkins/Jenkinsfile.esempio`](jenkins/Jenkinsfile.esempio) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Azure DevOps | [`azure-devops/regia.yml`](azure-devops/regia.yml), esempio [`azure-devops/esempio.azure-pipelines.yml`](azure-devops/esempio.azure-pipelines.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Bitbucket Pipelines | [`bitbucket/esempio.bitbucket-pipelines.yml`](bitbucket/esempio.bitbucket-pipelines.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| CircleCI | [`circleci/esempio.config.yml`](circleci/esempio.config.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Qualunque altro con Docker | [`altri/regia.sh`](altri/regia.sh) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |

Jenkins, Azure DevOps e `altri/regia.sh` lanciano regia-ci con `docker run -v` sulla cartella del progetto: funziona quando l'agente gira sulla macchina che ha Docker. Se l'agente è a sua volta un contenitore la cartella montata arriva vuota: in quel caso copia i programmi fuori dall'immagine come fa [`gitea/esempio.yml`](gitea/esempio.yml). `scan` rifiuta comunque una SBOM senza componenti (serve `--allow-empty` per inviarla), così un montaggio sbagliato non azzera l'analisi.

Regia sa avviare da sola le azioni solo su GitHub Actions, Gitea Actions e GitLab CI. Sugli altri sistemi la parte «azioni di Regia» degli esempi serve se la pipeline la lanci tu a mano o da API, passando `REGIA_OPERATION`.

## I tre passi comuni

1. **Il token, in Regia.** Crea un membro tecnico con il ruolo **Pipeline** e, da **Profilo → Token API**, un token con «Inviare i dati delle pipeline» e, se la pipeline chiede il cancello, «Chiedere il gate di rilascio». Dettagli: [Il token API](../docs/api.md#il-token-api).
2. **Due segreti, nel CI.** `REGIA_TOKEN` (il token, sempre come segreto del sistema, mai scritto in un file) e `REGIA_URL` (per esempio `https://regia.azienda.it`).
3. **Incolla il pezzo.** Copia dall'esempio del tuo sistema i momenti che ti servono e cambia i passi di build e di deploy.

Variabili facoltative: `REGIA_SERVICE` (predefinito il nome del repository), `REGIA_APPLICATION`, `REGIA_VERSION` (predefinita il tag senza `v`, altrimenti `git-` e i primi sette caratteri dello sha), `REGIA_ENVIRONMENT`, `REGIA_OPERATION`.

## Come provare

Per verificare solo identità e connettività, senza registrare servizi o lanciare scansioni, genera la prova in **Configurazione → Collegamenti delle pipeline**. Il [percorso per il gruppo pilota](../docs/adozione-cve.md) distingue la ricevuta di prova dalla prima consegna reale.

- `regia-ci info` stampa che cosa ha riconosciuto (sistema, repository, commit, ramo, tag, versione, indirizzo dell'esecuzione). Non usa la rete: lancialo come primo passo della pipeline.
- `--dry-run` davanti a qualunque comando (`regia-ci --dry-run scan --dir .`) mostra che cosa invierebbe, senza inviare.
- In locale, con Docker: `docker run --rm -v "$PWD:/work" -w /work ghcr.io/ivseb/regia-ci:latest info`.

## Regole degli esempi

- Il token arriva da un segreto del sistema.
- I valori che vengono da persone (nomi di rami, titoli) passano come variabili d'ambiente, mai dentro il testo di uno script.
- Le azioni di terzi sono fissate a una versione maggiore (`actions/checkout@v4`).
