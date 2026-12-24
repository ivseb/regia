# API per le integrazioni

Le API che Regia offre ai sistemi esterni: pipeline di CI/CD, strumenti di sicurezza, IdP, servizi che ricevono eventi, assistenti AI. Qui trovi come autenticarsi, le regole comuni e dove sta il riferimento di ogni area.

Le altre rotte sotto `/api/v1/` servono all'interfaccia di Regia. Non sono un contratto: cambiano con l'interfaccia, senza preavviso. Per un'integrazione usa solo quelle elencate qui.

## Le aree

| Area | Chi la chiama | Riferimento |
|---|---|---|
| Dati delle pipeline: servizi, controlli, SBOM, vulnerabilità, rilasci, deploy, commit | la pipeline, con un token | [API DevSecOps per le pipeline](devsecops-api.md) |
| Gate di rilascio: si può andare in produzione? | la pipeline, prima del deploy | [Il gate di rilascio](devsecops-api.md#4-bis-il-gate-di-rilascio) |
| Correzioni, Renovate e aggiornamenti delle dipendenze | il correttore del CI, Renovate, uno step del CI | [Correzione](devsecops-api.md#correzione--post-apiv1devsecopsfix-attempts) e seguenti |
| Operazioni avviate da Regia: lo stato dell'esecuzione | il workflow avviato da Regia | [Operazioni](devsecops-api.md#4-ter-le-operazioni-avviate-da-regia) |
| Test automatici (JUnit) | la pipeline, dopo i test | [API dei test automatici](api-test.md) |
| Persone e gruppi dall'IdP (SCIM 2.0), conti delle applicazioni | l'IdP, un connettore o uno script | [API di identità e accessi](api-access.md) |
| Eventi verso un altro sistema (webhook in uscita), webhook in arrivo dai connettori | un servizio che ascolta; GitHub, GitLab, Gitea, ServiceNow | [Webhook](api-webhook.md) |
| Assistente AI collegato a Regia (MCP) | Claude Desktop, Claude Code, un IDE | [Server MCP](ai-mcp.md) |
| Stato del servizio | il monitoraggio, il bilanciatore | [qui sotto](#stato-del-servizio) |

Le guide passo passo per collegare ogni strumento sono nel menu «Connettori» e in [Integrazioni passo passo](#integrazioni-passo-passo).

## Il token API

Un sistema esterno si presenta con un **token API** personale:

```
Authorization: Bearer myt_…
```

- Per la pipeline di una sola applicazione c'è una chiave apposta (`myk_…`), che non dipende da una persona: [La chiave di una sola applicazione](devsecops-api.md#la-chiave-di-una-sola-applicazione).
- Il token nasce da **Profilo → Token API**, con una sessione: un token non crea altri token.
- Si scelgono un **nome**, la **scadenza** (90 giorni se non la cambi, al massimo 1 anno) e i **permessi**: «Tutti i miei permessi in questa organizzazione» oppure «Solo alcuni».
- Il token si mostra **una volta sola**, alla creazione. Nel database resta solo la sua impronta (sha256).
- Vale **solo nell'organizzazione** in cui è stato creato, per la persona che l'ha creato.
- I permessi del token sono quelli che la persona ha **oggi**, ridotti a quelli scelti. Se alla persona si toglie un ruolo, il token perde quei permessi subito.
- Con soli permessi di lettura (che finiscono in `.read`) il token è **in sola lettura**: ogni richiesta che modifica riceve `403`.
- **Revoca** dal Profilo: smette di valere subito. Una persona sospesa, un accesso scaduto o un'organizzazione sospesa fermano anche i token.
- Ogni azione fatta con un token finisce nel registro di audit con l'id del token. In Profilo → Token API si vede anche quando è stato usato l'ultima volta.

### Un membro tecnico per ogni integrazione

Per una pipeline non usare il token di una persona: se la persona cambia ruolo o lascia l'azienda, la pipeline si ferma. Meglio un **membro tecnico**:

1. **Configurazione → Organizzazione → Persone → Aggiungi persona**: un indirizzo come `ci-pagamenti@azienda.it`, con il ruolo macchina giusto (tabella sotto) e nessun altro.
2. Chi gestisce quella casella accetta l'invito e imposta la password.
3. Entra in Regia con quel membro e crea il token da **Profilo → Token API**, con i soli permessi che servono.
4. Salva il token nei segreti della piattaforma di CI (per esempio `REGIA_TOKEN`), insieme all'indirizzo di Regia (`REGIA_URL`).

Un token per ogni sistema, con un nome che dica dove vive («GitHub Actions pagamenti»): così la revoca tocca un sistema solo.

### Ruoli macchina e permessi delle integrazioni

Ogni organizzazione nasce con questi ruoli, pensati per i token:

| Ruolo | Chiave | Permessi | Per |
|---|---|---|---|
| Pipeline | `pipeline` | `devsecops.write`, `devsecops.gate` | inviare i dati delle pipeline e chiedere il gate di rilascio |
| Pipeline di rilascio | `release_gate` | `release.read` | solo interrogare il gate dei requisiti, senza inviare nulla (token in sola lettura) |

I permessi che contano per le integrazioni:

| Permesso | Nome nell'interfaccia | Cosa apre |
|---|---|---|
| `devsecops.write` | Inviare i dati delle pipeline | gli invii `POST /api/v1/devsecops/…`, lo stato delle operazioni, i risultati JUnit |
| `devsecops.gate` | Chiedere il gate di rilascio | `POST /api/v1/devsecops/gate` (ogni domanda registra una decisione) |
| `release.read` | Interrogare il gate di rilascio | `GET /api/v1/release-gate` |
| `access.import` | Inviare i conti delle applicazioni | `POST /api/v1/access/applications/{app}/accounts` |
| `testing.execute` | Eseguire i test | i risultati JUnit, in alternativa a `devsecops.write` |
| `element.read` | Leggere gli elementi | le letture per il CI: `GET /api/v1/devsecops/fix-locks`, `GET /api/v1/devsecops/renovate-config` |

`access.import` non è in nessun ruolo di partenza: per un connettore dei conti crea un ruolo personalizzato con quel solo permesso (**Configurazione → Organizzazione → Chi può fare che cosa → Ruoli**).

I token SCIM (`scim_…`) sono un'altra cosa: valgono solo per `/scim/v2` e si creano nella scheda dell'identità aziendale. Vedi [API di identità e accessi](api-access.md).

### Cosa un token non può fare

Alcune operazioni chiedono una sessione con il browser, anche a un amministratore. Con un token rispondono `403` con il codice `auth.session_required`:

- creare, cambiare o revocare token;
- aggiungere persone, cambiare ruoli, gruppi e sicurezza dell'organizzazione;
- configurare integrazioni, connettori e webhook.

Così un token rubato non crea amministratori né collegamenti nuovi.

## Regole comuni

- **Indirizzo:** quello dell'istanza, per esempio `https://regia.azienda.it`. Tutte le API delle integrazioni stanno sotto `/api/v1/`, tranne SCIM (`/scim/v2`), i metadati OAuth del server MCP (`/.well-known/…`, `/oauth/…`) e lo stato del servizio. Il server MCP è `/api/v1/mcp`.
- **Corpo:** JSON con `Content-Type: application/json`, salvo dove è detto (JUnit è XML, i conti accettano anche CSV). Gli invii grandi si possono comprimere con `Content-Encoding: gzip`.
- **Date:** RFC 3339, per esempio `2026-12-04T10:00:00Z`.
- **Ripetere è sicuro:** gli invii delle pipeline sono idempotenti. Lo stesso oggetto mandato due volte non crea doppioni: `202` se ha cambiato qualcosa, `200` se era già arrivato uguale.
- **Errori** in formato RFC 9457 (`application/problem+json`), con un `code` stabile e un `detail` in italiano da mostrare così com'è:

```json
{"type": "about:blank", "title": "Forbidden", "status": 403, "code": "auth.forbidden",
 "detail": "permesso mancante: devsecops.gate", "params": {"perm": "devsecops.gate"}, "request_id": "…"}
```

| Stato | Codice | Vuol dire |
|---|---|---|
| `401` | `auth.invalid_token` | token mancante, scaduto, revocato o di un'organizzazione sospesa |
| `403` | `auth.forbidden` | manca il permesso (`params.perm` dice quale) |
| `403` | `auth.token_read_only` | token di sola lettura su una richiesta che modifica |
| `403` | `auth.session_required` | operazione che si fa solo dall'interfaccia |
| `403` | `auth.impersonating` | operazione sull'identità chiesta mentre chi amministra [simula un utente](impersonate-user.md) |
| `409` | | conflitto; per il gate di rilascio vuol dire «bloccato» |
| `413` | `request.too_large` | invio troppo grande (32 MB, 64 MB decompressi) |
| `422` | `validation…` | dati non validi: `field` dice quale |
| `503` | `internal.unavailable` | servizio momentaneamente non disponibile: riprova |

Il `request_id` della risposta è lo stesso dei log del server: citalo quando chiedi aiuto.

### Una prova veloce

Il token funziona e ha i permessi giusti? Una chiamata di sola lettura:

```bash
curl -fsS "$REGIA_URL/api/v1/devsecops/fix-locks?repository=digitale/clienti-api" \
  -H "Authorization: Bearer $REGIA_TOKEN"
```

Risponde `200` con un JSON. Un `401` vuol dire token sbagliato o scaduto; un `403` vuol dire che manca il permesso.

## Stato del servizio

Senza autenticazione:

| Rotta | Risposta |
|---|---|
| `GET /healthz` | `ok`: il processo risponde |
| `GET /readyz` | `ready`, oppure `503` se il database non risponde |
| `GET /api/v1/health` | `{"status": "ok", "version", "commit", "source"}`: la versione in esecuzione |

## Integrazioni passo passo

| Strumento | Guida |
|---|---|
| GitHub e GitHub Enterprise Server (App) | [Connettore GitHub](devsecops-github.md) |
| Gitea e Forgejo | [Connettore Gitea](devsecops-gitea.md) |
| GitLab | [Connettore GitLab](devsecops-gitlab.md) |
| SonarQube | [Connettore SonarQube](devsecops-sonar.md) |
| ServiceNow | [Connettore ServiceNow](devsecops-servicenow.md) |
| ALM / Quality Center | [Connettore ALM](devsecops-alm.md) |
| Kanidm e altri IdP OIDC | [Accesso con Kanidm](kanidm-integration.md) e [Identità aziendale](corporate-identity.md) |
| Renovate (app Mend e self-hosted) | [Renovate](renovate-integration.md) |
| Pipeline di CI e workflow riusabile | [Pipeline di CI](pipeline-integration.md) |
| Assistenti AI (MCP) | [Server MCP](ai-mcp.md) |

La [API del budget](budget-api.md) descrive le rotte che usa l'interfaccia della finanza: serve a chi sviluppa Regia, non è un contratto per le integrazioni.
