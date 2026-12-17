# Registro delle modifiche di configurazione

Quarta ondata della [configurazione delegata](configurazione-delegata.md). Guida per chi usa: [Registro delle modifiche](../registro-modifiche.md). Prima: [responsabili della configurazione](responsabili-configurazione.md).

## Etichette

Ogni azione scritta nel registro (`audit.Append`, `Action`) ha una frase in italiano e una in inglese: chiave `configurazione.audit.action.<azione>`, nei file `web/src/i18n/{it,en}/configurazione-registro-*.ts` (l'area i18n è `configurazione`; l'indice lo genera `scripts/gen-i18n.mjs`, una nuova area non richiede altro che il file). Sono frasi brevi al participio: «Politica di approvazione modificata», non «Modifica politica». Le etichette vecchie (persone, ruoli, gruppi, webhook, token) stanno in `configurazione.ts`.

In `web/src/auditLabels.ts`: `actionLabel(azione)` cerca la chiave e ripiega sul codice; `areaLabel(area)` e `AUDIT_AREAS` per il selettore. `AuditLog.tsx` e `UltimeModifiche.tsx` usano solo queste.

### Il controllo automatico

`internal/platform/audit/etichette_test.go` fallisce se un'azione del codice Go non ha l'etichetta it **ed** en (e se le due lingue hanno chiavi diverse). Lo stesso scanner (`scansione_test.go`, `go/ast`, senza database) serve a `area_test.go`. Trova le azioni:

- `audit.Event{Action: "x.y"}`;
- `Action: action` quando `action` è un parametro di una funzione d'appoggio: allora ogni chiamata con una stringa in quella posizione conta (anche a catena: un helper che gira il parametro a un altro);
- `Action: action` con `action` variabile locale (`action := "x.y"`, riassegnazioni).

Non trova le azioni composte a runtime (`"plan.claim." + esito`): sono elencate a mano in `azioniDinamiche` (etichette_test.go) e il test chiede almeno un'etichetta per ogni prefisso dinamico trovato. Chi aggiunge un valore possibile lo aggiunge lì.

### Come aggiungere un'azione nuova

1. Scrivi l'azione nel codice, `dominio.oggetto.verbo`.
2. Aggiungi `"configurazione.audit.action.<azione>"` in un `it/configurazione-registro-*.ts` e in `en/…` con lo stesso nome file.
3. Se il primo pezzo (`dominio`) non è in `prefissiArea` (`internal/platform/audit/area.go`), aggiungilo all'area giusta: `TestOgniAzioneHaUnArea` lo chiede.
4. `go test ./internal/platform/audit/`.

## Aree

`internal/platform/audit/area.go`:

```go
func AreaOf(action, entityType string) string
func PrefissiArea(area string) []string
func AreaValida(area string) bool
```

Le aree, nell'ordine del selettore: le sette di `config_owners` (`processes`, `reviews`, `requirements`, `devsecops`, `approvals`, `portal`, `governance`) e `risks`, `grc` (conformità, privacy, incidenti, continuità, accessi ICT), `finance`, `people` (persone, ruoli, gruppi, organigramma, responsabili), `security` (accesso, MFA, OAuth, token, webhook, SCIM, politica di sicurezza), `architecture`, `knowledge`, `projects`, `testing`, `ai`, `organization` (dati dell'organizzazione, campi, tipi, viste, importazioni, ambiente di prova), `contents` (elementi, commenti, ore). `other` esiste solo per un'azione senza regola e non si può chiedere: il test impedisce che ce ne siano.

Una regola è un prefisso: «p» copre `p` e `p.qualcosa`. `AreaOf` prende il prefisso più lungo; se nessuno copre l'azione, ripiega sul tipo di entità (`entitaArea`), solo per mostrare. Il filtro SQL usa **gli stessi prefissi**, e il test verifica che nessuna azione ricada in due aree.

## Lettura

### `GET /api/v1/audit?area=`

Come prima (`audit.read`), con `area` (400 se sconosciuta). Se c'è, la query passa da `audit_search_area` (migrazione 0169) con i prefissi dell'area.

### `GET /api/v1/config-audit?area=&kind=&key=&limit=5`

`internal/api/config_audit.go`. Le ultime modifiche di un'area o di un oggetto, per il riquadro. `limit` da 1 a 50 (5). `kind` e `key` vanno insieme; il tipo deve essere ammesso dall'area (`engine.AreaKinds`), altrimenti 400.

