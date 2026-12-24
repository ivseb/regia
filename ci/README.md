# Regia nella pipeline: gli involucri per ogni sistema di CI

La logica sta nel comando `regia-ci` (immagine `ghcr.io/ivseb/regia-ci:latest`, con `syft`, `grype` e `git` dentro; `:analyze` ha anche `2ms`, `kics` e `opengrep`). Qui ci sono gli involucri sottili che lo lanciano nei vari sistemi, e per ognuno un esempio completo con quattro momenti:

1. **analisi** dopo la build (SBOM e vulnerabilità);
2. **cancello** prima del deploy in produzione;
3. **dichiarazione** del deploy riuscito;
4. **azioni avviate da Regia** («Rilancia l'analisi»).

La guida completa è [Pipeline di CI](../docs/pipeline-integration.md).

## Quale file usare

| Sistema | File | Stato |
|---|---|---|
| GitHub Actions | [`github/action.yml`](github/action.yml), esempio [`github/example.yml`](github/example.yml) | da provare nel Home lab |
| Gitea Actions | [`gitea/example.yml`](gitea/example.yml), azioni su Renovate [`gitea/renovate-actions.yml`](gitea/renovate-actions.yml) | provato nel Home lab il 6/12/2026 (info, analisi e invio); cancello, deploy e azioni di Regia no |
| GitLab CI | [`gitlab/regia.gitlab-ci.yml`](gitlab/regia.gitlab-ci.yml), esempio [`gitlab/example.gitlab-ci.yml`](gitlab/example.gitlab-ci.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Jenkins | [`jenkins/vars/regia.groovy`](jenkins/vars/regia.groovy), esempio [`jenkins/Jenkinsfile.example`](jenkins/Jenkinsfile.example) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Azure DevOps | [`azure-devops/regia.yml`](azure-devops/regia.yml), esempio [`azure-devops/example.azure-pipelines.yml`](azure-devops/example.azure-pipelines.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Bitbucket Pipelines | [`bitbucket/example.bitbucket-pipelines.yml`](bitbucket/example.bitbucket-pipelines.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| CircleCI | [`circleci/example.config.yml`](circleci/example.config.yml) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |
| Qualunque altro con Docker | [`others/regia.sh`](others/regia.sh) | scritto seguendo la documentazione, non ancora provato su un'istanza vera |

Jenkins, Azure DevOps e `others/regia.sh` lanciano regia-ci con `docker run -v` sulla cartella del progetto: funziona quando l'agente gira sulla macchina che ha Docker. Se l'agente è a sua volta un contenitore la cartella montata arriva vuota: in quel caso copia i programmi fuori dall'immagine come fa [`gitea/example.yml`](gitea/example.yml). `scan` rifiuta comunque una SBOM senza componenti (serve `--allow-empty` per inviarla), così un montaggio sbagliato non azzera l'analisi.

Regia sa avviare da sola le azioni solo su GitHub Actions, Gitea Actions e GitLab CI. Sugli altri sistemi la parte «azioni di Regia» degli esempi serve se la pipeline la lanci tu a mano o da API, passando `REGIA_OPERATION`.

## I tre passi comuni

1. **Il token, in Regia.** Crea un membro tecnico con il ruolo **Pipeline** e, da **Profilo → Token API**, un token con «Inviare i dati delle pipeline» e, se la pipeline chiede il cancello, «Chiedere il gate di rilascio». Dettagli: [Il token API](../docs/api.md#il-token-api).
2. **Due segreti, nel CI.** `REGIA_TOKEN` (il token, sempre come segreto del sistema, mai scritto in un file) e `REGIA_URL` (per esempio `https://regia.azienda.it`).
3. **Incolla il pezzo.** Copia dall'esempio del tuo sistema i momenti che ti servono e cambia i passi di build e di deploy.

Variabili facoltative: `REGIA_SERVICE` (predefinito il nome del repository), `REGIA_APPLICATION`, `REGIA_VERSION` (predefinita il tag senza `v`, altrimenti `git-` e i primi sette caratteri dello sha), `REGIA_ENVIRONMENT`, `REGIA_OPERATION`.

## Come provare

La guida in **Configurazione → Collegamenti delle pipeline → Collega un'applicazione** crea la chiave da mettere in `REGIA_TOKEN`, prepara le righe per il tuo sistema e dice che cosa è arrivato. Per verificare solo identità e connettività, senza registrare servizi, c'è `POST /api/v1/devsecops/pipeline-checks`, con un token comune. Il [percorso per il gruppo pilota](../docs/cve-adoption.md) distingue la ricevuta di prova dalla prima consegna reale.

- `regia-ci info` stampa che cosa ha riconosciuto (sistema, repository, commit, ramo, tag, versione, indirizzo dell'esecuzione). Non usa la rete: lancialo come primo passo della pipeline.
- `--dry-run` davanti a qualunque comando (`regia-ci --dry-run scan --dir .`) mostra che cosa invierebbe, senza inviare.
- In locale, con Docker: `docker run --rm -v "$PWD:/work" -w /work ghcr.io/ivseb/regia-ci:latest info`.

## Regole degli esempi

- Il token arriva da un segreto del sistema.
- I valori che vengono da persone (nomi di rami, titoli) passano come variabili d'ambiente, mai dentro il testo di uno script.
- Le azioni di terzi sono fissate a una versione maggiore (`actions/checkout@v4`).

## Adozione per servizio

1. **Ricezione.** Esegui la prova in Collegamenti e verifica la ricevuta. Invia le scansioni periodiche. In Vulnerabilità → Prepara scegli *Ricevere scansioni*. Una prova di connessione non attesta la copertura.
2. **Evidenze.** Associa il servizio all’applicazione e al team. Invia versione, distinta dei componenti, report e controlli dello stesso commit. In Politica della pipeline simula l’impatto su team e piani. Configura per ambiente i controlli, gli scanner richiesti e la loro età massima. Parti in avviso. Prima di imporre l’impronta, verifica che ogni scanner la trasmetta.
3. **Blocco.** Abilita la politica bloccante e usa `gate --require-block` prima di installare. Ogni servizio della stessa change ha la propria versione e impronta. Un errore di comunicazione o una risposta priva di esito impedisce di proseguire. Le deroghe anteriori alla migrazione 0439 richiedono una nuova valutazione e, se necessario, una nuova approvazione.
4. **Automazione.** Attiva soltanto le azioni previste per i servizi scelti. La scelta dell’obiettivo in Prepara valuta lo stato dei dati, senza modificare i permessi.

Esempio per una singola consegna su un agente Linux. La CI fornisce `REGIA_URL`, `REGIA_TOKEN` come segreto, `REGIA_APPLICATION`, `REGIA_SERVICE` e `REGIA_VERSION`. Assegna al token solo gli ambiti necessari. Lo script locale `installa` deve usare il file appena verificato.

```bash
set -euo pipefail
export REGIA_DIGEST="sha256:$(sha256sum pacchetto/regia | cut -d' ' -f1)"
regia-ci scan --file pacchetto/regia
regia-ci gate --environment prod --require-block --change "$CHANGE"
if ./installa pacchetto/regia; then
  regia-ci deploy --environment prod --status succeeded --change "$CHANGE"
else
  regia-ci deploy --environment prod --status failed --change "$CHANGE"
  exit 1
fi
```

Il workflow di prova di questo repository usa `REGIA_DEPLOY_POLICY`. Se omesso o `observe` attende l’analisi senza imporne il successo. Con `enforce` l’installazione richiede l’esito positivo del job di analisi e la verifica di una politica bloccante nell’ambiente configurato. Predisponi prima gli ambiti del token e la politica. La demo pubblica segue l’installazione di prova.

## Interpretare i dati

- `check --duration-ms 5200` comunica una durata misurata. La pagina Pipeline confronta gli esiti di uno stesso commit e ramo e calcola il tempo tra un’esecuzione fallita e la successiva riuscita. Esiti discordanti richiedono un’indagine.
- `deploy --rework-for INC-42` segnala una riconsegna fuori piano. La percentuale è un limite inferiore quando le fonti non dichiarano tutte le rilavorazioni. Le misure a 90 giorni riguardano il processo di deploy, senza monitorare il servizio.
- L’esposizione considera una volta ogni rilievo per installazione in produzione. La verifica di freschezza usa otto giorni per segnalare l’assenza di una scansione settimanale recente. Le soglie dei gate sono configurabili separatamente. Le deroghe restano visibili nel rischio residuo.
- La configurazione è riservata a chi ha `devsecops.admin` o amministra l’organizzazione. Per delegarla a un architetto, assegnagli esplicitamente il permesso. La modifica del catalogo è indipendente.
