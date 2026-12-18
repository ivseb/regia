// Progetti: fornitori (contratto, SAL, deliverable), conflitti tra progetti e programma.
import type { Source } from "../types";

export default {
  "projects.voci.source.claims": "dai SAL accettati",
  "projects.voci.source.deliverables": "dai deliverable accettati",
  "projects.overview.reason.conflicts": "Altri progetti lavorano sulle stesse applicazioni nello stesso periodo",

  // Nomi di ripiego dei tipi rinominabili.
  "projects.fornitori.name.claim": "SAL",
  "projects.fornitori.name.claims": "SAL",
  "projects.fornitori.name.wp": "Work package",
  "projects.fornitori.name.wps": "Work package",
  "projects.fornitori.name.deliverable": "Deliverable",
  "projects.fornitori.name.deliverables": "Deliverable",

  // Contratto e contatto.
  "projects.fornitori.title": "Fornitore e contratto",
  "projects.fornitori.supplierNone": "Scegli il fornitore del work package per poter indicare un contatto.",
  "projects.fornitori.contractRef": "Riferimento del contratto",
  "projects.fornitori.contractAmount": "Importo del contratto",
  "projects.fornitori.currency": "Valuta",
  "projects.fornitori.contact": "Contatto del fornitore",
  "projects.fornitori.contactNone": "Nessun contatto",
  "projects.fornitori.contactNoMembers": "Il fornitore non ha contatti tra i membri.",
  "projects.fornitori.updates": "Il fornitore aggiorna da sé",
  "projects.fornitori.updatesHelp":
    "Se acceso, il contatto dichiara gli avanzamenti e consegna i lavori; se spento lo fa il PM.",
  "projects.fornitori.saveContract": "Salva il contratto",
  "projects.fornitori.amountsHidden": "Gli importi non sono visibili con il tuo ruolo.",
  "projects.fornitori.acceptedTotal": "Importi accettati: {amount}",
  "projects.fornitori.none": "Nessuno",

  // SAL.
  "projects.fornitori.claims.empty": "Nessuno ancora.",
  "projects.fornitori.claims.number": "n. {number}",
  "projects.fornitori.claims.period": "Data di riferimento",
  "projects.fornitori.claims.percent": "Percentuale",
  "projects.fornitori.claims.amount": "Importo",
  "projects.fornitori.claims.value": "Avanzamento",
  "projects.fornitori.claims.status": "Stato",
  "projects.fornitori.claims.declare": "Dichiara un {name}",
  "projects.fornitori.claims.declareHelp":
    "La percentuale è quella complessiva raggiunta: non può scendere sotto l'ultima accettata. Solo quelli accettati fanno salire l'avanzamento.",
  "projects.fornitori.claims.percentLabel": "Percentuale complessiva (0-100)",
  "projects.fornitori.claims.amountLabel": "Importo del periodo",
  "projects.fornitori.claims.periodLabel": "Data di riferimento",
  "projects.fornitori.claims.noteLabel": "Nota (facoltativa)",
  "projects.fornitori.claims.acceptNow": "Accetta subito",
  "projects.fornitori.claims.submit": "Invia",
  "projects.fornitori.claims.needValue": "Indica una percentuale o un importo.",
  "projects.fornitori.claims.by": "Dichiarato da {who} il {when}",
  "projects.fornitori.claims.decidedBy": "Deciso da {who} il {when}",
  "projects.fornitori.claims.status.submitted": "Da accettare",
  "projects.fornitori.claims.status.accepted": "Accettato",
  "projects.fornitori.claims.status.rejected": "Respinto",
  "projects.fornitori.claims.status.withdrawn": "Ritirato",
  "projects.fornitori.accept": "Accetta",
  "projects.fornitori.reject": "Respingi",
  "projects.fornitori.confirmReject": "Conferma il rifiuto",
  "projects.fornitori.cancel": "Annulla",
  "projects.fornitori.reasonLabel": "Motivo (obbligatorio)",

  // Deliverable.
  "projects.fornitori.deliverables.empty": "Nessuno ancora.",
  "projects.fornitori.deliverables.new": "Nuovo {name}",
  "projects.fornitori.deliverables.titleLabel": "Titolo",
  "projects.fornitori.deliverables.dueLabel": "Scadenza",
  "projects.fornitori.deliverables.milestoneLabel": "Milestone",
  "projects.fornitori.deliverables.milestoneNone": "Nessuna milestone",
  "projects.fornitori.deliverables.add": "Aggiungi",
  "projects.fornitori.deliverables.due": "Scadenza {date}",
  "projects.fornitori.deliverables.milestone": "Milestone {title}",
  "projects.fornitori.deliverables.deliver": "Consegna",
  "projects.fornitori.deliverables.noteLabel": "Nota di consegna (facoltativa)",
  "projects.fornitori.deliverables.deliveredBy": "Consegnato da {who} il {when}",
  "projects.fornitori.deliverables.decidedBy": "Deciso da {who} il {when}",
  "projects.fornitori.deliverables.status.pending": "Da consegnare",
  "projects.fornitori.deliverables.status.delivered": "Consegnato",
  "projects.fornitori.deliverables.status.accepted": "Accettato",
  "projects.fornitori.deliverables.status.rejected": "Respinto: da consegnare di nuovo",
  "projects.fornitori.deliverables.status.cancelled": "Annullato",

  // Conflitti con altri progetti.
  "projects.fornitori.conflict.title": "Conflitti con altri progetti",
  "projects.fornitori.conflict.until": "Anche il progetto {key} «{title}» modifica {application} fino al {date}",
  "projects.fornitori.conflict.open": "Anche il progetto {key} «{title}» modifica {application} nello stesso periodo",
  "projects.fornitori.conflict.restrictedUntil": "Anche un altro progetto modifica {application} fino al {date}",
  "projects.fornitori.conflict.restrictedOpen": "Anche un altro progetto modifica {application} nello stesso periodo",
  "projects.fornitori.conflict.mark": "Conflitto",
  "projects.fornitori.conflict.markTitle": {
    one: "{count} conflitto con un altro progetto",
    other: "{count} conflitti con altri progetti",
  },
  "projects.fornitori.conflict.count": { one: "{count} conflitto", other: "{count} conflitti" },
  "projects.fornitori.conflict.itemTitle": "Conflitti di questo work package",

  // SAL da accettare.
  "projects.fornitori.pending.title": "In attesa di accettazione",
  "projects.fornitori.pending.count": "{name} da accettare: {count}",
  "projects.fornitori.pending.markTitle": "{name} da accettare: {count}",
  "projects.fornitori.pending.column": "Da accettare",
  "projects.fornitori.conflict.column": "Conflitti",

  // Programma.
  "projects.fornitori.program.label": "Programma",
  "projects.fornitori.program.none": "Nessun programma",
  "projects.fornitori.program.pick": "Metti il progetto in un programma",
  "projects.fornitori.program.help": "I programmi raccolgono progetti con un obiettivo comune.",
} satisfies Source;
