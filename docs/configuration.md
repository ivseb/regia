# Configurazione di Regia

Questa guida si genera con `go generate ./internal/platform/config`. Modifica i campi in quel pacchetto per aggiornarla.

## Controllo e precedenza

Usa `regia config check` per raccogliere gli errori senza avviare servizi né aprire connessioni. Con `regia config print` leggi i valori effettivi e la loro origine. I segreti impostati compaiono come `***`.

Il server applica nell’ordine i valori predefiniti, il file TOML facoltativo, le variabili d’ambiente e infine i flag. Una variabile vuota lascia il valore del TOML o il predefinito. Il file si legge solo se lo indichi con `--config` o `REGIA_CONFIG_FILE`. I percorsi relativi partono dalla cartella di avvio.

Usa le stesse chiavi delle tabelle, senza sezioni. Le durate richiedono un’unità come `s`, `m` o `h`. Per gli elenchi puoi usare anche un array di stringhe.

```toml
REGIA_HTTP_ADDR = "127.0.0.1:8080"
REGIA_LOG_FORMAT = "json"
REGIA_TRUSTED_PROXIES = ["127.0.0.1", "::1"]
REGIA_SESSION_TTL = "8h"
REGIA_BACKUP_KEEP = 7
REGIA_BACKUP_BEFORE_MIGRATE = true
```

```sh
regia config check --config ./regia.toml
REGIA_LOG_FORMAT=text regia config print --config ./regia.toml
regia serve --config ./regia.toml
```

## Segreti

Per ogni segreto puoi indicare un file, per esempio `REGIA_SMTP_PASSWORD_FILE=/run/secrets/smtp`. Il processo deve poter leggere il file. Conserva file e configurazione fuori dal repository e limitali all’utente del servizio. Sono rimossi soltanto gli a capo finali. Un file vuoto o non leggibile blocca l’avvio.

Non impostare sia il valore sia la variante `_FILE` nella stessa fonte. La variabile d’ambiente sostituisce entrambe le forme nel TOML. Gli URL PostgreSQL e del proxy sono segreti perché possono includere credenziali.

## Avvio

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_CONFIG_FILE` (`--config`) | `—` | no | no | Percorso del file TOML facoltativo, selezionato solo con variabile o flag. |
| `REGIA_HTTP_ADDR` (`--http`) | `:8080` | no | no | Indirizzo e porta del server HTTP. |
| `REGIA_DATA_DIR` (`--data`) | `./data` | no | no | Cartella dei dati, delle chiavi e degli allegati. |
| `REGIA_SOURCE_URL` | `https://github.com/ivseb/regia` | no | no | Repository del codice sorgente mostrato nell’interfaccia. |
| `REGIA_DEV` (`--dev`) | `false` | no | no | Solo sviluppo. Abilita log dettagliati e cookie senza Secure. |
| `GOMEMLIMIT` | `—` | no | no | Solo ambiente. Limite morbido del runtime Go. Se omesso il server imposta 30 MiB. |
| `REGIA_MAX_UPLOAD_MB` | `25` | no | no | Dimensione massima di un allegato, da 1 a 4096 MiB. |
| `REGIA_BASE_URL` | `—` | no | no | URL pubblico per i collegamenti nelle email e nei webhook. |

## Database

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `DATABASE_URL` | `—` | con PostgreSQL esterno | sì, `DATABASE_URL_FILE` | Connessione del proprietario per migrazioni e backup. Se omessa, usa PostgreSQL incluso. |
| `REGIA_APP_DATABASE_URL` | `—` | con DATABASE_URL | sì, `REGIA_APP_DATABASE_URL_FILE` | Connessione applicativa senza BYPASSRLS. |
| `REGIA_PG_BIN` (`--pg-bin`) | `—` | no | no | Cartella dei binari PostgreSQL. Se omessa, cerca nel pacchetto e nel PATH. |
| `REGIA_DB_POOL_SIZE` | `0` | no | no | Massimo di connessioni applicative per replica. Zero conserva il valore di pgx o dell’URL. |
| `REGIA_DB_OWNER_POOL_SIZE` | `4` | no | no | Massimo di connessioni di piattaforma per replica. |
| `REGIA_DB_ACQUIRE_TIMEOUT` | `0s` | no | no | Tempo massimo per ottenere una connessione dal pool. Zero usa la scadenza del chiamante. |
| `REGIA_DB_CONNECT_TIMEOUT` | `0s` | no | no | Tempo massimo di connessione. Zero conserva il valore del driver o dell’URL. |
| `REGIA_DB_LOCK_TIMEOUT` | `0s` | no | no | Attesa massima per ciascun blocco. Zero conserva il valore del server o dell’URL. |
| `REGIA_DB_STATEMENT_TIMEOUT` | `15s` | no | no | Tempo massimo per istruzione, escluso il corpo delle migrazioni. Zero disattiva il limite. |
| `REGIA_DB_IDLE_TRANSACTION_TIMEOUT` | `30s` | no | no | Inattività massima in transazione. Zero disattiva il limite. |
| `REGIA_PG_TEST_NOFSYNC` | `0` | no | no | Solo ambiente di prova. Con 1 disabilita fsync nel database incluso. Pericoloso con dati reali. |
| `REGIA_BACKUP_DIR` | `<data>/backups` | no | no | Cartella dei backup automatici e periodici. |
| `REGIA_BACKUP_BEFORE_MIGRATE` | `true` | no | no | Salva un backup prima di migrare un database già popolato. |
| `REGIA_BACKUP_KEEP` | `5` | no | no | Numero di backup automatici da conservare. Con 0 li mantiene tutti. |
| `REGIA_BACKUP_PASSPHRASE` | `—` | no | sì, `REGIA_BACKUP_PASSPHRASE_FILE` | Passphrase di almeno 12 caratteri per cifrare i backup con age. |

