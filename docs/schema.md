# Catalogo delle tabelle

Il pacchetto [schema](../internal/platform/db/schema) descrive le tabelle dello
schema PostgreSQL `public` create dalle [migrazioni](../migrations). Include le
tabelle partizionate e le partizioni predefinite. Il migratore gestisce a parte
il proprio registro `schema_migrations`. Restano fuori dal catalogo le viste,
le sequenze e le partizioni create durante l'esercizio.

## Leggere un descrittore

Per seguire una campagna Demand, cerca `var DemandCampaigns` nel pacchetto.
Ogni campo di colonna espone il nome SQL, il tipo restituito da
`format_type` (comprese precisione e dimensioni) e la possibilità di avere
un valore nullo. L'ordine segue quello delle colonne in PostgreSQL.

| Espressione Go | Valore |
| --- | --- |
| `schema.DemandCampaigns.TableName` | `demand_campaigns` |
| `schema.DemandCampaigns.TenantID.Name` | `tenant_id` |
| `schema.DemandCampaigns.TenantID.SQLType` | `uuid` |
| `schema.DemandCampaigns.TenantID.Nullable` | `false` |
| `schema.DemandCampaigns.GroupField.Nullable` | `true` |

Tratta i descrittori come dati di sola lettura. I nomi sono privi di virgolette
e qualificazione. Quando componi una query, quota gli identificatori con
`pgx.Identifier{...}.Sanitize()` e passa i valori come parametri.

Dopo una rinomina e la rigenerazione, il compilatore segnala gli usi del campo
Go rimosso. I tipi SQL sono metadati. Il catalogo da solo non verifica il tipo
della destinazione di una lettura, la validità di una query testuale, gli
indici, le chiavi o le regole di accesso.

## Aggiornare dopo una migrazione

Dalla radice del repository, con i binari di PostgreSQL 16 nel `PATH` oppure
con `REGIA_PG_BIN` impostata sulla loro cartella, esegui come utente ordinario

```sh
make schema
git diff -- internal/platform/db/schema
git status --short -- internal/platform/db/schema
make schema-check
```

Includi nel commit anche gli eventuali file nuovi e le rimozioni. I file
`tables_*_gen.go` sono riservati al generatore. La divisione per iniziale della
tabella e per numero di righe mantiene circoscritte le modifiche.

Il [generatore](../scripts/schema/main.go) avvia un cluster temporaneo su un
socket Unix privato, applica `migrations.FS` con `db.Migrate`, legge
`pg_class` e `pg_attribute`, poi ferma ed elimina il cluster. Non richiede una
connessione all'istanza di Regia. Il [codice di generazione](../scripts/schema/render.go)
rifiuta nomi ambigui in Go. La CI ripete la procedura con `make schema-check`
e segnala i file diversi, mancanti o superflui senza scrivere nel repository.
Per le prove del generatore basta `go test ./scripts/schema` senza PostgreSQL.
