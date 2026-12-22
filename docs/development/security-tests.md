# Test di sicurezza pianificati (modulo `sectest`)

Un test di sicurezza (pentest, DAST, revisione del codice, audit) è un elemento `security_test` con chiave `PT-n` e un suo ciclo di vita: richiesta, lista di controllo della preparazione, finestra e fornitore, esecuzione, esito, rilievi che diventano vulnerabilità come le altre, verifica in blocco dei requisiti coperti dall'esito, ripetizione periodica secondo la criticità dell'applicazione. Serve a chi fa sicurezza, a chi segue il test e a chi lo esegue, anche esterno. Guida per chi usa: [test-sicurezza](../security-testing.md). La verifica dei requisiti sta nel pacchetto `requirements` (vedi [requirements-module.md](requirements-module.md) e [requirements.md](requirements.md)); le vulnerabilità in [devsecops.md](devsecops.md).

## Codice
- Pacchetto `internal/modules/sectest` (`Register(eng, requirements, devsecops)`):
  - `sectest.go`: costanti (tipi di test, esiti, stadi, ruoli), `Register`, permessi del modulo;
  - `tests.go`: creazione, modifica, transizioni, letture (`Brief`, `View`), controlli del processo `sectest_checklist` e `sectest_outcome`;
  - `checklist.go`: lista di preparazione;
  - `findings.go`: rilievi del rapporto;
  - `cadence.go`: configurazione, ripetizione periodica, prenotazione, job `RunCadence`;
  - `scadenze.go`: riga del test in scadenza nella coda delle scadenze (`deadlines.KindPentest`);
  - `facts.go`: fatti per condizioni e gate;
  - `misura.go`: conteggio per l'indicatore `overdue_security_tests`;
  - `provision.go`: preparazione in un'organizzazione (spazio `SIC`, tipo, ruoli, impostazioni, processo);
  - `starter/security_test_standard.json`: processo di partenza.
- Verifica in blocco: `internal/modules/requirements/verify_sectest.go` (`POST /security-tests/{ref}/verify`) e `bulk.go` (azioni in blocco).
- Rotte in `internal/api/sectest/sectest.go`, base `/api/v1/security-tests`: `POST` e `GET` (elenco), `GET /due`, `POST /book`, `GET|PUT /config`, `POST /setup`, `GET|PUT|PATCH /{ref}`, `POST /{ref}/transitions`, `GET|POST /{ref}/checklist`, `PUT|DELETE /{ref}/checklist/{n}`, `GET|POST /{ref}/findings`, `POST /{ref}/verify`; inoltre `POST /api/v1/elements/{ref}/requirements/bulk`.
- Incarichi esterni: `internal/api/suppliers/supplier_security.go` (`/security-tests/{ref}/supplier-work`, `/supplier-portal/security-work`), migrazione `0427_incarichi_sicurezza.sql` (`supplier_security_work`).
- Migrazioni: `0332_test_sicurezza.sql` (`ext_security_test` e metodi di verifica dei requisiti), `0333_test_sicurezza_preparazione_rilievi.sql` (`sectest_settings`, `security_test_checklist`, colonna del test sui rilievi), `0334_test_sicurezza_cadenza.sql` (`sectest_cadence`, `sectest_notices`).
- Web: `web/src/pages/security/` (`SecurityTest.tsx`, `SecurityTestList.tsx`, `SecurityTestConfig.tsx`, `BulkRequirements.tsx`); client `web/src/api/sectestApi.ts`; testi `web/src/i18n/{it,en}/security-tests.ts`, `security-management.ts`, `release-security.ts`.
- Job: `regia serve` lancia `Sectest().RunCadence` ogni 24 ore.

