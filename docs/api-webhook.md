# Webhook

I webhook vanno in due direzioni. **In uscita**: Regia avvisa un altro sistema quando succede qualcosa (una richiesta cambia fase, arriva un'approvazione). **In arrivo**: GitHub, GitLab, Gitea e ServiceNow avvisano Regia, che rilegge subito invece di aspettare il giro periodico. Regole comuni: [API per le integrazioni](api.md).

## In uscita: Regia avvisa un altro sistema

### Configurarlo

**Configurazione → Integrazioni → Webhook**, con il permesso «Amministrare l'organizzazione» e una sessione (non si configura con un token API).

1. **Nuovo webhook:** nome, indirizzo `https://` del sistema che ascolta, eventi.
2. Facoltativo, un **filtro** nel linguaggio delle condizioni dei processi, sull'elemento: per esempio solo le richieste di un'unità. Al massimo 2000 caratteri.
3. Alla creazione Regia mostra il **segreto** (`whsec_…`) una volta sola: copialo nel sistema che riceve. «Nuovo segreto» lo sostituisce; il vecchio smette di valere.
4. **Invia una prova** manda l'evento `ping`. La scheda mostra le **consegne** con lo stato, la risposta e la durata; «Reinvia» rimanda una consegna con lo stesso corpo e lo stesso id evento.

### Eventi

| Evento | Quando | `data` |
|---|---|---|
| `element.created` | un elemento è stato creato | `{phase}` |
| `element.phase_changed` | un elemento è passato a un'altra fase | `{from, to, comment}` |
| `comment.created` | nuovo commento | `{comment_id, text}`, oppure `restricted: true` per un commento a visibilità ristretta |
| `attachment.added` | file allegato a un elemento | |
| `approval.decided` | una persona ha deciso un passo di approvazione | `{decision, comment, conditions}` |
| `review.completed` | un team valutatore ha dato l'esito (evento sulla richiesta) | `{review, review_type, team, outcome}` |
| `governance.decision` | un organo ha deciso su un elemento in seduta | |
| `ping` | prova dalla scheda | |

### Cosa arriva

Una `POST` con `Content-Type: application/json` e questo corpo (versione 1: i campi nuovi si aggiungono senza cambiare versione):

```json
{"version": 1, "id": "<id evento>", "type": "element.phase_changed", "occurred_at": "2026-12-04T10:00:00Z",
 "tenant": {"id": "…", "slug": "azienda", "name": "Azienda"},
 "actor": {"member_id": "…", "name": "Sara Villa"},
 "element": {"id": "…", "key": "DEM-12", "type": "business_request", "type_name": "Richiesta", "title": "Portale clienti",
             "phase": "Triage", "phase_category": "in_progress", "url": "https://regia.azienda.it/e/DEM-12"},
 "data": {"from": "Inviata", "to": "Triage", "comment": null}}
```

`element.url` c'è solo se l'istanza ha un indirizzo pubblico (`REGIA_BASE_URL`).

Intestazioni:

| Intestazione | Cosa |
|---|---|
| `X-Regia-Event` | il tipo di evento |
| `X-Regia-Event-Id` | l'id dell'evento: uguale nei reinvii, serve a non elaborarlo due volte |
| `X-Regia-Delivery` | l'id della consegna |
| `X-Regia-Signature` | `t=<secondi unix>,v1=<firma>` |

### Verificare la firma

`v1` è l'HMAC-SHA256, in esadecimale, del testo `<t>.<corpo>` con il segreto. Confronta in tempo costante e scarta i `t` più vecchi di 5 minuti. Esempio in Python:

```python
import hmac, hashlib, time

def firma_valida(segreto: str, intestazione: str, corpo: bytes) -> bool:
    parti = dict(p.split("=", 1) for p in intestazione.split(","))
    t, v1 = parti.get("t", ""), parti.get("v1", "")
    if not t.isdigit() or abs(time.time() - int(t)) > 300:
        return False
    atteso = hmac.new(segreto.encode(), t.encode() + b"." + corpo, hashlib.sha256).hexdigest()
    return hmac.compare_digest(atteso, v1)
```

Usa il corpo **così come è arrivato**, prima di qualunque conversione.

### Consegna e nuovi tentativi

- Una risposta `2xx` vuol dire consegnata. Rispondi in fretta e lavora dopo.
- Altrimenti Regia riprova dopo 30 secondi, 1, 2, 4 minuti e così via fino a 6 ore, per 10 tentativi. Poi la consegna è «fallita» e si può reinviare dalla scheda.
- I redirect non si seguono: aggiorna l'indirizzo.
- **Indirizzi ammessi:** solo `https` verso indirizzi pubblici. Rete locale, loopback, link-local (i metadati del cloud) e nomi locali sono bloccati, anche dopo la risoluzione DNS. Chi gestisce l'istanza può aprirli con `REGIA_WEBHOOK_ALLOW_PRIVATE=true`, per esempio in un laboratorio.

### Errori tipici

| Nella scheda delle consegne | Perché | Rimedio |
|---|---|---|
| «destinazione non consentita: indirizzo interno, di loopback o riservato» | l'URL punta a una rete privata o locale | usa un indirizzo pubblico, o chiedi di consentire le reti private |
| «risposta 301 …: i redirect non si seguono» | l'indirizzo è cambiato | metti quello nuovo |
| «risposta 401» o «403» | il ricevente rifiuta la firma | ricopia il segreto; controlla che la firma usi il corpo grezzo |
| «segreto illeggibile: la chiave applicativa è cambiata» | è stata persa la chiave `secrets.key` dell'istanza | «Nuovo segreto» e ricopialo nel ricevente |

## In arrivo: gli strumenti avvisano Regia

I connettori leggono comunque a intervalli. Il webhook fa arrivare prima i cambiamenti. L'indirizzo e il segreto li mostra la scheda dell'integrazione («Webhook»), e «Nuovo segreto» li cambia. La guida di ogni connettore dice quali eventi scegliere.

| Strumento | Indirizzo | Verifica | Guida |
|---|---|---|---|
| GitHub | `POST /api/v1/devsecops/github/webhook/{integrazione}` | firma `X-Hub-Signature-256` | [GitHub](devsecops-github.md) |
| GitLab | `POST /api/v1/devsecops/gitlab/webhook/{integrazione}` | token `X-Gitlab-Token` | [GitLab](devsecops-gitlab.md) |
| Gitea, Forgejo | `POST /api/v1/devsecops/gitea/webhook/{integrazione}` | firma `X-Gitea-Signature` (o `X-Hub-Signature-256`) | [Gitea](devsecops-gitea.md) |
| ServiceNow | `POST /api/v1/devsecops/servicenow/webhook/{integrazione}` | firma `X-Regia-Signature` | [ServiceNow](devsecops-servicenow.md) |

`{integrazione}` è l'identificativo dell'integrazione in Regia. Con una GitHub App creata con un clic l'indirizzo e il segreto li imposta Regia da sola.

Risposte:

- `202`: ricevuto, sincronizzazione avviata;
- `200`: consegna già ricevuta (stesso identificativo), integrazione disattivata, oppure evento che Regia non usa;
- `401`: firma o token mancante o sbagliato;
- `404`: integrazione inesistente o senza segreto del webhook;
- `413`: corpo troppo grande (5 MB; 64 KB per ServiceNow).

Lo strumento mostra queste risposte nel suo elenco delle consegne: è il primo posto da guardare se Regia non si aggiorna.