## Sicurezza

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_TRUSTED_PROXIES` | `—` | no | no | IP o reti CIDR fidati per X-Forwarded-For, separati da spazi o virgole. |
| `REGIA_SESSION_TTL` | `12h` | no | no | Durata positiva delle sessioni di accesso. |
| `REGIA_ADMIN_PASSWORD` | `—` | no | sì, `REGIA_ADMIN_PASSWORD_FILE` | Password iniziale per tenant create o per le misure di sviluppo. |
| `REGIA_DEV_PASSWORD` | `—` | no | sì, `REGIA_DEV_PASSWORD_FILE` | Password degli account di prova al primo avvio della demo su un volume nuovo. |
| `REGIA_MEMBER_PASSWORD` | `—` | no | sì, `REGIA_MEMBER_PASSWORD_FILE` | Password iniziale per member add. |

## Posta

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_SMTP_HOST` | `—` | con SMTP | no | Nome del server SMTP, senza porta. |
| `REGIA_SMTP_PORT` | `587` | no | no | Porta SMTP. La porta 465 usa TLS implicito. |
| `REGIA_SMTP_USER` | `—` | no | no | Nome utente per l’autenticazione SMTP. |
| `REGIA_SMTP_PASSWORD` | `—` | no | sì, `REGIA_SMTP_PASSWORD_FILE` | Password SMTP, trasmessa solo su connessione cifrata. |
| `REGIA_SMTP_FROM` | `—` | con SMTP | no | Mittente delle notifiche e degli inviti. |

