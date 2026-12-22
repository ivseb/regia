# «Torna a questa versione»

Quinta ondata della [configurazione delegata](delegated-configuration.md). Guida per chi usa: [Torna a una versione precedente](../restore-version.md). Prima: [registro delle modifiche](config-log.md), [Chi approva](who-approves.md).

Chi configura non è tecnico e sbaglia: deve poter tornare indietro senza chiedere aiuto. Tre strade, un'unica regola.

**Regola d'oro: ogni ripristino chiama le funzioni di salvataggio di sempre** (motore o modulo), mai scritture dirette sulle tabelle di configurazione. Così permessi, validazioni, ricalcoli e l'audit sono quelli di un salvataggio normale, e le modifiche che diventeranno proposte da approvare («quattro occhi», intercettate dentro quelle funzioni) valgono anche per i ripristini, senza lavoro in più.

## 1. Processi: «Riporta la vN in bozza»

`POST /api/v1/processes/{ref}/versions/{n}/restore` con `{replace: bool}` (`internal/api/processes/processes_restore.go`).

`engine.RestoreVersionToDraft` (`internal/engine/process/process_admin.go`):

1. `requireProcess` (stesso permesso di modificare il processo);
2. legge la definizione della versione N (`VersionDefinition`; la bozza stessa non si può riportare);
3. se c'è già una bozza aperta e `replace` è falso: errore di validazione (422). L'interfaccia manda `replace: true` solo dopo la conferma;
4. copia la definizione con **`SaveDraft`** (nota «Riportata la versione N»); non pubblica: la pubblicazione è `PublishWith` come sempre;
5. audit `process.version_restore` `{from_version, replaced_draft}`; l'evento `process.draft.save` del `SaveDraft` porta anche `restored_from_version` (vedi «Marcatori» sotto).

