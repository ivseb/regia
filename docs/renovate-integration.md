# Renovate

Renovate propone gli aggiornamenti delle dipendenze con delle pull request. Regia lo **governa**: scrive per ogni servizio il `renovate.json` che segue le regole della sicurezza, ferma i pacchetti che una correzione sta già toccando, e mostra le pull request aperte dai robot con quelle da guardare prima di unirle. Regia non esegue Renovate e non unisce mai niente.

Due modi di far girare Renovate, entrambi supportati:

- **l'app di Mend su GitHub** (Renovate ospitato): si installa sui repository e legge il `renovate.json` del repository;
- **Renovate self-hosted**: gira nel vostro CI o su un server, con un utente suo (tipico con Gitea o GitLab).

Vale anche per **Dependabot**: le sue pull request si leggono allo stesso modo, ma la configurazione generata è solo per Renovate.

## 1. In Regia: le regole

**Configurazione → Regole delle vulnerabilità → Renovate**, per chi fa sicurezza (`devsecops.vuln`). Le regole valgono per criticità dell'applicazione:

| Regola | Cosa decide |
|---|---|
| Giorni di stabilità | quanti giorni deve avere una versione prima che Renovate la proponga |
| Si unisce da sé | cosa entra senza revisione, solo dentro gli intervalli già dichiarati. Sulle applicazioni critiche niente; le versioni 0.x mai |
| Quando propone, fuso orario | gli orari in cui Renovate lavora |
| Raggruppare gli aggiornamenti non principali | una proposta per gestore di pacchetti con le versioni minori e le correzioni |
| Proposte aperte insieme | il limite (0 = senza limite) |
| Le versioni principali aspettano un sì | le major si approvano dal pannello di Renovate (Dependency Dashboard) prima di diventare una proposta |
| Niente override proposti da Renovate | Renovate non tocca `overrides` e `resolutions`: le forzature passano dalle [correzioni giudicate](vulnerabilities.md#2-correzioni-giudicate) |
| Fermare i pacchetti sotto correzione | finché una correzione è in corso su un pacchetto, Renovate non lo tocca in quel servizio |

**Salva le regole di Renovate.** La pagina mostra il file che ne esce per un'applicazione a criticità media. Lo stesso servizio con le stesse regole dà sempre lo stesso file, byte per byte.

Con il raggruppamento attivo, Go, npm, i requisiti Python e i Dockerfile hanno ciascuno una proposta distinta. I file dello stesso gestore condividono la proposta.

### Vincoli di compatibilità del repository

Regia conserva i limiti di versione dell’ultimo file letto quando propone un aggiornamento della configurazione. Per limitare una dipendenza, aggiungi in `packageRules` una regola con un solo nome di pacchetto in `matchPackageNames`, un solo percorso in `matchFileNames` e l’intervallo in `allowedVersions`. Usa nomi letterali e indica il motivo in `description`. Regia scarta le regole locali con altri campi. I blocchi per le correzioni in corso restano validi.

Per esempio, nel repository di Regia il limite `<2.4` per NumPy riguarda solo `deploy/ocr/requirements.txt` e dipende da PaddleX 3.8. Quando aggiorni PaddleX, ricontrolla il limite. Il vincolo `3.10.x` per `actions/python-versions` mantiene la prova degli script sulla versione minima dichiarata.

## 2. Portare il file nel repository

Nel dettaglio dell'applicazione, scheda **Servizi e rilasci**, sezione **Renovate** del servizio:

- **Rileggi dal repository** legge il file attuale (`renovate.json`, `.github/renovate.json`, `.gitea/renovate.json` su Gitea, `.renovaterc.json`, `.renovaterc`) e lo confronta con quello generato: «usa la configurazione di Regia», «configurazione diversa» (con le chiavi che cambiano), «non ha un file di Renovate», «non si legge».
- **Proponi la configurazione** apre un ramo nuovo `regia/renovate-…` con un solo commit e una pull request verso il ramo principale. Mai scritture sul ramo principale, mai unioni: la pull request la rivede e la unisce una persona.
  - **GitHub:** serve la App «azioni» oppure una App di lettura con «Contents» e «Pull requests» in scrittura. Vedi [Connettore GitHub](devsecops-github.md).
  - **Gitea:** il token dell'integrazione deve poter scrivere nel repository (Gitea 1.20 o successivo). Vedi [Connettore Gitea](devsecops-gitea.md).
- **Copia il file**, dove il repository non è collegato (per esempio su GitLab): lo copi tu con una pull request.

Il file porta una descrizione che lo dice: «Generato da Regia dalla politica di Renovate». Le modifiche si fanno in Regia; il repository si riallinea con una nuova pull request.

Un CI può anche scaricarlo e confrontarlo da sé:

```bash
curl -fsS "$REGIA_URL/api/v1/devsecops/renovate-config?repository=pagamenti/gateway&format=file" \
  -H "Authorization: Bearer $REGIA_TOKEN" -o renovate.json.regia
diff -q renovate.json renovate.json.regia || echo "renovate.json diverso da quello di Regia"
```

## 3. Far arrivare a Regia le pull request dei robot

**Con un connettore GitHub o Gitea non serve niente**: a ogni sincronizzazione il connettore legge le pull request aperte e tiene quelle di `renovate[bot]`, `dependabot[bot]` e degli autori in più. Il `ref` è il nome del ramo della pull request.

- **App di Mend su GitHub:** l'autore è `renovate[bot]`, già riconosciuto.
- **Renovate self-hosted:** l'autore è l'utente con cui gira (per esempio `renovate`). Aggiungilo nella scheda dell'integrazione, campo **Autori degli aggiornamenti** (uno per riga).

**Senza connettore** (GitLab, altri CI), uno step dopo il giro di Renovate manda l'elenco completo delle pull request aperte con `POST /api/v1/devsecops/dependency-updates`: quelle che non compaiono più si considerano chiuse. Esempio e campi: [Aggiornamenti delle dipendenze](devsecops-api.md#aggiornamenti-delle-dipendenze--post-apiv1devsecopsdependency-updates).

**Aggiornamenti da approvare.** Con `dependencyDashboardApproval` Renovate trova gli aggiornamenti, li elenca nell'issue «Dependency Dashboard» e apre la pull request solo quando qualcuno spunta la casella. I connettori leggono solo le pull request, quindi queste voci non li vedono: arrivano dalla pipeline (`regia-ci updates`, o il contratto sopra) con `state: pending_approval` e, come `url`, l'issue del cruscotto. In Regia sono marcate «Da approvare»; quando la pull request si apre, il prossimo invio le segna `open`. Attenzione: l'invio della pipeline è l'elenco completo, quindi deve includere anche le pull request aperte, altrimenti si chiudono.

## 4. Renovate self-hosted: la configurazione del robot

Per Renovate self-hosted servono le solite cose di Renovate: un utente (o un token) con cui apre le pull request, e il giro programmato. Regia aggiunge solo il `renovate.json` di ogni repository. Due consigli:

- non mettere nella configurazione globale del robot regole che contraddicono quelle del repository (per esempio `automerge` sempre acceso): vince quella più specifica, e Regia vede solo il file del repository;
- se il robot gira nel CI, lo stesso job può poi mandare a Regia l'elenco delle pull request aperte (sezione 3), così non serve aspettare la sincronizzazione del connettore.

## Come verificare che funziona

1. Nella sezione Renovate del servizio il confronto dice «Il repository usa la configurazione di Regia» (dopo l'unione della pull request e «Rileggi dal repository»).
2. In **DevSecOps → Dettagli tecnici → Vulnerabilità → Prepara le vulnerabilità** il passo 5, «Aggiornamenti automatici come la politica», è fatto.
3. La vista **Aggiornamenti** della pagina Vulnerabilità elenca le pull request aperte dei robot, con applicazione, servizio, robot, tipo, pacchetti, età e rischio. In rosso quelle da guardare: toccano un pacchetto fermo per una correzione o introducono un override.
4. Su GitHub o Gitea, nella pull request di Renovate, il pannello (Dependency Dashboard) è un'issue aperta del repository.

## Errori tipici

| Sintomo o messaggio | Perché | Rimedio |
|---|---|---|
| «le credenziali di GitHub non permettono di scrivere nel repository… Copia il file e apri la pull request a mano» | la App di lettura non ha i permessi di scrittura e manca la App «azioni» | crea la App «azioni» dalla scheda GitHub, oppure copia il file |
| «il token di Gitea non permette di scrivere nel repository…» | il token dell'integrazione Gitea è di sola lettura | dai la scrittura al token, oppure copia il file |
| «il repository ha già questa configurazione: non c'è niente da proporre» | non è un errore | niente da fare |
| «Il repository non è ancora stato letto» | nessuna lettura dal repository e nessun invio dal CI | «Rileggi dal repository», o manda `config` con gli aggiornamenti |
| «Dal repository arrivano pull request di Dependabot» | il repository usa Dependabot | la configurazione generata vale per Renovate: decidi quale robot tenere |
| la vista Aggiornamenti è vuota con Renovate self-hosted | l'utente del robot non è tra gli autori | aggiungilo in «Autori degli aggiornamenti» |
| Renovate chiede di migrare la configurazione | file generato da una versione vecchia di Regia | aggiorna Regia e riproponi il file |