## Lavori periodici

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_MAIL_INTERVAL` | `3m` | no | no | Finestra di raggruppamento delle notifiche email, almeno 10s. Zero disattiva l’invio periodico. |
| `REGIA_PUSH_INTERVAL` | `5s` | no | no | Consegna degli avvisi ai browser delle persone, dove l’organizzazione l’ha accesa. Zero disattiva il lavoro. |
| `REGIA_WORKERS` | `true` | no | no | Avvia i lavori periodici di questa replica. Con off non ne avvia nessuno. |
| `REGIA_WEBHOOK_INTERVAL` | `5s` | no | no | Consegna dei webhook. Zero disattiva il lavoro. |
| `REGIA_GITHUB_INTERVAL` | `1m` | no | no | Sincronizzazione GitHub. Zero disattiva il lavoro. |
| `REGIA_GITLAB_INTERVAL` | `1m` | no | no | Sincronizzazione GitLab. Zero disattiva il lavoro. |
| `REGIA_GITEA_INTERVAL` | `1m` | no | no | Sincronizzazione Gitea. Zero disattiva il lavoro. |
| `REGIA_SERVICENOW_INTERVAL` | `1m` | no | no | Sincronizzazione ServiceNow. Zero disattiva il lavoro. |
| `REGIA_ALM_INTERVAL` | `1m` | no | no | Sincronizzazione ALM. Zero disattiva il lavoro. |
| `REGIA_SONAR_INTERVAL` | `1m` | no | no | Sincronizzazione SonarQube. Zero disattiva il lavoro. |
| `REGIA_AI_RETENTION_INTERVAL` | `1h` | no | no | Pulizia delle conversazioni AI. Zero disattiva il lavoro. |
| `REGIA_WIKI_INTERVAL` | `5m` | no | no | Aggiornamento delle wiki personali. Zero disattiva il lavoro. |
| `REGIA_DISCOVERY_INTERVAL` | `30s` | no | no | Lettura del materiale delle Discovery. Zero disattiva il lavoro. |
| `REGIA_GRC_INTERVAL` | `1h` | no | no | Ricalcolo dell’applicabilità dei controlli. Zero disattiva il lavoro. |
| `REGIA_DORA_INTERVAL` | `1h` | no | no | Ricalcolo delle metriche DORA. Zero disattiva il lavoro. |
| `REGIA_SECURITY_CADENCE_INTERVAL` | `24h` | no | no | Scadenze dei test di sicurezza. Zero disattiva il lavoro. |
| `REGIA_REVIEW_SLA_INTERVAL` | `15m` | no | no | Scadenze delle valutazioni. Zero disattiva il lavoro. |
| `REGIA_APPROVAL_INTERVAL` | `15m` | no | no | Solleciti delle approvazioni e apertura dei cancelli di fase che non chiedono firme. Zero disattiva il lavoro. |
| `REGIA_TESTING_CONDITION_INTERVAL` | `1h` | no | no | Solleciti delle riserve di collaudo. Zero disattiva il lavoro. |
| `REGIA_REPORT_INTERVAL` | `1h` | no | no | Promemoria dei report. Zero disattiva il lavoro. |
| `REGIA_DEMAND_CAMPAIGN_INTERVAL` | `1h` | no | no | Solleciti delle campagne di demand. Zero disattiva il lavoro. |
| `REGIA_INDICATORS_INTERVAL` | `1h` | no | no | Calcolo degli indicatori. Zero disattiva il lavoro. |
| `REGIA_PROCESS_INTERVAL` | `1m` | no | no | Attivazione delle versioni dei processi. Zero disattiva il lavoro. |
| `REGIA_REQUIREMENT_INTERVAL` | `1h` | no | no | Scadenze di requisiti e deroghe. Zero disattiva il lavoro. |
| `REGIA_KNOWLEDGE_INTERVAL` | `1h` | no | no | Promemoria dei documenti controllati. Zero disattiva il lavoro. |
| `REGIA_ACCESS_INTERVAL` | `15m` | no | no | Revisione degli accessi. Zero disattiva il lavoro. |
| `REGIA_REORG_INTERVAL` | `15m` | no | no | Riorganizzazioni programmate. Zero disattiva il lavoro. |
| `REGIA_EMERGENCY_INTERVAL` | `15m` | no | no | Chiusura delle emergenze. Zero disattiva il lavoro. |
| `REGIA_RISK_INTERVAL` | `15m` | no | no | Scadenze dei rischi. Zero disattiva il lavoro. |
| `REGIA_BOOKING_INTERVAL` | `15m` | no | no | Solleciti degli esiti degli organi. Zero disattiva il lavoro. |
| `REGIA_AUTOMATION_INTERVAL` | `15m` | no | no | Automazioni dei processi. Zero disattiva il lavoro. |
| `REGIA_VULNERABILITY_INTERVAL` | `15m` | no | no | Scadenze delle vulnerabilità. Zero disattiva il lavoro. |
| `REGIA_PUBLIC_LISTS_INTERVAL` | `5m` | no | no | Ogni quanto si guarda se gli elenchi pubblici dei problemi usati in attacchi vanno riletti (si rileggono ogni 6 ore, se un'organizzazione li usa). Zero disattiva il lavoro. |
| `REGIA_EARNED_VALUE_INTERVAL` | `24h` | no | no | Fotografie dell’earned value. Zero disattiva il lavoro. |
| `REGIA_SESSION_CLEANUP_INTERVAL` | `1h` | no | no | Pulizia delle sessioni scadute. Zero disattiva il lavoro. |

## OIDC

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_OIDC_ISSUER` | `—` | no | no | URL dell’emittente. Se omesso, disattiva l’accesso unico. |
| `REGIA_OIDC_CLIENT_ID` | `—` | con OIDC | no | Identificativo del client. |
| `REGIA_OIDC_CLIENT_SECRET` | `—` | no | sì, `REGIA_OIDC_CLIENT_SECRET_FILE` | Segreto del client. Se omesso, il client è pubblico e usa PKCE. |
| `REGIA_OIDC_REDIRECT_URL` | `—` | con OIDC | no | URL pubblico di ritorno dopo l’accesso. |
| `REGIA_OIDC_NAME` | `SSO` | no | no | Etichetta del pulsante di accesso. |
| `REGIA_OIDC_SCOPES` | `openid email profile` | no | no | Ambiti richiesti separati da spazi, incluso openid. |
| `REGIA_OIDC_ONLY` | `false` | no | no | Disattiva l’accesso con password tranne per i superamministratori. |
| `REGIA_OIDC_TRUST_EMAIL` | `false` | no | no | Accetta un indirizzo email se manca email_verified. Un valore esplicitamente falso resta rifiutato. |