## Modello
- **`ext_security_test`:** tipo (`pentest`, `dast`, `revisione_codice`, `audit`), stadio, applicazioni provate (almeno una), versioni per applicazione, progetto collegato, perimetro (massimo 10 000 caratteri), fascia di costo, fornitore, codice del fornitore (unico, 1-60 caratteri), finestra (da, a), esito, data di conclusione, link al rapporto. Un test concluso ha sempre l'esito.
- **Processo di partenza** (`security_test_standard`): Richiesto → In preparazione → Pianificato → In esecuzione → Concluso; Annullato fuori percorso, da cui si torna a Richiesto con «Riapri». Controlli: `sectest_checklist` per «Avvia il test», `sectest_outcome` per «Concludi il test». Gli stadi dell'estensione (`requested`, `preparing`, `planned`, `running`, `concluded`, `cancelled`) sono scritti dall'azione `sectest_stage`.
- **Esiti:** `superato`, `superato_con_rilievi`, `non_superato`.
- **Lista di preparazione:** `security_test_checklist` (voce, scadenza calcolata dall'inizio della finestra, fatto o no); l'elenco di partenza per tipo sta in `sectest_settings.checklist_template`.
- **Rilievi:** righe di `findings` con il riferimento al test (`security_test_element_id`).
- **Ripetizione:** `sectest_cadence` (mesi, 0-120, per tipo e criticità: `low`, `medium`, `high`, `critical`; 0 = non si ripete) e `sectest_notices` (un avviso per applicazione, tipo e data).
- **Ruoli sull'elemento:** `security_test_owner` (segue il test e diventa verificatore dei requisiti coperti), `security_tester` (esegue, anche esterno); `project_manager` per il progetto collegato.
- **Permessi:** chi gestisce le vulnerabilità (`devsecops.vuln`) o amministra «fa sicurezza» e registra rilievi; per creare e curare un test basta anche scrivere gli elementi; configurare chiede `devsecops.admin` o `tenant.admin`; leggere chiede `element.read`.

## Regole
- **Creazione:** serve almeno un'applicazione; le versioni indicate devono riguardare applicazioni del test; la finestra non finisce prima di cominciare; il codice del fornitore non si ripete. Il tipo si cambia solo finché il test è «Richiesto».
- **Preparazione:** la lista nasce una volta sola entrando in «In preparazione», dall'elenco di partenza del tipo.
- **Avvio:** non si entra in «In esecuzione» se resta anche una sola voce aperta; chi amministra può passare scrivendo il perché, e resta nel registro.
- **Conclusione:** serve l'esito. Un test concluso si modifica solo nel link del rapporto; un test annullato va prima riaperto.
- **Rilievi:** registrabili in blocco solo da chi fa sicurezza; diventano vulnerabilità come le altre (scadenza dalla politica, team, eccezioni) e si collegano al test e ai requisiti che smentiscono. Se il test prova più applicazioni, ogni rilievo indica quale, e deve essere una di quelle del test.
- **Verifica in blocco dei requisiti:** solo a test concluso e con esito diverso da `non_superato`. Le celle sono quelle dei work package del progetto del test e delle applicazioni del test, aperte o da verificare, con requisito accettato e metodo coerente. Una cella con un rilievo aperto del test che cita il requisito, sulla stessa applicazione, è respinta. La verifica è firmata con metodo `automatic`, raccoglitore `security_test`, evidenza il test. Serve il ruolo `requirement_verifier` o `security_test_owner`, oppure l'amministratore d'ufficio con motivazione; la separazione dei compiti vale per cella. Un solo evento nel registro con i conteggi (`requirement.bulk_verified`). Dettagli del corpo e della risposta in [requirements.md](requirements.md).
- **Ripetizione:** la prossima scadenza di un'applicazione è l'ultimo test concluso di quel tipo più i mesi configurati. Un'applicazione con un test dello stesso tipo già in corso non si prenota di nuovo. Il job giornaliero avvisa una sola volta per scadenza il responsabile del team dell'applicazione e chi segue la sicurezza, con un preavviso (`notice_days`, 0-365) e un anticipo sulla finestra (`due_days_before`, 0-120).
- **Scadenze e indicatori:** la coda unica delle scadenze mostra i test da ripetere, scaduti o entro il preavviso, aprendo il test prenotato o, in sua mancanza, l'applicazione. `CountDue` alimenta l'indicatore `overdue_security_tests`.
- **Fatti** per condizioni e gate: sull'applicazione la scadenza del prossimo test, sul progetto «un test è già prenotato», sul test i suoi dati.

## Prove
- Integrazione: `internal/itest/testmgmt_security_test.go`, `devsecops_release_security_test.go`.
- Browser: `web/e2e/delivery/test-security.spec.ts`.
