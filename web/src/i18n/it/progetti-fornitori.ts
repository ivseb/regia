// Progetti, passo 4: fornitori (contratto, SAL, deliverable), conflitti tra progetti e programma.
import type { Source } from "../types";

export default {
  "progetti.voci.source.claims": "dai SAL accettati",
  "progetti.voci.source.deliverables": "dai deliverable accettati",
  "progetti.overview.reason.conflicts": "Altri progetti lavorano sulle stesse applicazioni nello stesso periodo",

  // Nomi di ripiego dei tipi rinominabili.
  "progetti.fornitori.name.claim": "SAL",
  "progetti.fornitori.name.claims": "SAL",
  "progetti.fornitori.name.wp": "Work package",
  "progetti.fornitori.name.wps": "Work package",
  "progetti.fornitori.name.deliverable": "Deliverable",
  "progetti.fornitori.name.deliverables": "Deliverable",

  // Contratto e contatto.
  "progetti.fornitori.title": "Fornitore e contratto",
  "progetti.fornitori.supplierNone": "Scegli il fornitore del work package per poter indicare un contatto.",
  "progetti.fornitori.contractRef": "Riferimento del contratto",
  "progetti.fornitori.contractAmount": "Importo del contratto",
  "progetti.fornitori.currency": "Valuta",
  "progetti.fornitori.contact": "Contatto del fornitore",
  "progetti.fornitori.contactNone": "Nessun contatto",
  "progetti.fornitori.contactNoMembers": "Il fornitore non ha contatti tra i membri.",
  "progetti.fornitori.updates": "Il fornitore aggiorna da sé",
  "progetti.fornitori.updatesHelp":
    "Se acceso, il contatto dichiara gli avanzamenti e consegna i lavori; se spento lo fa il PM.",
  "progetti.fornitori.saveContract": "Salva il contratto",
  "progetti.fornitori.amountsHidden": "Gli importi non sono visibili con il tuo ruolo.",
  "progetti.fornitori.acceptedTotal": "Importi accettati: {amount}",
  "progetti.fornitori.none": "Nessuno",

  // SAL.
  "progetti.fornitori.claims.empty": "Nessuno ancora.",
  "progetti.fornitori.claims.number": "n. {number}",
  "progetti.fornitori.claims.period": "Data di riferimento",
  "progetti.fornitori.claims.percent": "Percentuale",
  "progetti.fornitori.claims.amount": "Importo",
  "progetti.fornitori.claims.value": "Avanzamento",
  "progetti.fornitori.claims.status": "Stato",
  "progetti.fornitori.claims.declare": "Dichiara un {name}",
  "progetti.fornitori.claims.declareHelp":
    "La percentuale è quella complessiva raggiunta: non può scendere sotto l'ultima accettata. Solo quelli accettati fanno salire l'avanzamento.",
  "progetti.fornitori.claims.percentLabel": "Percentuale complessiva (0-100)",
  "progetti.fornitori.claims.amountLabel": "Importo del periodo",
  "progetti.fornitori.claims.periodLabel": "Data di riferimento",
  "progetti.fornitori.claims.noteLabel": "Nota (facoltativa)",
  "progetti.fornitori.claims.acceptNow": "Accetta subito",
  "progetti.fornitori.claims.submit": "Invia",
  "progetti.fornitori.claims.needValue": "Indica una percentuale o un importo.",
  "progetti.fornitori.claims.by": "Dichiarato da {who} il {when}",
  "progetti.fornitori.claims.decidedBy": "Deciso da {who} il {when}",
  "progetti.fornitori.claims.status.submitted": "Da accettare",
  "progetti.fornitori.claims.status.accepted": "Accettato",
  "progetti.fornitori.claims.status.rejected": "Respinto",
  "progetti.fornitori.claims.status.withdrawn": "Ritirato",
  "progetti.fornitori.accept": "Accetta",
  "progetti.fornitori.reject": "Respingi",
  "progetti.fornitori.confirmReject": "Conferma il rifiuto",
  "progetti.fornitori.cancel": "Annulla",
  "progetti.fornitori.reasonLabel": "Motivo (obbligatorio)",

  // Deliverable.
  "progetti.fornitori.deliverables.empty": "Nessuno ancora.",
  "progetti.fornitori.deliverables.new": "Nuovo {name}",
  "progetti.fornitori.deliverables.titleLabel": "Titolo",
  "progetti.fornitori.deliverables.dueLabel": "Scadenza",
  "progetti.fornitori.deliverables.milestoneLabel": "Milestone",
  "progetti.fornitori.deliverables.milestoneNone": "Nessuna milestone",
  "progetti.fornitori.deliverables.add": "Aggiungi",
  "progetti.fornitori.deliverables.due": "Scadenza {date}",
  "progetti.fornitori.deliverables.milestone": "Milestone {title}",
  "progetti.fornitori.deliverables.deliver": "Consegna",
  "progetti.fornitori.deliverables.noteLabel": "Nota di consegna (facoltativa)",
  "progetti.fornitori.deliverables.deliveredBy": "Consegnato da {who} il {when}",
  "progetti.fornitori.deliverables.decidedBy": "Deciso da {who} il {when}",
  "progetti.fornitori.deliverables.status.pending": "Da consegnare",
  "progetti.fornitori.deliverables.status.delivered": "Consegnato",
  "progetti.fornitori.deliverables.status.accepted": "Accettato",
  "progetti.fornitori.deliverables.status.rejected": "Respinto: da consegnare di nuovo",
  "progetti.fornitori.deliverables.status.cancelled": "Annullato",

  // Conflitti con altri progetti.
  "progetti.fornitori.conflict.title": "Conflitti con altri progetti",
  "progetti.fornitori.conflict.until": "Anche il progetto {key} «{title}» modifica {application} fino al {date}",
  "progetti.fornitori.conflict.open": "Anche il progetto {key} «{title}» modifica {application} nello stesso periodo",
  "progetti.fornitori.conflict.restrictedUntil": "Anche un altro progetto modifica {application} fino al {date}",
  "progetti.fornitori.conflict.restrictedOpen": "Anche un altro progetto modifica {application} nello stesso periodo",
  "progetti.fornitori.conflict.mark": "Conflitto",
  "progetti.fornitori.conflict.markTitle": {
    one: "{count} conflitto con un altro progetto",
    other: "{count} conflitti con altri progetti",
  },
  "progetti.fornitori.conflict.count": { one: "{count} conflitto", other: "{count} conflitti" },
  "progetti.fornitori.conflict.itemTitle": "Conflitti di questo work package",

  // SAL da accettare.
  "progetti.fornitori.pending.title": "In attesa di accettazione",
  "progetti.fornitori.pending.count": "{name} da accettare: {count}",
  "progetti.fornitori.pending.markTitle": "{name} da accettare: {count}",
  "progetti.fornitori.pending.column": "Da accettare",
  "progetti.fornitori.conflict.column": "Conflitti",

  // Programma.
  "progetti.fornitori.program.label": "Programma",
  "progetti.fornitori.program.none": "Nessun programma",
  "progetti.fornitori.program.pick": "Metti il progetto in un programma",
  "progetti.fornitori.program.help": "I programmi raccolgono progetti con un obiettivo comune.",
} satisfies Source;
