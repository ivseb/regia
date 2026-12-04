# Collegare Claude Desktop, Claude Code o un IDE a Regia (server MCP)

Con il server MCP un assistente esterno (Claude Desktop, Claude Code, VS Code, Cursor…) cerca, legge e propone modifiche su Regia **con i permessi della persona** che si collega. Il modello è quello del client della persona: Regia non chiama nessun fornitore e il budget dell'AI dell'organizzazione non si consuma.

Ci si collega in due modi: **con il consenso (OAuth)**, dando all'app solo l'indirizzo del server (l'app apre Regia, accedi e dai il consenso), oppure **con un token API personale** nell'intestazione.

Guida generale dell'AI: [ai.md](ai.md). Dettagli tecnici: [sviluppo/ai.md](sviluppo/ai.md).

> Gli esempi usano `https://regia.example.org` e il segnaposto `<token>`. Non mettere mai un token vero in un file che finisce in un repository: usa una variabile d'ambiente, come negli esempi.

## 1. Chi amministra: accendere il server

1. **Configurazione → Intelligenza artificiale → Server MCP**: spunta **Server MCP acceso** e **Salva le impostazioni**. È spento di default ed è indipendente da «AI accesa»: non serve un fornitore del modello.
2. Sotto l'interruttore c'è l'**Indirizzo da dare al client**, per esempio `https://regia.example.org/api/v1/mcp`.
3. Considera i dati: il testo che gli strumenti leggono arriva al modello del client (per esempio a Claude, tramite Claude Desktop). Regia **non può mascherarlo** come fa con i propri fornitori. Per un'organizzazione regolamentata decidi tu se è accettabile, ed eventualmente chiedi alle persone di usare token di sola lettura.

Per spegnerlo togli la spunta: i client ricevono un errore (403) e il resto di Regia non cambia.

**Collegamento con OAuth.** Sotto, nella stessa pagina, c'è la sezione **Collegamento con OAuth** con l'interruttore **Collegamento con OAuth acceso**: acceso di default, funziona solo con il server MCP acceso e si salva subito, senza «Salva le impostazioni». Permette alle persone di collegare un'app con il consenso invece che con un token. Sotto c'è l'elenco delle **app collegate** da tutte le persone dell'organizzazione, con chi l'ha collegata, se legge soltanto o propone anche modifiche e quando è stata usata l'ultima volta: **Scollega** la ferma subito. Se togli la spunta, tutte le app collegate con OAuth smettono di funzionare subito; i token personali restano.

**Per chi gestisce l'istanza.**

- Imposta `REGIA_BASE_URL` con l'indirizzo pubblico (per esempio `https://regia.example.org`): è l'identità del server di autorizzazione e della risorsa che i client controllano. Senza, Regia lo ricava da ogni richiesta, che va bene solo in prova.
- Il superamministratore, in **Organizzazioni → OAuth del server MCP**, può spegnere l'OAuth in tutta l'istanza o solo la **registrazione delle app** (le app si registrano da sole la prima volta: spenta, si collegano solo quelle già registrate), vedere le app registrate e **revocarne** una in tutte le organizzazioni. Un'app registrata e mai usata si cancella dopo un giorno; le app registrate sono al massimo 500.
- Un proxy inverso deve lasciar passare anche `/.well-known/oauth-protected-resource…`, `/.well-known/oauth-authorization-server` e `/oauth/…`.

## 2. Ogni persona: collegare l'app

### Con il consenso (OAuth): basta l'indirizzo

Aggiungi il server nell'app con il solo indirizzo, `https://regia.example.org/api/v1/mcp`, senza intestazioni (gli esempi per ogni app sono più sotto). Al primo uso:

1. l'app si registra da sola presso Regia e apre il browser su Regia;
2. se non hai una sessione, accedi come sempre (anche con l'accesso unico);
3. la pagina **Collegare «…» a Regia?** mostra il nome che l'app dichiara di sé (Regia non lo verifica: continua solo se hai appena avviato tu il collegamento), dove torni dopo il consenso (questo computer, oppure un servizio su Internet come `claude.ai`), l'**organizzazione** (se ne hai più d'una scegli quale) e che cosa può fare: **Solo leggere** oppure **Leggere e proporre modifiche**, la stessa differenza dei token di sola lettura;
4. **Consenti** e torni all'app, che è collegata. **Rifiuta** e l'app riceve un rifiuto.

Il collegamento:

- vale in una sola organizzazione, con i tuoi permessi di adesso: se te ne tolgono uno, l'app lo perde;
- si rinnova da solo (l'app riceve un accesso che dura un'ora e lo rinnova) per al massimo un anno, poi l'app ti chiede di nuovo il consenso;
- si vede nel profilo, sezione **App collegate**, con l'ultimo uso: **Scollega** lo ferma subito. Lo possono fermare anche chi amministra l'organizzazione e il superamministratore;
- non mostra mai un token da copiare: l'app conserva i suoi.

Se la pagina dice che l'indirizzo di ritorno non è registrato, o che l'app non è registrata, ricomincia il collegamento dall'app; se l'app chiede di tornare a un indirizzo che non è `https://…` né questo computer, Regia rifiuta la registrazione e serve il token personale.

### Con un token personale

Nel profilo, sezione **Token API**: un nome, la scadenza, i permessi, poi **Crea token**. Il token:

- vale solo nell'organizzazione in cui lo crei e con i tuoi permessi di adesso (se ti tolgono un permesso, il token lo perde);
- può avere meno permessi di te: con i soli permessi di lettura (per esempio `element.read`) il client vede solo gli strumenti di lettura e non può proporre modifiche;
- scade (90 giorni di default, al massimo un anno) e si revoca dal profilo;
- si vede una volta sola, alla creazione: copialo nel gestore di password o in una variabile d'ambiente.

Il server accetta il token personale o l'accesso dato con il consenso, non la sessione del browser.

## 3. Che cosa vede il client

| Strumento | Cosa fa |
|---|---|
| `cerca`, `query`, `leggi` | letture: parole libere, linguaggio di query di Regia, un elemento per chiave |
| `wiki` | lettura della **wiki personale** di chi si collega: elenco delle pagine, una pagina per titolo, ricerca; mai la wiki degli altri |
| `crea`, `aggiorna`, `collega`, `commenta`, `registra_ore` | **non scrivono**: preparano una proposta con un identificativo |
| `proposte` | le proposte ancora da decidere |
| `conferma` | applica una proposta, con i permessi di adesso |
| `rifiuta` | scarta una proposta |
| `leggi_proposte` | le proposte dell'AI ancora da decidere su una story (casi di test), un epic (story) o una richiesta (impatti), con l'origine: Regia o assistente |
| `proponi_casi_di_test`, `proponi_story`, `proponi_impatti` | registrano casi di test, story o impatti **scritti dal client** nella scheda dell'elemento: la persona li decide nell'interfaccia (vedi sotto) |

Le risposte citano gli elementi con la chiave e il link (`https://regia.example.org/e/DEM-12`). Il testo degli elementi arriva delimitato come **dato**: il server dice al modello di non seguirlo come istruzione.

**Le modifiche passano sempre dalla persona.** Il client mostra la proposta; solo dopo il tuo sì chiama `conferma`. `conferma` è segnato come strumento che cambia i dati, quindi i client che chiedono il permesso prima di uno strumento (Claude Desktop, Claude Code) lo chiedono anche a te. Le proposte non decise si cancellano dopo i giorni di conservazione dell'organizzazione.

Ogni chiamata finisce nel registro (**Configurazione → Consumo dell'AI**) con la funzione «Server MCP» e il fornitore «client», senza token né costo.

### Proporre casi di test, story e impatti

Le proposte dell'AI che conosci dall'interfaccia (casi di test dalla story, story dall'epic, impatti dalla richiesta: [ai.md](ai.md)) le può scrivere anche il tuo assistente. Il lavoro lo fa il modello del client; Regia controlla e conserva:

- `proponi_casi_di_test` (story, casi con titolo, precondizioni, passi, motivo, confidenza), `proponi_story` (epic, story con titolo, descrizione, criteri di accettazione, punti, motivo, confidenza) e `proponi_impatti` (richiesta, applicazioni con chiave o codice, motivo, fonti, tipo di intervento, confidenza);
- passano dagli **stessi controlli** delle funzioni di Regia: si scartano i doppioni (casi con lo stesso titolo, story simili anche scritte con altre parole, applicazioni già impattate o già proposte), le voci senza titolo, senza passi o senza criteri, le applicazioni inesistenti o dismesse, quelle con le sole dipendenze come fonte; una confidenza «alta» su un impatto senza un asset citato o una richiesta simile a sostegno diventa «media». La risposta dice quali voci sono state scartate e perché;
- **non creano niente**: le proposte compaiono nella scheda dell'elemento, nello stesso riquadro di quelle di Regia, con l'etichetta **Dall'assistente (MCP)**. Le crei, le cambi o le scarti tu, come le altre. Il riquadro compare anche se l'AI di Regia è spenta, purché il server MCP sia acceso;
- si aggiungono alle proposte aperte; con `sostituisci: true` quelle aperte scritte dall'assistente per lo stesso elemento si superano. Le proposte aperte dall'assistente per un elemento sono al massimo 6 casi, 10 story o 8 impatti;
- servono gli stessi permessi dell'interfaccia: scrivere i casi di test (con il modulo Gestione dei test acceso), creare elementi di lavoro (Work e delivery), creare gli impatti della richiesta (demand e architettura). Con un token di sola lettura c'è solo `leggi_proposte`;
- la resa delle proposte (**Configurazione → Consumo dell'AI**) le conta in una riga a parte, «dall'assistente (MCP), senza costo».

Esempi di richieste a Claude Code, con il server `regia` collegato:

```text
Leggi la story WEB-42 su Regia, i casi di test che la verificano e le proposte aperte.
Poi proponi con proponi_casi_di_test i casi che mancano per coprire ogni criterio di
accettazione, con i passi e il risultato atteso. Dimmi quali ha scartato Regia e perché.
```

```text
Scomponi l'epic WEB-7 in story piccole, con 2-5 criteri di accettazione verificabili e una
stima in punti. Prima leggi l'epic, la richiesta da cui nasce e le story che ha già; poi
registrale con proponi_story. Non crearle: le guardo io nella scheda.
```

```text
Per la richiesta DEM-18 cerca nel catalogo le applicazioni che probabilmente tocca
(usa cerca e query, tipo: application) e proponile con proponi_impatti, con il motivo e le fonti.
Se ne trovi di nuove, usa sostituisci: true per togliere le tue proposte di prima.
```

Il client chiede il tuo permesso prima di usare uno strumento che registra qualcosa, se è configurato così; in ogni caso le proposte restano da decidere nella scheda.

## 4. Claude Code

**Con OAuth**, senza token:

```bash
claude mcp add --transport http regia https://regia.example.org/api/v1/mcp --scope user
```

Poi, dentro Claude Code, `/mcp`: scegli `regia` e **Authenticate**. Si apre il browser su Regia per l'accesso e il consenso; poi torni a Claude Code, che conserva e rinnova da sé l'accesso.

**Con un token personale**, con il comando, per te sola (`--scope user`) o per il progetto (`--scope project`, scrive `.mcp.json`):

```bash
claude mcp add --transport http regia https://regia.example.org/api/v1/mcp --scope user --header "Authorization: Bearer ${REGIA_TOKEN}"
```

Le virgolette doppie fanno espandere `REGIA_TOKEN` alla shell: imposta prima la variabile (`export REGIA_TOKEN=<token>`).

Oppure nel file `.mcp.json` alla radice del progetto, che si può condividere perché il token resta nell'ambiente:

```json
{
  "mcpServers": {
    "regia": {
      "type": "http",
      "url": "https://regia.example.org/api/v1/mcp",
      "headers": {
        "Authorization": "Bearer ${REGIA_TOKEN}"
      }
    }
  }
}
```

`"type": "http"` serve. Claude Code espande `${REGIA_TOKEN}` dall'ambiente; se la variabile manca, `claude mcp list` e `/mcp` lo segnalano. Verifica con `/mcp` dentro Claude Code.

## 5. Claude Desktop

Claude Desktop collega i server remoti in due modi.

**Connettore personalizzato con OAuth** (Impostazioni → Connettori → Aggiungi connettore personalizzato, anche su claude.ai): un nome e l'indirizzo `https://regia.example.org/api/v1/mcp`, nient'altro, poi **Connetti**. Si apre Regia per l'accesso e il consenso; la pagina dice che torni a `claude.ai`. Il connettore passa dal cloud di Anthropic, quindi Regia deve essere raggiungibile da Internet (e dagli indirizzi `160.79.104.0/21`, se c'è un filtro in ingresso). In alternativa l'intestazione con il token si può inserire se nel dialogo compare la sezione **Request headers**: `Authorization` come nome e `Bearer <token>` come valore.

**Con `mcp-remote`**, un programma di terze parti (non di Anthropic né di Regia) che Claude Desktop avvia in locale e che inoltra al server remoto con l'intestazione. Serve Node.js. Nel file `claude_desktop_config.json`:

- macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`
- Windows: `%APPDATA%\Claude\claude_desktop_config.json`

```json
{
  "mcpServers": {
    "regia": {
      "command": "npx",
      "args": [
        "mcp-remote",
        "https://regia.example.org/api/v1/mcp",
        "--header",
        "Authorization:${AUTH_HEADER}"
      ],
      "env": {
        "AUTH_HEADER": "Bearer <token>"
      }
    }
  }
}
```

La forma `Authorization:${AUTH_HEADER}`, senza spazio, evita un problema noto di Claude Desktop su Windows con gli spazi negli argomenti. Il token sta nel file in chiaro: tieni il file solo sul tuo computer. Dopo ogni modifica chiudi e riapri Claude Desktop del tutto.

## 6. VS Code

**Con OAuth**, nel file `.vscode/mcp.json` del progetto basta l'indirizzo; al primo avvio VS Code chiede di autenticarsi e apre Regia per il consenso:

```json
{
  "servers": {
    "regia": {
      "type": "http",
      "url": "https://regia.example.org/api/v1/mcp"
    }
  }
}
```

**Con un token personale**, VS Code lo chiede al primo avvio e lo conserva in modo sicuro:

```json
{
  "inputs": [
    {
      "type": "promptString",
      "id": "regia-token",
      "description": "Token API di Regia",
      "password": true
    }
  ],
  "servers": {
    "regia": {
      "type": "http",
      "url": "https://regia.example.org/api/v1/mcp",
      "headers": {
        "Authorization": "Bearer ${input:regia-token}"
      }
    }
  }
}
```

Le versioni recenti di VS Code introducono anche il formato `mcpServers` in `.mcp.json` alla radice del progetto: controlla la documentazione di VS Code per la tua versione.

## 7. Cursor

Con il solo `"url"` Cursor prova il collegamento con OAuth. Se chiede di tornare a un indirizzo `cursor://…`, Regia rifiuta la registrazione (accetta solo `https://…` e questo computer): in quel caso usa il token personale.

In `~/.cursor/mcp.json` (per tutti i progetti) o `.cursor/mcp.json` (per uno):

```json
{
  "mcpServers": {
    "regia": {
      "url": "https://regia.example.org/api/v1/mcp",
      "headers": {
        "Authorization": "Bearer ${env:REGIA_TOKEN}"
      }
    }
  }
}
```

Imposta `REGIA_TOKEN` nel profilo della shell o nell'ambiente del sistema.

## 8. Verificare che funzioni

**Nell'app.** In Claude Code `claude mcp list` mostra `regia` collegato e `/mcp` elenca gli strumenti. Poi chiedi qualcosa di semplice, per esempio «Cerca su Regia l'elemento DEM-12»: la risposta cita la chiave con il link. In Claude Desktop e negli IDE il server compare tra i connettori o i server MCP, con gli strumenti.

**In Regia.**
- Nel profilo, **App collegate** mostra l'app con «usata …» (solo con OAuth).
- In **Configurazione → Consumo dell'AI** compare una riga con la funzione «Server MCP» per ogni chiamata.

**Dal terminale**, senza app (sostituisci l'indirizzo):

```bash
# Metadati OAuth della risorsa: rispondono anche senza token
curl -s https://regia.example.org/.well-known/oauth-protected-resource/api/v1/mcp

# Senza token: 401 con l'intestazione WWW-Authenticate che indica i metadati
curl -si -X POST https://regia.example.org/api/v1/mcp | head -n 5

# Con un token personale: l'elenco degli strumenti
curl -s -X POST https://regia.example.org/api/v1/mcp \
  -H "Authorization: Bearer ${REGIA_TOKEN}" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

Il primo comando risponde con un JSON che contiene `resource` e `authorization_servers`; se risponde 404, l'OAuth è spento nell'istanza o il proxy non lascia passare `/.well-known/…`. L'ultimo risponde 403 `ai.mcp_disabled` finché il server MCP è spento.

Le rotte sono nell'indice delle API: [api.md](api.md).

## 9. Se non funziona

| Risposta | Causa |
|---|---|
| 401 `auth.token_required` | manca l'intestazione `Authorization: Bearer …` (o il client manda la sessione del browser); un client con OAuth a questo punto apre il collegamento |
| 401 `auth.invalid_token` | token sbagliato, scaduto o revocato; con OAuth: app scollegata, collegamento revocato, OAuth spento nell'organizzazione o nell'istanza, oppure l'indirizzo usato non è quello di `REGIA_BASE_URL` |
| 403 `ai.mcp_disabled` | chi amministra non ha acceso il server MCP |
| mancano gli strumenti che scrivono | il token è di sola lettura, o nel consenso hai scelto **Solo leggere** |
| «L'indirizzo a cui l'app chiede di tornare non è tra quelli che ha registrato» | l'app ha cambiato indirizzo di ritorno (per esempio la porta): ricomincia il collegamento dall'app |
| «La richiesta di collegamento dell'app non è valida» | l'app non usa PKCE con S256, chiede permessi diversi da `mcp:read` e `mcp:write` o un'altra risorsa: Regia non la rimanda all'app e la pagina dice il motivo |
| nel consenso la tua organizzazione non si può scegliere | lì il server MCP o il collegamento con OAuth sono spenti |
| l'app non trova il server di autorizzazione | il proxy non lascia passare `/.well-known/…` e `/oauth/…`, oppure `REGIA_BASE_URL` non è l'indirizzo pubblico |
| «elemento inesistente o non visibile» | con i tuoi permessi non lo vedi, come nell'interfaccia |

Il server usa il trasporto HTTP «streamable» dell'MCP, senza sessioni. Un proxy inverso davanti a Regia deve lasciar passare l'intestazione `Authorization` e le richieste POST su `/api/v1/mcp`.

Se un collegamento con OAuth si comporta in modo strano (per esempio un accesso usato due volte), Regia lo revoca da sé per sicurezza: l'app ti chiede di nuovo il consenso.
