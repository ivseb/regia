// Verifica di usabilità, quarta ondata (4B): perimetri dei controlli (G31), passaggio di consegne
// alla sospensione (G36), modifica del requisito (G26), spazi e modelli dei documenti (F16, F17),
// rischi segnalati da chiunque (F18), eliminazione e archiviazione (F20).
import type { Source } from "../types";

export default {
  "usabilita.b4.salva": "Salva",

  // G26: requisito
  "usabilita.b4.req.ambitoAiuto":
    "Se restringi l'ambito a una sola applicazione si tolgono le celle delle altre, ma solo se sono ancora da fare: quelle già realizzate, verificate o in deroga restano e l'ambito non si cambia. Chi realizza il requisito resta lo stesso: lo cambi dai ruoli.",
  "usabilita.b4.req.verificatoFirmato":
    "Un esito «Verificato» è firmato e non si riapre: resta come prova. Se non vale più, crea un nuovo requisito per la stessa applicazione e verificalo di nuovo.",
  "usabilita.b4.req.modifica": "Modifica",
  "usabilita.b4.req.modulo": "Modifica del requisito",
  "usabilita.b4.req.nota":
    "Titolo e testo si cambiano in alto, sull'elemento. Il criterio di verifica si cambia finché il requisito non è in realizzazione.",

  // G31: perimetri del controllo
  "usabilita.b4.scopes.nonSiApplica": "Non si applica qui",
  "usabilita.b4.scopes.motivazione": "Perché il controllo non si applica a {scope}?",
  "usabilita.b4.scopes.conferma": "Escludi questo perimetro",
  "usabilita.b4.scopes.esclusi": "Dove non si applica",
  "usabilita.b4.scopes.nonApplicabile": "non applicabile",
  "usabilita.b4.scopes.daRegola": "non applicabile per la regola {rule}",
  "usabilita.b4.scopes.riapplica": "Si applica di nuovo",
  "usabilita.b4.scopes.decisoDa": "Deciso da {who} il {date}",
  "usabilita.b4.scopes.inAttesa": "Decisione inviata: vale quando un secondo responsabile la approva.",
  "usabilita.b4.scopes.inAttesaRiga": "non applicabile, in attesa di approvazione",

  // G36: passaggio di consegne
  "usabilita.b4.ho.niente": "Non resta niente senza responsabile: nessun ruolo, approvazione, team, spazio o delega.",
  "usabilita.b4.ho.titolo": {
    one: "Sospendendo {who} resta senza responsabile {count} cosa:",
    other: "Sospendendo {who} restano senza responsabile {count} cose:",
  },
  "usabilita.b4.ho.kind.role": "Ruoli sugli elementi aperti",
  "usabilita.b4.ho.kind.control": "Controlli di cui è responsabile",
  "usabilita.b4.ho.kind.approval": "Approvazioni in attesa della sua decisione",
  "usabilita.b4.ho.kind.body": "Presidente, segretario o membro di organi e comitati",
  "usabilita.b4.ho.kind.team": "Team che guida",
  "usabilita.b4.ho.kind.space": "Spazi di cui è responsabile",
  "usabilita.b4.ho.kind.unit": "Unità organizzative che dirige",
  "usabilita.b4.ho.kind.review_team": "Team valutatori che guida",
  "usabilita.b4.ho.kind.config": "Deleghe della configurazione",
  "usabilita.b4.ho.kind.delegation": "Sostituzioni in cui fa da sostituto",
  "usabilita.b4.ho.ruolo": "{role} di «{title}» ({type})",
  "usabilita.b4.ho.passo": "«{title}», passo {step}",
  "usabilita.b4.ho.delegaArea": "{area}: tutta l'area",
  "usabilita.b4.ho.delegaOggetto": "{area}: {key}",
  "usabilita.b4.ho.sostituto": "sostituisce {who} fino al {until}",
  "usabilita.b4.ho.sostitutiNota":
    "Le sostituzioni in cui fa da sostituto si chiudono: chi l'aveva scelto come sostituto ne nomina un altro.",
  "usabilita.b4.ho.passaA": "Passa tutto a",
  "usabilita.b4.ho.passaESospendi": "Passa le consegne e sospendi",
  "usabilita.b4.ho.sospendiSenza": "Sospendi senza passare le consegne",
  "usabilita.b4.ho.motivo": "Passaggio di consegne per la sospensione di {who}",
  "usabilita.b4.ho.parziale":
    "Passate {moved} voci, {failed} no: la sospensione aspetta. Correggi le righe con l'errore o sospendi senza passarle.",

  // F16: spazi documentali
  "usabilita.b4.kb.archivioTitolo": "Archiviazione",
  "usabilita.b4.kb.archivioAiuto":
    "Uno spazio archiviato esce dall'elenco dei documenti. Le pagine restano leggibili da chi le vedeva e i link continuano a funzionare. Puoi ripristinarlo quando vuoi.",
  "usabilita.b4.kb.archivia": "Archivia lo spazio",
  "usabilita.b4.kb.archivioConferma": "Archiviare «{name}»?",
  "usabilita.b4.kb.archiviato": "Questo spazio è archiviato: non compare più nell'elenco dei documenti.",
  "usabilita.b4.kb.ripristina": "Ripristina lo spazio",
  "usabilita.b4.kb.archiviati": { one: "{count} spazio archiviato", other: "{count} spazi archiviati" },
  "usabilita.b4.kb.apriImpostazioni": "Impostazioni",

  // F17: modelli di pagina
  "usabilita.b4.tpl.revisione": "Revisione periodica",
  "usabilita.b4.tpl.revisioneAiuto": "Le pagine create con questo modello chiedono una revisione dopo questo periodo.",
  "usabilita.b4.tpl.senzaRevisione": "Nessuna revisione periodica",
  "usabilita.b4.tpl.ogniMesi": { one: "Revisione ogni mese", other: "Revisione ogni {count} mesi" },
  "usabilita.b4.tpl.archiviato": "Archiviato",
  "usabilita.b4.tpl.archiviatoAiuto":
    "Un modello archiviato non si usa più per le pagine nuove; quelle già create non cambiano.",

  // F18: rischi
  "usabilita.b4.risk.segnala": "Segnala un rischio",
  "usabilita.b4.risk.invia": "Segnala il rischio",
  "usabilita.b4.risk.nota": "Titolare, rischio residuo e trattamento li decide il risk manager.",

  // F20: eliminazione e archiviazione
  "usabilita.b4.del.titolo": "Eliminazione",
  "usabilita.b4.del.aiuto": "Non ha storia: se è un doppione o è stato creato per errore, puoi eliminarlo.",
  "usabilita.b4.del.elimina": "Elimina",
  "usabilita.b4.del.conferma": "Eliminare l'elemento? Sparisce da elenchi e ricerche; il registro di audit lo ricorda.",
  "usabilita.b4.del.confermaLegami": {
    one: "Eliminare l'elemento? Si toglie anche {count} collegamento con altri elementi.",
    other: "Eliminare l'elemento? Si tolgono anche {count} collegamenti con altri elementi.",
  },
  "usabilita.b4.del.storia": "Non si elimina perché ha una storia ({what}): chiudilo con il suo processo.",
  "usabilita.b4.del.b.children": { one: "{count} elemento figlio", other: "{count} elementi figli" },
  "usabilita.b4.del.b.comments": { one: "{count} commento", other: "{count} commenti" },
  "usabilita.b4.del.b.attachments": { one: "{count} allegato", other: "{count} allegati" },
  "usabilita.b4.del.b.approvals": { one: "{count} approvazione", other: "{count} approvazioni" },
  "usabilita.b4.del.b.work_logs": { one: "{count} registrazione di ore", other: "{count} registrazioni di ore" },
  "usabilita.b4.del.b.evidence": { one: "{count} evidenza", other: "{count} evidenze" },
  "usabilita.b4.del.b.deployments": { one: "{count} rilascio", other: "{count} rilasci" },
  "usabilita.b4.team.archivia": "Archivia il team",
  "usabilita.b4.team.conferma": "Archiviare «{name}»? Esce da elenchi, board e capacità; ore e assegnazioni restano.",
  "usabilita.b4.team.archiviati": { one: "{count} team archiviato", other: "{count} team archiviati" },
  "usabilita.b4.team.ripristina": "Ripristina",
} satisfies Source;
