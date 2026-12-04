# Pipeline di CI

Come collegare la pipeline a Regia, passo passo: inviare SBOM e analisi delle vulnerabilità, chiedere il gate prima del rilascio, mandare i risultati dei test, e lasciare che Regia rilanci l'analisi quando serve. Regia non esegue build né scansioni: legge quello che la pipeline produce.

Ci sono tre strade, dalla più semplice:

1. **GitHub Actions con il workflow riusabile** [`ivseb/regia-pipeline`](https://github.com/ivseb/regia-pipeline): poche righe nel repository.
2. **Gitea Actions** con il workflow pronto dello stesso repository, da copiare.
3. **Qualunque altro CI** (GitLab CI, Jenkins, Azure DevOps…) con `curl` e `jq`: gli esempi sono in [API DevSecOps per le pipeline](devsecops-api.md#4-uno-step-di-pipeline-completo).

## 1. In Regia: il token

1. Crea un membro tecnico con il ruolo **Pipeline** e, con quel membro, un token da **Profilo → Token API** con «Inviare i dati delle pipeline» (`devsecops.write`) e, se la pipeline chiede il gate, «Chiedere il gate di rilascio» (`devsecops.gate`). I dettagli: [Il token API](api.md#il-token-api).
2. Il nome del **servizio** in Regia è di solito il nome del repository. Se il servizio non c'è ancora, nasce al primo invio; poi lo si associa all'applicazione in **Configurazione → DevSecOps** (o lo si dichiara nell'invio con `application`).

## 2. Nel CI: i segreti

- `REGIA_TOKEN`: il token appena creato.
- `REGIA_URL`: l'indirizzo di Regia, per esempio `https://regia.azienda.it` (nel workflow riusabile è l'input `regia-url`).

Su GitHub: **Settings → Secrets and variables → Actions** del repository, oppure una volta sola nell'organizzazione. Su Gitea il segreto si può mettere una volta sola per l'utente o l'organizzazione proprietaria.

## 3a. GitHub Actions: il workflow riusabile

Il workflow `vulnerabilita.yml` di `ivseb/regia-pipeline` genera lo SBOM CycloneDX con syft, lo analizza con grype e manda a Regia sia lo SBOM (`POST /api/v1/devsecops/sboms`) sia il report (`POST /api/v1/devsecops/vuln-reports`). Analizza un'immagine pubblicata oppure, senza immagine, il sorgente.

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

## 3b. Gitea Actions

Nel repository `ivseb/regia-pipeline` c'è `gitea/vulnerabilita.yml`: si copia in `.gitea/workflows/` e si adattano `SERVIZIO` e `REGIA_URL`. Analizza il sorgente al commit di `main` (versione `git-1a2b3c4`) a ogni push, ogni settimana e quando lo chiede Regia. Accetta gli stessi input di `workflow_dispatch` del workflow per GitHub, e dice a Regia quando parte e com'è finita. Manda anche il ramo analizzato e, quando l'analisi la chiede Regia per un ambiente, quell'ambiente. Serve Gitea 1.23 o successivo perché Regia possa avviarlo.

## 3c. Altri CI

Gli stessi invii si fanno con `curl`: lo step completo (SBOM, analisi, rilascio) è in [Uno step di pipeline completo](devsecops-api.md#4-uno-step-di-pipeline-completo). Per i CI senza connettore manda anche i commit (`POST /api/v1/devsecops/commits`): così la scheda delle richieste sa in che rilascio è andato il codice.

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

`200` vuol dire `pass` o `warn`, `409` vuol dire `fail`. Le regole si scrivono in **Configurazione → Gate di rilascio**; all'inizio conviene la modalità «avvisa», che non blocca mai. Tutto il resto: [Il gate di rilascio](devsecops-api.md#4-bis-il-gate-di-rilascio).

**Dopo i test**, il file JUnit:

```bash
curl -fsS -X POST "$REGIA_URL/api/v1/testing/junit?application=PAY&version=$VERSION&environment=ci&change=$CHANGE" \
  -H "Authorization: Bearer $REGIA_TOKEN" -H 'Content-Type: application/xml' \
  --data-binary @build/test-results/junit.xml
```

Vedi [API dei test automatici](api-test.md).

## 5. «Rilancia l'analisi» e «Prepara la correzione»

Regia può avviare nel CI due azioni, e solo quelle: **Rilancia l'analisi** (`rescan`) e **Prepara la correzione** (`prepare_fix`). Mai in produzione: la produzione passa solo dal gate.

In Regia, chi fa sicurezza va in **Configurazione → Regole delle vulnerabilità → Azioni consentite**:

1. **Aggiungi un'azione:** l'azione, il **motore** (GitHub Actions, Gitea Actions o GitLab CI), l'**integrazione** del connettore, il **file del workflow** (per esempio `.github/workflows/regia-vulnerabilita.yml`) e il **ramo** (`main`). **Crea l'azione.**
2. **Credenziale di avvio**, separata da quella di lettura:
   - su GitHub non serve se l'organizzazione usa la App «azioni» (vedi [Connettore GitHub](devsecops-github.md)); altrimenti un token con il solo permesso «Actions» in scrittura;
   - su Gitea un token con la scrittura sul repository;
   - su GitLab un *trigger token* del progetto.
   Senza credenziale l'azione resta «Solo lettura».
3. **Verifica i file:** Regia legge il file in ogni repository e ne mostra il contenuto (lo SHA). **Approva** quello giusto. Se il file cambia, l'azione si ferma («File cambiato») finché non si approva il nuovo contenuto.
4. In **Limiti** si cambiano le richieste all'ora per servizio (6) e per organizzazione (60) e i minuti in cui una riuscita vale ancora (30).

Nel CI il workflow riceve gli input `regia_operation`, `cve`, `package`, `fix_branch` ed `environment` (su GitLab come variabili `REGIA_OPERATION` e simili) e dice a Regia com'è andata con `POST /api/v1/devsecops/ops/requests/{OP-12}/status`. Il workflow riusabile lo fa da solo quando riceve `regia-operation`. Per «Prepara la correzione» il correttore lavora sul ramo `fix_branch` e manda il resoconto `POST /api/v1/devsecops/fix-attempts`, che chiude la richiesta.

Da quel momento compaiono i pulsanti **Rilancia l'analisi** e **Prepara la correzione** nel dettaglio di una vulnerabilità, nella vista per CVE, nelle campagne e nell'elenco dei servizi della pagina DevSecOps. Li usano il team dell'applicazione, la sicurezza e il fornitore sulle applicazioni che gli sono affidate.

## Come verificare che funziona

1. Lancia il workflow a mano (su GitHub: **Actions → Vulnerabilità (Regia) → Run workflow**). Il job finisce verde.
2. In Regia apri **DevSecOps → Vulnerabilità → Prepara le vulnerabilità**: per l'applicazione, i passi 2 (SBOM e scansione) e 3 (scansione settimanale) diventano «fatto» dopo il primo invio di un rilascio e di una scansione periodica. Vedi [Prepara le vulnerabilità](prepara-vulnerabilita.md).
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
| operazione «In corso» per ore | il workflow non manda lo stato | passa `regia-operation` al workflow riusabile, o aggiungi la chiamata `…/status` |
| su Gitea l'avvio fallisce | Gitea più vecchio della 1.23, o token senza scrittura | aggiorna Gitea; rifai il token |
