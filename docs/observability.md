# Metriche, tracce e log del server

Le metriche e le tracce sono indipendenti. Senza configurazione non si apre alcuna porta aggiuntiva e non si inviano tracce.

## Metriche Prometheus

Impostare `REGIA_METRICS_ADDR=127.0.0.1:9150` e interrogare `http://127.0.0.1:9150/metrics` dalla macchina del server. Scegliere una porta libera tra 1 e 65535. L'indirizzo deve essere esattamente `127.0.0.1`. Il percorso appartiene a un listener separato da quello dell'applicazione. Non esporlo tramite il proxy pubblico.

| Serie | Lettura |
| --- | --- |
| `regia_http_requests_total`, `regia_http_request_duration_seconds` | Richieste concluse e istogramma delle durate per metodo, modello della rotta e classe di stato. Per una rotta sconosciuta vale il modello di ripiego del router o `unmatched`. |
| `regia_pool_in_use`, `regia_pool_idle`, `regia_pool_waiting`, `regia_pool_wait_seconds_total` | Per ciascun pool, connessioni occupate e disponibili, acquisizioni in corso e tempo cumulato in attesa con il pool vuoto. |
| `regia_job_runs_total`, `regia_job_errors_total`, `regia_job_items_total`, `regia_job_duration_seconds` | Per lavoro periodico, giri conclusi, giri falliti, elementi trattati e istogramma delle durate. Il conteggio segue ciò che produce il lavoro, per esempio messaggi, promemoria o punti calcolati. |
| `regia_queue_pending` | Eventi di posta ancora aperti e consegne webhook pendenti, inclusi gli eventi da trasformare in consegne. Sono compresi i tentativi in corso o rinviati. Su più processi lo stesso dato del database compare su ciascuno. |
| `regia_queue_scrape_success` | Se il database non risponde entro un secondo vale 0 e le misure degli eventi pendenti vengono omesse. |
| `regia_queue_in_flight`, `regia_queue_attempts_total`, `regia_queue_errors_total` | Invii in corso, tentativi e errori nel processo per posta (`email`), avvisi del browser (`push`) e webhook. Più eventi di posta possono essere riuniti in un unico messaggio. |
| `go_goroutines`, `go_memstats_alloc_bytes`, `go_gc_duration_seconds` | Goroutine, memoria allocata e pause del garbage collector. |

Esempio di interrogazione della latenza al 95° percentile negli ultimi cinque minuti

```promql
histogram_quantile(0.95, sum by (route, le) (rate(regia_http_request_duration_seconds_bucket[5m])))
```

## Tracce OTLP

Impostare `OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318` per un collettore locale OTLP su HTTP con Protobuf. Per un collettore remoto usare HTTPS. Regia aggiunge `/v1/traces` all'indirizzo di base. L'SDK rispetta le opzioni standard per HTTP, tra cui `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` (URL completo), `OTEL_EXPORTER_OTLP_HEADERS`, `OTEL_EXPORTER_OTLP_TIMEOUT`, `OTEL_EXPORTER_OTLP_COMPRESSION`, `OTEL_SERVICE_NAME`, `OTEL_TRACES_SAMPLER` e `OTEL_TRACES_SAMPLER_ARG`. Custodire le intestazioni di autenticazione come segreti. Non includere dati personali nelle etichette delle risorse.

Ogni richiesta ha uno span con metodo, modello della rotta e stato. Le transazioni del pool pgx e le chiamate ad AI, GitHub, GitLab, ServiceNow e SMTP producono span figli. Le tracce non includono il testo SQL, gli argomenti, l'URL del fornitore, le intestazioni, i destinatari o il contenuto scambiato.

## Log

Con `REGIA_LOG_FORMAT=json` la voce `richiesta` contiene `request_id`, `method`, `route`, `status`, `duration_ms`, `byte`, `tenant_id` e `member_id`. Gli identificativi interni mancano o sono vuoti se l'identità non è disponibile. Il server restituisce l'identificativo nell'intestazione `X-Request-Id`. Accetta in ingresso solo 16 o 32 cifre esadecimali e negli altri casi ne genera uno nuovo. I log del server mantengono il tipo degli errori strutturati ed escludono il testo libero degli errori dei fornitori.
