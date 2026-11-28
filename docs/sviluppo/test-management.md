# Gestione dei test

Il test management nativo di Regia, accanto al connettore ALM in lettura ([devsecops.md](devsecops.md), [guida ALM](../devsecops-alm.md)). Guida per chi lo usa: [docs/test-management.md](../test-management.md).

Codice:
- `internal/modules/testmgmt`: piano dei test (cartelle, casi, passi, versioni, copertura);
- `internal/api/testing.go`;
- migrazioni `0125_casi_di_test.sql` (riservate 0125–0139);
- pagine in `web/src/pages/test/`, client `web/src/testingApi.ts`, testi `web/src/i18n/{it,en}/testing.ts` ed `errors-testing.ts`;
- dati di esempio `scripts/dev-demo-test.sh`.

## Modello

**Principio:** i casi sono elementi del motore; tutto ciò che è esecuzione sta nelle **tabelle generiche dei test** della migrazione 0120 (`test_sets`, `test_set_items`, `test_runs`, `test_defects`). Il connettore ALM le scrive con origine `alm`, la gestione nativa con `native`, la migrazione dello storico con `import`. Certificazione del rilascio (`certification_tests.go`), regola del gate `tests` (`gate_tests.go`) ed evidenza `devsecops.tests` le leggono senza guardare l'origine.

- **Caso di test:** elemento di tipo `test_case` (modulo `devsecops` in `element_types`, così non finisce su board e backlog), con estensione `ext_test_case`:
  - `folder_id`, `application_id`;
  - `kind` (`manual`, `automated`) e `automation_key`, unico per applicazione (indice `ext_test_case_automation_uq`);
  - `preconditions` e `steps` (jsonb `[{action, expected, data}]`), `steps_version`;
  - `source_key` per l'import da ALM: un caso importato si legge soltanto.
- **Versioni dei passi:** `test_case_versions` (caso, versione, precondizioni, passi, autore). Ogni salvataggio che cambia passi o precondizioni incrementa `steps_version` e aggiunge una riga. Il PUT con `steps_version` diverso da quello attuale risponde `validation.testing.version_conflict`.
- **Cartelle:** `test_folders` per spazio, ad albero (`parent_id`), nome unico fra fratelli senza maiuscole, al massimo 12 livelli, niente cicli. Si cancella solo una cartella vuota.
- **Copertura:** relazione `verifies` (caso → qualunque elemento tranne un altro caso). La copertura di un elemento conta i casi collegati a lui o ai suoi figli diretti (le story di un'epic).
- **Spazi:** la preparazione aggiunge `test_case` agli spazi che hanno il tipo `story`. Uno spazio di lavoro (`kind = project`) senza il tipo lo riceve al primo caso o alla prima cartella.
- **Processo di partenza** `test_case_standard`: Bozza → In revisione → Pronto, più Obsoleto. Il piano nasconde gli obsoleti se non si filtra per fase.
- **Un caso nato da «Nuovo elemento»** (senza l'API dei test) riceve l'estensione vuota alla prima lettura.

## Modulo e permessi

- Modulo `testing` in `internal/api/modules.go`, prefisso API `testing`, **spento di default**. Accenderlo chiama `testmgmt.Provision`; `POST /testing/setup` fa lo stesso come riserva. Il modello di avvio banca/assicurazione lo accende (`avvio_modelli.go`).
- Permessi in `internal/platform/rbac/testing.go`: `testing.write`, `testing.execute`, `testing.admin`. Ruoli di sistema `test_manager` (Responsabile dei test) e `tester`.
- Lettura: `element.read` e i diritti sullo spazio (`engine.Rights`); gli elementi con visibilità limitata passano da `engine.CanRead`.
- Nomi inglesi in `internal/platform/i18n/names_en_testing.go`.

## API (`/api/v1/testing`)

| Metodo e percorso | Cosa fa | Permesso |
|---|---|---|
| `POST /setup` | prepara il modulo | `testing.admin` o `tenant.admin` |
| `GET /spaces` | spazi con il piano, con il numero di casi e se si scrive | lettura |
| `GET /plan?space=&folder=&deep=&q=&kind=&state=&limit=&offset=` | cartelle e casi; `folder=none` = senza cartella; `deep=true` con le sottocartelle | lettura |
| `POST /folders`, `PUT /folders/{id}`, `DELETE /folders/{id}` | cartelle | `testing.write` e scrittura sullo spazio |
| `POST /cases` | nuovo caso (`space`, `folder_id`, `title`, `description`, `kind`, `application`, `automation_key`, `preconditions`, `steps`, `verifies`) | `testing.write` |
| `GET /cases/{ref}` | dettaglio con passi, cartella e percorso, cosa verifica, `can.edit` | lettura |
| `PUT /cases/{ref}` | `folder_id`, `kind`, `application`, `automation_key`, `preconditions`, `steps`, `steps_version` | `testing.write` |
| `GET /cases/{ref}/versions` | versioni dei passi, dalla più recente | lettura |
| `POST /cases/{ref}/verifies` `{"target"}`, `DELETE /cases/{ref}/verifies?target=` | copertura | `testing.write` |
| `GET /coverage/{ref}` | casi che verificano l'elemento, con l'ultimo esito e il riepilogo | lettura |

Titolo, descrizione e fase del caso si cambiano con le API generiche degli elementi.

Audit: `testing.setup`, `testing.folder.create|update|delete`, `testing.case.create|update|link|unlink`.

Errori: `validation.testing.*` (testi in `web/src/i18n/{it,en}/errors-testing.ts`).

## Interfaccia

- `/test`: piano dei test (`pages/test/TestPlanPage.tsx`), voce «Test» nella sezione Lavoro del menu.
- Pagina del caso: scheda «Passi» (`pages/test/CaseSection.tsx`).
- Pagina di story, epic, bug e requisiti: scheda «Test» con la copertura (`pages/test/CoverageBlock.tsx`), solo con il modulo acceso.

## Prove

- `go test ./internal/itest -run GestioneTest` (permessi, cartelle, versioni, conflitti, copertura, modulo spento);
- `go test ./internal/modules/testmgmt`;
- `cd web && pnpm e2e e2e/test-management.spec.ts`.
