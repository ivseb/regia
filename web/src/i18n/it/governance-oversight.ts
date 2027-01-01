// Testi dei gruppi di chiavi «governance.minutes.», «governance.deferExplainMinutes.», «governance.deferExplain.», «governance.complianceSections.», «governance.requirementsSave.», «governance.requirements.», «governance.controlScopes.», «governance.teamArchive.» e altre.
import type { Source } from "../types";

export default {
  "governance.deferExplainMinutes":
    "«Rinvia» porta il punto a un'altra seduta. «Respingi» resta agli atti della seduta: la richiesta non si chiude da qui.",
  "governance.deferExplain":
    "«Rinvia» rimanda la decisione a un'altra seduta: la richiesta resta dov'è. «Respingi» invece la chiude: non si farà.",

  // Requisito senza controlli: collegarne uno o crearlo da qui.
  "governance.complianceSections.nessuno": "Nessun controllo collegato.",
  "governance.complianceSections.noneWho": "Nessun controllo collegato: lo collega chi gestisce la conformità.",
  "governance.complianceSections.gruppo": "Questa voce raggruppa altre voci: i controlli si collegano alle voci sotto.",
  "governance.complianceSections.collega": "Collega un controllo esistente",
  "governance.complianceSections.choose": "Scegli un controllo",
  "governance.complianceSections.linkOk": "Collega",
  "governance.complianceSections.nuovo": "Nuovo controllo per questo requisito",
  "governance.complianceSections.newTitle": "Titolo del controllo",
  "governance.complianceSections.newExample": "Es. Riesame annuale del quadro di gestione del rischio ICT",
  "governance.complianceSections.crea": "Crea il controllo",
  "governance.complianceSections.annulla": "Annulla",
  "governance.requirementsSave": "Salva",

  // requisito
  "governance.requirements.scopeHelp":
    "Se restringi l'ambito a una sola applicazione si tolgono le celle delle altre, ma solo se sono ancora da fare: quelle già realizzate, verificate o in deroga restano e l'ambito non si cambia. Chi realizza il requisito resta lo stesso: lo cambi dai ruoli.",
  "governance.requirements.verifiedSigned":
    "Un esito «Verificato» è firmato e non si riapre: resta come prova. Se non vale più, crea un nuovo requisito per la stessa applicazione e verificalo di nuovo.",
  "governance.requirements.modifica": "Modifica",
  "governance.requirements.modulo": "Modifica del requisito",
  "governance.requirements.nota":
    "Titolo e testo si cambiano in alto, sull'elemento. Il criterio di verifica si cambia finché il requisito non è in realizzazione.",

  // perimetri del controllo
  "governance.controlScopes.doesNotApply": "Non si applica qui",
  "governance.controlScopes.motivazione": "Perché il controllo non si applica a {scope}?",
  "governance.controlScopes.conferma": "Escludi questo perimetro",
  "governance.controlScopes.excluded": "Dove non si applica",
  "governance.controlScopes.notApplicable": "non applicabile",
  "governance.controlScopes.fromRule": "non applicabile per la regola {rule}",
  "governance.controlScopes.reapply": "Si applica di nuovo",
  "governance.controlScopes.decidedBy": "Deciso da {who} il {date}",
  "governance.controlScopes.pending": "Decisione inviata: vale quando un secondo responsabile la approva.",
  "governance.controlScopes.pendingRow": "non applicabile, in attesa di approvazione",
  "governance.teamArchive.archive": "Archivia il team",
  "governance.teamArchive.conferma":
    "Archiviare «{name}»? Esce da elenchi, board e capacità; ore e assegnazioni restano.",
  "governance.teamArchive.owns": {
    one: "Per archiviarlo, passa prima a un altro team l'applicazione di cui è proprietario.",
    other: "Per archiviarlo, passa prima ad altri team le {count} applicazioni di cui è proprietario.",
  },
  "governance.teamArchive.archived_pl": { one: "{count} team archiviato", other: "{count} team archiviati" },
  "governance.teamArchive.ripristina": "Ripristina",
  "governance.commonModels.path": "Impostazioni / Organizzazione",
  "governance.commonModels.title": "Modelli comuni dei documenti",
  "governance.commonModels.intro":
    "I modelli di pagina che valgono in tutti gli spazi. Ogni spazio può aggiungerne di suoi dalle sue impostazioni.",
  "governance.requirementsC5.controlChoice": "Scegli il controllo della pipeline",
} satisfies Source;
