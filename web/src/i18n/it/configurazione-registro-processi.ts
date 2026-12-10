// Registro di audit: etichette delle azioni, Processi. Una frase breve al participio, per chi non è tecnico.
// Chi aggiunge un'azione nuova scrive qui (o in un altro configurazione-registro-*.ts) le etichette it ed en:
// il test internal/platform/audit/etichette_test.go fallisce se ne manca una.
import type { Source } from "../types";

export default {
  "configurazione.audit.action.process.create": "Processo creato",
  "configurazione.audit.action.process.update": "Processo modificato",
  "configurazione.audit.action.process.draft.save": "Bozza del processo salvata",
  "configurazione.audit.action.process.draft.discard": "Bozza del processo scartata",
  "configurazione.audit.action.process.publish": "Processo pubblicato",
  "configurazione.audit.action.process.transition": "Versione del processo passata a un altro stato",
  "configurazione.audit.action.process.activate": "Versione del processo entrata in vigore",
  "configurazione.audit.action.process.vigore": "Periodo di vigore del processo cambiato",
  "configurazione.audit.action.process.import": "Processo importato",
  "configurazione.audit.action.process.migrate": "Richieste migrate alla nuova versione del processo",
  "configurazione.audit.action.process.resume.enable": "Ripresa delle richieste attivata o disattivata",
  "configurazione.audit.action.process.guide.add": "Guida del processo aggiunta",
  "configurazione.audit.action.process.guide.update": "Guida del processo modificata",
  "configurazione.audit.action.process.guide.remove": "Guida del processo tolta",
  "configurazione.audit.action.coinvolgi.apply": "Team coinvolto in un processo",
  "configurazione.audit.action.avvio.process.restore": "Processo di avvio ripristinato",
  "configurazione.audit.action.avvio.model.apply": "Modello di avvio applicato",
  "configurazione.audit.action.avvio.step.review": "Passo di partenza confermato",
  "configurazione.audit.action.avvio.catalog.verify": "Catalogo di avvio verificato",
  "configurazione.audit.action.automation.settings": "Impostazioni delle automazioni modificate",
  "configurazione.audit.action.automation.run": "Automazione eseguita",
} satisfies Source;
