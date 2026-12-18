# Prepara le vulnerabilità

Pagina: **DevSecOps → Vulnerabilità → «Prepara le vulnerabilità»** (`/devsecops/vulnerabilities/prepare`), raggiungibile anche da Configurazione → Regole delle vulnerabilità.

Serve a chi configura un parco di applicazioni e vuole sapere, applicazione per applicazione, cosa manca perché Regia veda le vulnerabilità e aiuti a correggerle. Per ogni applicazione del catalogo che ha almeno un servizio la pagina mostra cinque passi, con lo stato (fatto, da fare, non serve ora), una frase su a cosa serve il passo, il perché dello stato e il pulsante verso la pagina dove si fa. I dettagli tecnici sono ripiegati sotto ogni passo.

Se un'applicazione ha più servizi, il passo mostra lo stato del servizio più indietro (e quale); il dettaglio per servizio è ripiegato in fondo alla scheda.

In cima: quante applicazioni sono pronte e il passo che manca più spesso. Filtri: team owner e «Solo quelle con qualcosa da fare».

## I cinque passi

| Passo | Fatto quando | Se manca |
|---|---|---|
| 1. Repository collegato | Un'integrazione attiva (GitHub, Gitea o GitLab) vede il repository del servizio e l'associazione all'applicazione è confermata. | «Collega il repository» apre l'integrazione sulla scheda Repository; senza integrazioni, «Collega GitHub» / «Collega Gitea». |
| 2. SBOM e scansione al rilascio | Regia ha ricevuto per una versione rilasciata sia lo SBOM sia il report di vulnerabilità. | Se il profilo di pipeline dell'integrazione legge già gli allegati `sbom` e `vulnerabilities` del rilascio, la pagina dice di aspettare il prossimo rilascio. Altrimenti «Proponi la modifica della pipeline» apre l'adozione guidata della politica della pipeline. |
| 3. Scansione settimanale | Negli ultimi 8 giorni è arrivata una scansione periodica: un report fatto più di 12 ore dopo il rilascio della stessa versione (o di una versione mai rilasciata). | «Crea il token per il CI» apre il profilo, dove si crea un token con `devsecops.write`; l'esempio del job è nei dettagli tecnici. |
| 4. Azioni consentite approvate | «Rilancia l'analisi» e «Prepara la correzione» sono pronte per il servizio: azione nel catalogo, credenziale di avvio, file del workflow approvato dalla sicurezza e non cambiato. | «Configura le azioni consentite» apre Configurazione → Regole delle vulnerabilità. «Solo lettura» vuol dire che manca la credenziale per avviare (su GitHub: la App «Regia (azioni)»). |
| 5. Aggiornamenti automatici come la politica | Il `renovate.json` del repository coincide con quello che Regia genera dalla politica di Renovate. | «Apri gli aggiornamenti del servizio» apre la scheda Produzione dell'applicazione, dove si propone la pull request (o si copia il file). |

I passi 4 e 5 «non servono ora» finché il servizio non ha un repository.

## Il job settimanale

Le CVE nuove escono dopo il rilascio: un job del CI che scansiona ogni settimana la versione in produzione e invia il report le fa arrivare senza aspettare il rilascio successivo. Esempio con grype (servono `REGIA_URL`, `REGIA_TOKEN`, `SERVICE`, `VERSION`, `IMAGE`):

```bash
grype "$IMAGE" -o json > grype.json
jq -n --slurpfile r grype.json --arg s "$SERVICE" --arg v "$VERSION" \
  '{format:"regia.devsecops/v1", service:{name:$s}, version:$v, scanner:"grype",
    scanned_at:(now|todate), report:$r[0]}' \
| curl -fsS -X POST "$REGIA_URL/api/v1/devsecops/vuln-reports" \
  -H 'Content-Type: application/json' -H "Authorization: Bearer $REGIA_TOKEN" --data-binary @-
```

Il contratto completo dell'invio è in [devsecops-api.md](devsecops-api.md).

## Chi vede cosa

La pagina la vede chi legge le vulnerabilità. I pulsanti verso la configurazione compaiono solo a chi può usarla: collegare i repository all'amministratore, la politica della pipeline a chi configura DevSecOps, le azioni consentite alla sicurezza, il token a chi ha `devsecops.write`. Gli altri leggono a chi chiedere.

## API

`GET /api/v1/devsecops/vuln/prepare[?team=<id>|none]` restituisce `items` (applicazioni con `steps`, `next_step`, `ready` e i `services` con i loro passi e i dati tecnici in `facts`), `summary` (`applications`, `ready`, `missing` per passo, `most_missing`), `teams`, `integrations`, `recent_days` e i permessi `can_connect`, `can_policy`, `can_actions`, `can_token`. Al massimo 500 applicazioni (`truncated` se ce ne sono di più).
