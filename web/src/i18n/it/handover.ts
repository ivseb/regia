// Testi dei gruppi di chiavi «handover.page.».
import type { Source } from "../types";

export default {
  // passaggio di consegne
  "handover.page.niente":
    "Non resta niente in sospeso: nessun ruolo, incarico, approvazione, team, spazio o delega, e nessuna attività, condizione, vulnerabilità, test o richiesta di audit aperta.",
  "handover.page.titolo": {
    one: "Sospendendo {who} resta senza responsabile {count} cosa:",
    other: "Sospendendo {who} restano senza responsabile {count} cose:",
  },
  "handover.page.kind.role": "Ruoli sugli elementi aperti",
  "handover.page.kind.control": "Controlli di cui è responsabile",
  "handover.page.kind.approval": "Approvazioni in attesa della sua decisione",
  "handover.page.kind.body": "Presidente, segretario o membro di organi e comitati",
  "handover.page.kind.team": "Team che guida",
  "handover.page.kind.space": "Spazi di cui è responsabile",
  "handover.page.kind.unit": "Unità organizzative che dirige",
  "handover.page.kind.assignment": "Incarichi sulle unità",
  "handover.page.kind.config": "Deleghe della configurazione",
  "handover.page.kind.delegation": "Sostituzioni in cui fa da sostituto",
  "handover.page.kind.work": "Attività e altri lavori aperti assegnati",
  "handover.page.kind.condition": "Condizioni di approvazione da soddisfare",
  "handover.page.kind.finding": "Vulnerabilità prese in carico",
  "handover.page.kind.test": "Test da eseguire",
  "handover.page.kind.audit_request": "Richieste di audit a cui rispondere",
  "handover.page.withDetail": "{title} ({detail})",
  "handover.page.more": { one: "e un'altra voce", other: "e altre {count} voci" },
  "handover.page.ruolo": "{role} di «{title}» ({type})",
  "handover.page.passo": "«{title}», passo {step}",
  "handover.page.incarico": "{role} su «{unit}»",
  "handover.page.delegateArea": "{area}: tutta l'area",
  "handover.page.delegateSubject": "{area}: {key}",
  "handover.page.sostituto": "sostituisce {who} fino al {until}",
  "handover.page.substitutesNote":
    "Le sostituzioni in cui fa da sostituto si chiudono: chi l'aveva scelto come sostituto ne nomina un altro.",
  "handover.page.switchTo": "Passa tutto a",
  "handover.page.switchAndSuspend": "Passa le consegne e sospendi",
  "handover.page.suspendWithout": "Sospendi senza passare le consegne",
  "handover.page.motivo": "Passaggio di consegne per la sospensione di {who}",
  "handover.page.parziale":
    "Passate {moved} voci, {failed} no: la sospensione aspetta. Correggi le righe con l'errore o sospendi senza passarle.",
} satisfies Source;