## Connettori

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_CONNECTOR_ALLOW_PRIVATE` | `false` | no | no | Consente di abilitare la rete interna sulle singole integrazioni DevSecOps. |
| `REGIA_CONNECTOR_PROXY` | `—` | no | sì, `REGIA_CONNECTOR_PROXY_FILE` | Proxy HTTP o HTTPS in uscita, eventualmente con credenziali. Vale anche per gli avvisi del browser. |
| `REGIA_WEBHOOK_ALLOW_PRIVATE` | `false` | no | no | Consente ai webhook di raggiungere reti interne e indirizzi HTTP. Implicito in sviluppo. |
| `REGIA_EXPLOITED_LIST_URL` | `https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json` | no | no | Elenco pubblico dei problemi usati in attacchi (catalogo KEV della CISA), o una sua copia nella rete aziendale. |
| `REGIA_EXPLOIT_SCORES_URL` | `https://epss.empiricalsecurity.com/epss_scores-current.csv.gz` | no | no | Elenco pubblico delle probabilità di attacco (EPSS, CSV compresso), o una sua copia nella rete aziendale. |
| `REGIA_IMPORT_ALLOW_PRIVATE` | `false` | no | no | Consente le importazioni da Jira o YouTrack su reti interne. |

## AI

Le stringhe `REGIA_GUIDED_DRAFT_1` e `REGIA_PLAN_V1` identificano formati di prompt interni. Non sono variabili di configurazione.

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_BRIEF_LOCAL_TENANTS` | `—` | no | no | Organizzazioni abilitate al riepilogo locale, separate da virgole o spazi. |
| `REGIA_OCR_URL` | `—` | no | no | Origine HTTPS del servizio OCR senza percorso. |
| `REGIA_OCR_TENANT` | `—` | con OCR | no | Identificativo dell’organizzazione che può usare il servizio OCR. |
| `REGIA_OCR_DIR` | `—` | con OCR | no | Cartella dei certificati e della chiave client per OCR. |

## Osservabilità

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_METRICS_ADDR` | `—` | no | no | Indirizzo locale per le metriche Prometheus. |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `—` | no | no | Destinazione delle tracce OTLP. |
| `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` | `—` | no | no | URL completo delle tracce OTLP HTTP. Prevale sull’indirizzo generale. |
| `REGIA_LOG_FORMAT` | `text` | no | no | Formato dei log, text o json. |
| `REGIA_PPROF` | `—` | no | no | Indirizzo IP di loopback e porta dei profili Go. Se omesso il servizio resta disattivato. |

## CI

Queste variabili riguardano il comando `regia-ci`. Il client legge il proprio ambiente e i flag, indipendentemente dal TOML del server. I metadati del job provengono dal fornitore della pipeline.

| Variabile | Predefinito | Obbligatoria | Segreto | Uso |
|---|---|---|---|---|
| `REGIA_URL` | `—` | per le API | no | Indirizzo pubblico di Regia per le pipeline. |
| `REGIA_TOKEN` | `—` | per le API | sì, `REGIA_TOKEN_FILE` | Token API usato da regia-ci. |
| `REGIA_SERVICE` | `—` | no | no | Servizio. Se omesso, usa il nome del repository. |
| `REGIA_APPLICATION` | `—` | no | no | Codice o chiave dell’applicazione. |
| `REGIA_VERSION` | `—` | no | no | Versione. Se omessa, usa il tag o il commit. |
| `REGIA_ENVIRONMENT` | `—` | no | no | Ambiente destinatario del deploy o del gate. |
| `REGIA_OPERATION` | `—` | no | no | Identificativo della richiesta di operazione da aggiornare. |
| `REGIA_PLATFORM` | `—` | no | no | Piattaforma su cui gira ciò che si installa, per esempio openshift-prod. |
| `REGIA_EXPOSURE` | `—` | no | no | Chi raggiunge ciò che si installa: internet, restricted, internal o isolated. |
| `REGIA_ADDRESS` | `—` | no | no | Indirizzo a cui risponde ciò che si installa; più d’uno separati da una virgola. |
| `REGIA_DIGEST` | `—` | no | no | Impronta SHA-256 del pacchetto da dichiarare. |
