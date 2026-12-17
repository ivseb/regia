import type { Source } from "../types";

export default {
  // Etichette del registro per i blocchi per fase dei campi (internal/engine/fields_blocchi_config.go).
  "configurazione.audit.action.field.lock": "«Modificabile fino a» di un campo cambiato",
  "configurazione.audit.action.field.lock_proposal": "Proposta dei blocchi per fase decisa",

  // Etichette del registro di audit per il change di esercizio (docs/change.md).
  "configurazione.audit.action.devsecops.change.verifications": "Verifiche del change registrate",
  "configurazione.audit.action.devsecops.change.settings": "Verifiche di partenza dei change cambiate",
  "configurazione.audit.action.devsecops.change.scope_review": "Riesame del perimetro del change",
  "configurazione.audit.action.devsecops.change.applications": "Applicazioni del change cambiate",

  // Registro di audit: correzioni giudicate (internal/modules/devsecops/fixes.go, fixview.go).
  "configurazione.audit.action.devsecops.fix_attempt": "Resoconto di una correzione ricevuto",
  "configurazione.audit.action.devsecops.fix_policy": "Politica delle correzioni modificata",
  "configurazione.audit.action.devsecops.fix_decision": "Correzione firmata o respinta",
  "configurazione.audit.action.devsecops.fix_withdraw": "Correzione ritirata",

  // Registro di audit: la modifica sul posto e la registrazione a mano di un rilascio pianificato
  // (devsecops/plans_manual.go). Stanno in un configurazione-*.ts perché il test
  // internal/platform/audit/etichette_test.go le cerca lì.
  "configurazione.audit.action.devsecops.release_plan.update": "Rilascio pianificato modificato",
  "configurazione.audit.action.devsecops.release.manual": "Rilascio dichiarato a mano, senza pipeline",
  "configurazione.audit.action.devsecops.release.change": "Change di un rilascio già uscito collegato o cambiato",
  "configurazione.audit.action.devsecops.release.void": "Registrazione a mano di un rilascio annullata",

  // Registro di audit: test di sicurezza pianificati e azioni in blocco sui requisiti.
  "configurazione.audit.action.sectest.supplier.assign": "Incarico di sicurezza affidato al fornitore",
  "configurazione.audit.action.sectest.supplier.take": "Incarico di sicurezza preso in carico",
  "configurazione.audit.action.sectest.supplier.return": "Rapporto del fornitore consegnato",
  "configurazione.audit.action.sectest.supplier.approve": "Rapporto del fornitore approvato",
  "configurazione.audit.action.sectest.supplier.revoke": "Incarico di sicurezza revocato",
  "configurazione.audit.action.sectest.setup": "Test di sicurezza preparati",
  "configurazione.audit.action.sectest.create": "Test di sicurezza richiesto",
  "configurazione.audit.action.sectest.update": "Test di sicurezza modificato",
  "configurazione.audit.action.sectest.checklist": "Lista di preparazione del test cambiata",
  "configurazione.audit.action.sectest.findings": "Rilievi del test registrati",
  "configurazione.audit.action.sectest.config": "Configurazione dei test di sicurezza cambiata",
  "configurazione.audit.action.requirement.bulk_verified": "Requisiti verificati in blocco da un test di sicurezza",
  "configurazione.audit.action.requirement.bulk_accept": "Requisiti accettati in blocco",
  "configurazione.audit.action.requirement.bulk_ready": "Requisiti segnati come realizzati in blocco",
} satisfies Source;