Chi la legge (`configAuditAllowed`), altrimenti 403:

- `tenant.admin`: sempre;
- le sette aree di `config_owners`: `engine.CanConfigure(area, kind, key)`, cioè permesso d'area o incarico su area o oggetto (anche il responsabile implicito di un team valutatore). Per le **approvazioni**, che non hanno un permesso unico, valgono anche `process.admin`, `finance.write`, `risk.admin`, `devsecops.admin`, `requirements.admin`;
- le altre aree: il permesso dell'area (`areaPermissions`: `risk.admin`, `grc.admin`, `finance.write`, `architecture.write`, `portfolio.admin` per progetti, `testing.admin`); le aree senza permesso (persone, sicurezza, IA…) solo l'amministratore.

Un responsabile di un solo oggetto che chiede l'area intera, o un altro oggetto, riceve 403.

Risposta: `{items: [{seq, at, action, entity_type, entity_id, actor_member_id, actor_name, area, payload}], can_audit}`. `payload` è quello dell'evento, intero (serve a «Ripristina questi valori»); `can_audit` dice se mostrare il link al registro.

### Prestazioni

`audit_log` non ha tabelle nuove. La migrazione 0169 aggiunge `audit_log_testa_idx (tenant_id, split_part(action,'.',1), seq desc)`: `audit_search_area` restringe prima alle sole «teste» delle azioni dell'area (`process`, `devsecops`…), quindi salta le azioni di contenuto (`element.*`, `comment.*`), che sono la quasi totalità del registro, e poi applica i prefissi interi. Per un oggetto filtra anche per `entity_id` (gli id che il registro ha per quella chiave: `process_definitions`, `questionnaire_templates`, `review_types`, `requirement_catalogs`; politiche e organi: la chiave è l'id) o per la chiave nel payload (`key`, `entry` per le voci del portale). Un oggetto senza eventi non fa scorrere tutto il registro, perché la testa limita.

## Interfaccia

`web/src/casa/UltimeModifiche.tsx`: `<UltimeModifiche area kind? objectKey? limit? enabled? />`. Con 403 (o `enabled` falso) non disegna niente; si rilegge da solo quando finisce una mutazione. Frase, chi, quando, «dettagli» richiudibile con il payload; il link `/configurazione/audit?area=…` solo con `can_audit`. Sul telefono il testo va a capo e i dettagli non scorrono.

Montato su: processo (`Processes.tsx`, per chiave), «Chi approva» (`ChiApprova.tsx`, per politica, quindi anche nelle pagine che la incorporano: rischi, requisiti, gate, finanza), valutazioni (`ReviewConfig.tsx`: modello aperto o area), requisiti (`RequirementsConfig.tsx`: catalogo aperto o area), vulnerabilità e gate (`VulnerabilityConfig.tsx`, `GateConfig.tsx`: area `devsecops`), rischi (`RiskConfig.tsx`), catalogo del portale (`PortalCatalogConfig.tsx`: voce aperta o area), governance (`Governance.tsx`: area e organo in modifica), struttura della finanza (`Finance.tsx`, scheda Struttura).

`AuditLog.tsx` ha il selettore **Area** (`OptionSelect`) e legge `?area=` e `?entity_id=` dall'indirizzo.

## Test

- `internal/platform/audit`: `TestOgniAzioneHaLEtichetta`, `TestOgniAzioneHaUnArea`, `TestAreaOf`.
- `internal/itest/registro_config_test.go`: il responsabile di un processo legge le sue modifiche (chi, payload, ordine, limite) e non quelle di un altro (403); 403 per area intera, altra area e chi non configura; filtro per area di `/audit`; 400 per dati sbagliati.
- `web/e2e/configurazione/registro-config.spec.ts`: frase nel registro, filtro per area, riquadro nella pagina del processo (con e senza link al registro) e telefono a 375 px.

## Lacune note

- Non ogni pagina di configurazione ha il riquadro: mancano, per esempio, la mappa dei processi, le automazioni, i campi, i moduli, le integrazioni.
- Un'azione composta a runtime con un valore non elencato in `azioniDinamiche` non è controllata.
- Il filtro per oggetto vale per i tipi di `config_owners`; per gli altri si passa dall'area.
