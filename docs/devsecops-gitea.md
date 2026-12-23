# Connettore Gitea (self-hosted, anche in rete locale)

Regia legge da Gitea (e da Forgejo, che ne ha la stessa API) quello che le pipeline producono già (repository, release con i loro allegati, stati dei commit, pull request dei robot delle dipendenze) e lo collega alle applicazioni del catalogo. **Di norma non scrive su Gitea** e non esegue pipeline: le sole eccezioni, facoltative e da attivare a parte, sono le operazioni fuori produzione e la proposta della configurazione di Renovate (§7). È il fratello dei connettori [GitHub](devsecops-github.md) e [GitLab](devsecops-gitlab.md): stesso contratto, stesso `Ingestor`, stessi profili di pipeline, stessa politica di rete. Serve al pilota «repository pubblici su GitHub e quelli di un Gitea locale» nella stessa piattaforma.

Dove: **Configurazione → Gitea** (serve il permesso «Amministrare l'organizzazione»). Nella scheda dell'integrazione un elenco in cinque passi dice a che punto sei (token, prova, repository scoperti, repository associati, prima sincronizzazione) e indica il prossimo.

In breve: su Gitea si crea un token in sola lettura (§1); in Regia si prova la connessione e si associano i repository (§2); si verifica come al §8; gli errori tipici sono al §9.

## 1. Il token su Gitea

Il connettore usa un **token di accesso** di un utente. Meglio un **utente di servizio** (per esempio `regia`) che vede solo i repository da leggere, che il token di una persona.

1. In Gitea, con l'utente di servizio: *Impostazioni* → *Applicazioni* → **Genera nuovo token**.
2. **Permessi**, tutti in sola lettura:
   - `repository`: *lettura* (repository, release, tag, stati dei commit);
   - `organization`: *lettura* (per elencare i repository di un'organizzazione);
   - `user`: *lettura* (la prova di connessione legge `/user`).
   Non servono scritture né altro.
3. Copia il token: Gitea non lo mostra più. Gitea non ha scadenza obbligatoria: se la imposti, ricordati di rinnovarlo.
4. Aggiungi l'utente di servizio, con accesso in lettura, ai repository o all'organizzazione da leggere (i repository privati si vedono solo così).

Gitea **non permette di leggere i permessi di un token**: la prova di connessione verifica che il token funzioni (`/user`) e che i proprietari siano raggiungibili, ma non può dire se i permessi sono troppo larghi. Il token è cifrato con la chiave applicativa della cartella dati (`<data>/keys/secrets.key`) e **non torna mai** dalle API: l'interfaccia dice solo se c'è. Lasciando vuoto il campo in una modifica, il valore salvato resta. Nei messaggi di errore e nei log il token non compare.

## 2. Configurarlo in Regia

**Configurazione → Gitea → Nuova integrazione.**

| Campo | Valore |
|---|---|
| Indirizzo di Gitea | `https://gitea.azienda.it`, un prefisso come `https://azienda.it/gitea`, oppure `http://192.168.1.20:3000` per un Gitea in rete locale (serve **Rete interna**). Regia aggiunge `/api/v1` |
| Che cosa leggere | da 1 a **20 proprietari** (organizzazioni o utenti: `acme`, `mario`) oppure **repository** singoli (`acme/ordini`, fino a 100) |
| Token | token di accesso in sola lettura |
| Profilo di pipeline | dove la pipeline lascia i suoi allegati (§5). Senza profilo solo tag, data e autore delle release; i controlli si leggono lo stesso |
| Intervallo | ogni quanti minuti leggere (da 5 a 1440, predefinito 30) |
| Controllo «verdetto» | il controllo (contesto dello stato del commit) che decide l'esito; se vuoto conta l'insieme dei controlli |
| Ambiente dei rilasci | l'ambiente delle release quando il profilo non lo dice (vuoto: la versione risulta solo pubblicata, e dove gira lo dicono i deploy) |
| Autori degli aggiornamenti | le pull request di `renovate[bot]` e `dependabot[bot]` si leggono sempre come aggiornamenti delle dipendenze; qui si aggiungono altri autori (uno per riga), di solito l'utente con cui gira un Renovate self-hosted (per esempio `renovate`) |

Poi:

1. **Prova la connessione.** Il messaggio dice con quale istanza e con quale utente ha parlato («Connessione riuscita con Gitea 1.22.3 come «regia». Proprietario raggiungibile: acme.») e segnala credenziali rifiutate (401), proprietario o repository non visibile (404 spiegato), certificato TLS, rete.
2. **Repository → Scopri i repository.** Regia legge i proprietari (un'organizzazione con `/orgs/{org}/repos`, altrimenti un utente con `/users/{user}/repos`, con paginazione `page`/`limit`; i fork e, di norma, gli archiviati si saltano) e propone per ogni repository l'applicazione del catalogo con il nome o il codice più vicino, con il motivo. Le proposte si confermano una per una o in blocco; si può scegliere un'altra applicazione o ignorare un repository. **Solo i repository associati diventano servizi e si sincronizzano.**
3. **Sincronizzazioni → Sincronizza ora**, oppure si aspetta il job periodico.

### Rete interna, http e certificati

Come per GitHub Enterprise Server e GitLab: di default Regia chiama solo indirizzi pubblici in https (controllo sull'indirizzo a cui ci si connette davvero, dopo il DNS; stessa protezione SSRF dei webhook in uscita). Per un Gitea nella rete aziendale o di casa l'operatore imposta `REGIA_CONNECTOR_ALLOW_PRIVATE=true` e l'integrazione attiva **Rete interna**: reti private sì, **anche con `http`** (il token viaggia in chiaro sulla tua rete: valuta se è accettabile), link-local (metadati del cloud) mai. Una CA aziendale si incolla in **CA interna** (PEM). Regia non usa i proxy dalle variabili d'ambiente.

Il token parte solo verso l'istanza configurata: l'allegato di una release con un indirizzo su un altro host non si scarica, e il token si toglie dai redirect.

## 3. Webhook (facoltativi)

Il job periodico è il meccanismo principale: nelle reti aziendali i webhook spesso non arrivano. Se Gitea raggiunge Regia:

1. Nell'integrazione: **Genera il segreto del webhook**. Si mostra una volta; in alternativa lo si sceglie (da 16 caratteri) e lo si scrive nel campo.
2. In Gitea (repository o organizzazione → *Impostazioni* → *Webhook* → *Aggiungi webhook* → *Gitea*): *URL di destinazione* = l'indirizzo mostrato nell'integrazione, `https://<Regia>/api/v1/devsecops/gitea/webhook/<id>`; *Metodo* `POST`, *Tipo di contenuto* `application/json`; *Segreto* = il segreto; eventi personalizzati **Push**, **Release**, **Pull request** (e **Creazione**, per i tag).

Gitea firma il corpo con HMAC-SHA256 del segreto e manda l'esadecimale in `X-Gitea-Signature` (Regia accetta anche `X-Hub-Signature-256` con il prefisso `sha256=`): Regia ricalcola la firma e la confronta in tempo costante. Senza firma, o con una firma errata, risponde `401`; un'integrazione senza segreto risponde `404`. Ogni consegna vale una volta sola: si riconosce da `X-Gitea-Delivery`, altrimenti da `Idempotency-Key`, altrimenti dall'impronta del corpo.

Che cosa avvia:

| Evento | Sincronizzazione mirata |
|---|---|
| Push di un tag, Creazione di un tag, Release (non eliminata) | le release del repository |
| Push sul branch predefinito, Pull request unita nel branch predefinito | i controlli del repository |

Gli altri eventi, i repository non associati e i push su altri branch si ignorano con un messaggio chiaro.

## 4. Cosa legge, e quando

Il job controlla ogni minuto le integrazioni dovute e le esegue una alla volta (lease nel database: anche con più processi gira una sola sincronizzazione per integrazione). Per ogni repository associato:

| Cosa | Da dove | Ne esce |
|---|---|---|
| Release | `releases` (bozze escluse; le pre-release solo se il profilo le include), dalla più recente; il commit dal tag; gli **allegati** nominati dal profilo | `Release`, `SBOM`, `VulnReport` |
| Controlli | gli stati del commit in cima al branch predefinito (`/commits/{branch}/status`), un controllo per contesto: li scrive Gitea Actions per ogni job, o qualunque CI | `CheckRun` |
| Commit | commit e pull request unite del branch predefinito che citano la chiave di un elemento (`HL-12`); al primo giro gli ultimi 90 giorni | commit legati agli elementi (lead time DORA, blocco «Codice») |
| Aggiornamenti | pull request aperte di `renovate[bot]`, `dependabot[bot]` e degli *Autori degli aggiornamenti*: pacchetti, versioni, tipo (patch, minor, major…), senza job nel CI | aggiornamenti delle dipendenze (DevSecOps → Dettagli tecnici → Vulnerabilità → Aggiornamenti) |

**Gitea non ha «deployment»**: i deploy arrivano da altre fonti (API di push della pipeline, o GitOps). La sincronizzazione è incrementale (cursori per repository, nella stessa transazione degli oggetti) e idempotente: rileggere lo stesso dato non produce niente di nuovo. **Rileggi tutto** ignora i cursori; l'Ingestor scarta i doppioni. Commit e pull request dei robot si leggono nel giro completo (job periodico o «Sincronizza ora»), non con i webhook; con più di 200 pull request aperte in un repository gli aggiornamenti non si leggono e la sincronizzazione lo dice tra gli avvisi.

## 5. Il profilo di pipeline

Il preset **«Gitea Actions con SBOM e scansioni»** (Profili → crea dal preset) legge gli allegati `sbom.cdx.json` (CycloneDX) e `vulnerabilities.json` (grype o trivy), con tag `v*` e ambiente `prod`. Un workflow di rilascio di Gitea Actions che crea la release e carica quei due file basta. Gli allegati si nominano con i modelli `*` e `?`, come per gli altri connettori; la scheda **Profili** permette di provare il profilo su un repository senza salvare nulla (anteprima).

Se un repository pubblica più tag per versione (chart e applicazione), alla scoperta Regia chiede quale è il rilascio vero e salva la risposta come filtro dei tag del repository nel profilo, creandolo se manca: vedi «Più tag per versione» in `devsecops-github.md`.

## 6. Permessi, audit e limiti

- Lettura delle integrazioni, scoperta, sincronizzazione e anteprima: `tenant.admin` (anche con un token API); modifiche della configurazione solo con una sessione.
- Ogni creazione, modifica, cancellazione, prova, scoperta, associazione e sincronizzazione è nel registro di audit (`devsecops.gitea.*`), senza segreti.
- Al massimo 20 integrazioni Gitea per organizzazione, 20 proprietari e 100 repository singoli per integrazione.
- Gitea di norma non ha limiti di velocità; un `429` con `Retry-After` si rispetta, altrimenti la sincronizzazione si ferma con lo stato «limite di velocità» e riprende dopo.

## 7. Operazioni e Renovate

Due funzioni di Vulnerabilità usano Gitea anche per scrivere, come con GitHub. Sono facoltative: senza i token qui sotto, Regia continua a leggere soltanto.

### Operazioni fuori produzione (Gitea Actions)

Regia può avviare nel CI solo le azioni del suo catalogo («Rilancia l'analisi», «Prepara la correzione»), mai in produzione. Su Gitea l'avvio è un `workflow_dispatch` di Gitea Actions: serve **Gitea 1.23 o successivo**, con Actions attivo sul repository.

Cosa serve:

1. **Il workflow nel repository**, in `.gitea/workflows/` (va bene anche `.github/workflows/`), per esempio `.gitea/workflows/regia-rescan.yml`, con `on: workflow_dispatch` e gli input che Regia passa (`regia_operation` e gli altri dell'azione).
2. **Un token di avvio**, diverso da quello di lettura dell'integrazione. Su Gitea non ci sono App: è un token di un utente (meglio un utente di servizio, per esempio `regia-ci`) con il permesso `repository`: *lettura e scrittura*, e l'utente deve poter **scrivere** sui repository dove l'azione gira. Senza scrittura Gitea rifiuta l'avvio e l'operazione si chiude con «la credenziale di avvio non può avviare i workflow: le serve il permesso di scrittura sul repository».

Dove si mette: **Configurazione → Regole delle vulnerabilità → Azioni consentite → Aggiungi un'azione**. Scegli il motore **Gitea Actions**, l'integrazione Gitea, il file del workflow e il ramo (per esempio `main`), e incolla il token nel campo della credenziale di avvio. Regia lo conserva cifrato e non lo mostra più; si può sostituire o togliere (senza token l'azione resta in sola lettura).

Poi la sicurezza preme **Verifica i file** e **Approva** il contenuto: Regia legge lo SHA del file con il token di lettura dell'integrazione e avvia solo se il file è ancora quello approvato. Se qualcuno lo cambia, l'azione si ferma finché non viene riapprovato. L'avvio usa solo il token di avvio, mai quello di lettura. Gitea non dice quale esecuzione ha creato: nella cronologia c'è il link alla pagina delle esecuzioni del workflow (`…/actions?workflow=regia-rescan.yml`) e il CI aggiorna lo stato con un token API di Regia (`devsecops.write`).

### Renovate: lettura e proposta della configurazione

Nella scheda **Servizi e rilasci** di un'applicazione, la sezione **Renovate** di un servizio confronta il file di configurazione di Renovate del repository con quello che Regia genera dalla politica. Se il repository del servizio è tra quelli scoperti da un'integrazione Gitea attiva (stesso `proprietario/nome`), Regia:

- **rilegge** il file dal ramo principale («Rileggi dal repository») (cerca `renovate.json`, `.gitea/renovate.json`, `.github/renovate.json`, `.renovaterc.json`, `.renovaterc`): basta il token di lettura;
- **propone** la configurazione con una pull request («Proponi la configurazione»): un ramo nuovo `regia/renovate-AAAAMMGG-xxxx` con un solo commit e la pull request verso il ramo principale. Mai scritture sul ramo principale, mai unioni: la pull request la rivede e la unisce una persona. Serve **Gitea 1.20 o successivo**.

Per proporre, il **token dell'integrazione** deve poter scrivere: `repository`: *lettura e scrittura*, e l'utente deve avere la scrittura sul repository. Se non può, Regia lo dice e propone di copiare il file e aprire la pull request a mano: è la scelta giusta se preferisci tenere il token di lettura davvero in sola lettura. Se il repository ha già la stessa configurazione, Regia risponde «già allineato» e non scrive niente.

Se lo stesso repository è sia su GitHub sia su Gitea, la pull request si apre sul connettore indicato come provider del servizio (poi GitHub); l'interfaccia dice dove.

## 8. Verificare che funziona

1. **Prova la connessione** nel pannello dell'integrazione: il messaggio comincia con «Connessione riuscita con Gitea …», dice l'utente del token («come «regia»») e i proprietari o i repository raggiungibili. L'elenco in cinque passi segna «Connessione provata».
2. **Repository → Scopri i repository**: compaiono i repository dei proprietari, con le proposte. Conferma quelle giuste: il passo «Repository associati alle applicazioni» diventa fatto.
3. **Sincronizzazioni → Sincronizza ora**: l'esecuzione finisce «riuscita» e conta release, SBOM, report e controlli. «con errori» vuol dire che un repository non si è letto: il motivo è nei dettagli.
4. Nella scheda dell'applicazione compaiono i rilasci e i controlli; le pull request aperte di Renovate o Dependabot compaiono in Vulnerabilità → Aggiornamenti.
5. Con il webhook: in Gitea, nella pagina del webhook, l'elenco delle consegne recenti mostra la risposta `200` (lì si può anche mandare una consegna di prova); in Regia l'esecuzione ha l'origine «webhook».
6. Per le operazioni: dopo **Verifica i file** e **Approva**, l'azione è «Pronta». Avviata una richiesta, il link porta alle esecuzioni del workflow in Gitea.

## 9. Errori tipici

| Messaggio | Rimedio |
|---|---|
| «Gitea ha rifiutato il token (401): scaduto, revocato o sbagliato» | Genera un nuovo token (§1) e incollalo nell'integrazione. |
| «proprietario «…»: non trovato su Gitea (404) …» | Nome scritto male, oppure l'utente del token non vede l'organizzazione: aggiungilo all'organizzazione o ai repository, in lettura. |
| «Gitea ha negato l'accesso (403): al token mancano gli scope o i permessi per …» | Rigenera il token con `repository`, `organization` e `user` in lettura. |
| «serve https: il token viaggerebbe in chiaro. Per un Gitea nella rete interna attiva «Rete interna»» | Usa `https`, oppure (solo in rete privata) chiedi all'operatore `REGIA_CONNECTOR_ALLOW_PRIVATE=true` e attiva **Rete interna**. |
| «destinazione non consentita dalla protezione SSRF: indirizzo interno. Per un Gitea nella rete interna attiva «Rete interna»» | Come sopra: **Rete interna**, dopo il permesso dell'operatore. |
| «certificato TLS non valido: aggiungi la CA interna nell'integrazione» | Incolla la CA (PEM) in **CA interna**. |
| «Gitea non ha risposto in tempo» | Controlla indirizzo, porta e che Regia raggiunga Gitea dalla sua rete. |
| Webhook con risposta `401` («firma mancante o non valida (X-Gitea-Signature)») | Il segreto in Gitea non è quello di Regia: genera un nuovo segreto e copialo nel webhook. |
| Webhook con risposta `404` | L'integrazione non ha un segreto del webhook, o l'indirizzo è sbagliato: genera il segreto e copia l'indirizzo dal pannello. |
| «manca la credenziale di avvio: su Gitea serve un token con il permesso di scrittura sul repository, da impostare nell'azione» | Imposta il token di avvio nell'azione consentita (§7). |
| «la credenziale di avvio non può avviare i workflow: le serve il permesso di scrittura sul repository» | Dai all'utente del token di avvio la scrittura sul repository, con il permesso `repository` in lettura e scrittura. Serve Gitea 1.23 o successivo. |
| «su Gitea il workflow sta in .gitea/workflows/ (o .github/workflows/)» | Correggi il percorso del file nell'azione. |
| «Il file del workflow è cambiato: va riapprovato» | La sicurezza verifica i file e approva il nuovo contenuto. |
| «il token di Gitea non permette di scrivere nel repository: … Copia il file e apri la pull request a mano» | Per proporre Renovate il token dell'integrazione deve poter scrivere; se preferisci tenerlo in sola lettura, copia il file e apri la pull request a mano. |
| «il repository ha già questa configurazione: non c'è niente da proporre» | Non è un errore: Renovate è già allineato. |