Interfaccia: `web/src/pages/processes/RestoreVersion.tsx`, aperto dal pulsante «Riporta la vN in bozza» nello storico delle versioni (`Processes.tsx`, solo per le versioni sostituite e per chi può modificare). Mostra «Cosa cambia rispetto alla vM pubblicata» con `describeDiff` (lo stesso confronto dell'editor), la conferma esplicita se c'è una bozza (casella «Ho capito: sostituisci la bozza aperta») e il pulsante. Dopo il ripristino l'editor si rimonta dalla bozza nuova; `evitaSalvataggioEditor`/`haDaSaltareSalvataggio` (`configHub/restore.tsx`) impediscono che il salvataggio «in uscita» dell'editor riscriva la bozza con i suoi cambiamenti non salvati.

I **questionari** avevano già «Riprendi nella bozza» (`questionnaireEditor/Editor.tsx`): porta la versione nell'editor, senza salvare, dopo una conferma. È rimasto così (non scrive niente finché non si pubblica); sono stati allineati solo i testi: «Riporta la vN in bozza».

## 2. Politiche «Chi approva»: «Torna a questa versione»

Nessuna rotta nuova. In «Versioni precedenti» (`WhoApproves.tsx`, componente `History`) ogni versione non in vigore ha «Torna a questa versione» (per chi può modificare): porta le regole di quella versione nella modifica (`setDraft`), con «Cosa cambia» da `PreviewPolicy` e «Pubblica» con `SavePolicy`: nasce una versione nuova (la 4 dopo la 3, non si torna a «essere» la 1) e lo storico resta intero. `PUT /approval-policies/{id}` accetta in più `restored_from_version`, che finisce nel payload di `approval.policy.update` (marcatore, vedi sotto).

## 3. Impostazioni senza versioni: «Ripristina questi valori»

```
POST /api/v1/config-audit/{seq}/restore?dry=1   anteprima, non scrive
POST /api/v1/config-audit/{seq}/restore         riscrive i valori di prima
```

`internal/api/configuration/config_restore.go`. Il registro `restoreKinds()` è una mappa **azione dell'audit → famiglia** (`restoreKind`):

- `can`: chi può farlo (la stessa regola della funzione di salvataggio);
- `prepare`: legge `payload.before` (il «prima» completo, nella forma dell'input del salvataggio), legge i valori in vigore e dà l'operazione `{current, target, apply}`; `apply` chiama la funzione di salvataggio di sempre. `kindOf[T]` costruisce la famiglia da un tipo, la lettura dei valori in vigore e la funzione di salvataggio.

Flusso della rotta: evento dell'organizzazione attiva (`audit_search_area` filtra per tenant: uno di un'altra organizzazione dà 404) → famiglia nota (altrimenti 422) → `can` (403) → `before` presente (altrimenti 422, «non c'è il valore di prima») → anteprima `{changes, newer, restored:false}`; senza `dry` e con cambiamenti, `apply` con il contesto `audit.WithExtra(ctx, "restored_from_seq", seq)`; se i valori sono già quelli di prima, 422.

- `changes`: `[{field, from, to}]`, confronto a foglie dei due valori (`diffValues`); `field` è un percorso con i punti (`matrix.critical.high`, `escalation.0.days`), `from` il valore di ora, `to` quello dopo il ripristino. Sono ignorati `updated_at`, `updated_by`, `id`, `recomputed_at`, `can_edit`.
- `newer`: quante modifiche della stessa impostazione (stessa azione e stessa entità) sono venute dopo l'evento. L'interfaccia dice «Dopo questa modifica ce ne sono state altre N: verranno sostituite».

Dove si vede `restorable`:

- `GET /api/v1/config-audit`: ogni item ha `restorable: true` se l'azione è registrata, il payload ha il `before` e l'attore può modificare;
- `GET /api/v1/audit`: la risposta ha `restorable: [seq…]` per la pagina.

Interfaccia: `RipristinaValori` in `web/src/configHub/restore.tsx`, montato in «Ultime modifiche qui» (`LatestChanges.tsx`) e nel registro (`AuditLog.tsx`). Mostra «Cosa cambia» (tabella impostazione / ora / dopo il ripristino, con i nomi in `settings.ripristino.campo.*` e `.parte.*`), l'avviso delle modifiche venute dopo, «Ripristina» e «Annulla».

### Inventario dei salvataggi non versionati

Coperti (hanno il `before` nel payload e una riga nel registro):

| Azione dell'audit | Salvataggio chiamato | Permesso |
| --- | --- | --- |
| `devsecops.vuln_policy` (SLA delle vulnerabilità) | `devsecops.SaveVulnPolicy` | `devsecops.admin` |
| `risk_matrix.save` (matrici dei rischi) | `risk.SaveMatrix` | `risk.admin` |
| `risk_settings.update` | `risk.UpdateSettings` | `risk.admin` |
| `grc.settings.update` | `grc.UpdateSettings` | `grc.admin` |
| `requirement_settings.update` (livelli di rischio e durata delle deroghe) | `requirements.UpdateSettings` | responsabile dei requisiti |
| `architecture.settings.update` | `architecture.UpdateSettings` | `architecture.write` |
| `finance.settings` (soglie di allarme, base del budget) | `finance.UpdateSettings` | `finance.write` |

Per la matrice dei rischi la **creazione** non ha il «prima» (e non è ripristinabile); le modifiche sì. Gli eventi scritti prima di questa ondata non hanno il `before`: restano leggibili, senza il pulsante.

Fuori, e perché:

- **Già versionati** (hanno il loro «torna indietro»): processi, modelli dei questionari, cataloghi dei requisiti, politica della pipeline (`devsecops.policy.save`), politiche «Chi approva» (anche quelle delle accettazioni dei rischi, delle deroghe e dei gate: `approval.policy.update`).
- **Politiche di approvazione salvate dai moduli** (`devsecops.gate_policy`, `devsecops.vuln_exception_policy`, accettazione dei rischi, deroghe dei requisiti): sono regole «Chi approva» e saranno intercettate dai quattro occhi; si tornano indietro con la versione della politica.
- **Impostazioni semplici senza `before` per ora**: `portfolio.settings`, `report.settings.update`, `projects.settings`, `board.settings`, `budget.settings`, `time.settings`, `testing.settings.*`, `continuity.settings.update`, `portal.settings.update`, `automation.settings`, `devsecops.settings`, `devsecops.dora_settings`, `devsecops.release_settings`. Per aggiungerli basta mettere il `before` nel payload del salvataggio e una riga in `restoreKinds()`; le loro funzioni di salvataggio a campi opzionali (puntatori) vanno richiamate come fa `finance.settings`.
- **Schemi di classificazione degli incidenti** (`risk.SaveScheme`): hanno un'anteprima propria e regole con effetti su incidenti aperti; fuori finché non hanno la loro versione.
- **Persone, ruoli, gruppi, sicurezza, integrazioni, webhook, token, calendari**: non sono «valori» da riportare (hanno ripristino o revoca a parte o effetti non reversibili).

### Come aggiungere un salvataggio ripristinabile

1. Nel payload dell'audit di quel salvataggio metti `"before": <valori di prima>`, nella forma JSON dell'input del salvataggio (si legge prima di scrivere).
2. Una riga in `restoreKinds()` (`kindOf`): permesso, lettura dei valori in vigore, funzione di salvataggio.
3. I nomi leggibili dei campi in `settings-restore.ts` (it ed en): `settings.ripristino.campo.<primo pezzo del percorso>`.

## Marcatori nell'audit

`audit.WithExtra(ctx, chiave, valore)` (`internal/platform/audit/audit.go`) aggiunge una voce al payload di ogni evento scritto in quel contesto, come già fanno `api_token` e `oauth_grant`. Così il salvataggio di sempre scrive il suo evento normale e **non sa** di essere chiamato da un ripristino. Usato per `restored_from_seq` (valori), `restored_from_version` (processi, politiche). Il registro e «Ultime modifiche qui» mostrano «Ripristino della modifica n. N» / «Riportata la versione N».

L'azione nuova `process.version_restore` ha l'etichetta in `configurazione-registro-ripristino.ts` (area `processes`, per prefisso).

## Un solo punto per l'esito del salvataggio (interfaccia)

`esitoRipristino(risposta, testo)` in `web/src/configHub/restore.tsx`: lo chiamano tutti e tre i ripristini (`RiportaVersione`, `ChiApprova`, `RipristinaValori`) subito dopo il salvataggio e dà l'esito mostrato (`<EsitoRipristino>`). Oggi riesce sempre subito (`{kind: "salvato"}`); con i quattro occhi qui si aggiunge il caso «inviata per approvazione», senza toccare i tre chiamanti.

## Test

- `internal/itest/configuration_restore_version_test.go`:
  - `TestTornaVersioneProcesso`: versione in vigore → nuova → «riporta in bozza» (la bozza è uguale alla versione di origine, nota «Riportata la versione N») → pubblicazione uguale alla versione di origine; 403 per chi non gestisce il processo, 404 per una versione inesistente, 422 con bozza aperta senza conferma; audit con la versione di origine;
  - `TestTornaVersionePolitica`: torna alla v1 → versione 4, storico intero, `restored_from_version` nell'audit, 403 senza permesso;
  - `TestRipristinaValori`: SLA (anteprima, non scrive, permessi, ripristino, `restored_from_seq`, «già così» 422, `newer`, secondo ripristino), matrice dei rischi (creazione senza «prima» 422, 403 per un altro permesso), impostazioni dei rischi, evento non ripristinabile 422, evento inesistente 404, evento di un'altra organizzazione 404.
- `web/e2e/knowledge/restore-version.spec.ts`: i tre percorsi nell'interfaccia, conferma con bozza aperta, telefono a 375 px.

## Lacune note

- Gli eventi scritti prima di questa ondata non hanno il «prima».
- Il ripristino di un'impostazione con più salvataggi intermedi riscrive solo il «prima» di quell'evento (le modifiche successive si perdono: l'anteprima lo dice).
- I valori di `finance.settings` e di `vuln_policy` senza riga salvata (valori di partenza) tornano come riga salvata con quei valori.
- «Ripristina questi valori» non è ancora disponibile per le impostazioni elencate sopra come «senza `before`».

## Quattro occhi

I ripristini passano dalle stesse strade del salvataggio dalla pagina, quindi anche dai [quattro occhi](four-eyes.md):
- «Torna a questa versione» di «Chi approva» usa `PUT /api/v1/approval-policies/{id}`, che passa da `submitJSON`;
- «Riporta la vN in bozza» scrive solo la bozza: è la pubblicazione (`process_publish`) a chiedere la seconda approvazione, se la versione ha passi di approvazione;
- «Ripristina questi valori» di una matrice dei rischi passa da `SubmitOrApply` con la voce `risk_matrix` (campo `fourEyes` di `restoreKind`): chi non amministra riceve `{proposed: true, proposal_id}` e i valori cambiano solo all'approvazione.

`esitoRipristino` (`web/src/configHub/restore.tsx`) mostra in questo caso «Vedi la proposta». Il segno `restored_from_seq` resta nell'audit solo dei ripristini applicati subito: quando la proposta di un ripristino viene approvata, l'evento del salvataggio non lo porta (restano gli eventi `config.proposal.*`). Da fare: salvare `restored_from_seq` nella proposta.
