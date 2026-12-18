// Ciò che si vede si può anche cambiare: asset, campagne e ricette, notifiche normative, collegamenti dei problemi,
// evidenze, incarichi di audit, incidenti letti da ServiceNow.
import type { Source } from "../types";

export default {
  "manageable.salva": "Salva",
  "manageable.modifica": "Modifica",
  "manageable.annulla": "Annulla",

  "manageable.cmp.titolo": "Modifica {code}",
  "manageable.cmp.fatto": "Campagna {code} aggiornata.",
  "manageable.cmp.subject":
    "La CVE e il pacchetto non si cambiano: da loro dipende l'elenco dei servizi. Se il soggetto è sbagliato, chiudi la campagna e aprine un'altra.",

  "manageable.ricette.sezione": "Ricette di correzione",
  "manageable.ricette.riga": "Ricette ({count})",
  "manageable.ricette.titolo": "Modifica {code}",
  "manageable.ricette.fatto": "Ricetta {code} aggiornata.",
  "manageable.ricette.tolta": "Ricetta {code} tolta.",
  "manageable.ricette.used": { one: "usata da {count} campagna", other: "usata da {count} campagne" },
  "manageable.ricette.free": "non usata",
  "manageable.ricette.used_edit": {
    one: "La usa {count} campagna: vedrà la ricetta corretta.",
    other: "La usano {count} campagne: vedranno la ricetta corretta.",
  },
  "manageable.ricette.drop": "Togli",
  "manageable.ricette.drop_title": "Togliere la ricetta {code} ({pkg})?",
  "manageable.ricette.drop_used": {
    one: "La usa {count} campagna: resta aperta, ma senza ricetta.",
    other: "La usano {count} campagne: restano aperte, ma senza ricetta.",
  },
  "manageable.ricette.drop_free": "Nessuna campagna la usa. Non si può rimettere: se serve, la si scrive di nuovo.",
  "manageable.ricette.drop_yes": "Sì, togli la ricetta",
  "manageable.ricette.drop_no": "No, tienila",

  "manageable.notifica.fix": "Correggi l'invio",
  "manageable.notifica.riapri": "Torna indietro: la notifica è dovuta",
  "manageable.notifica.fix_title": "Correggere l'invio registrato?",
  "manageable.notifica.reopen_title": "Rimettere la notifica tra quelle da fare?",
  "manageable.notifica.fix_text":
    "Cambia data, protocollo o canale. L'invio di prima resta scritto nella cronologia dell'incidente, con il motivo.",
  "manageable.notifica.reopen_text":
    "Non è più «non dovuta»: torna da fare e la scadenza riparte. Il motivo di prima resta nella cronologia.",
  "manageable.notifica.motivo": "Perché (obbligatorio)",
  "manageable.notifica.fix_yes": "Correggi l'invio",
  "manageable.notifica.reopen_yes": "Rimetti da fare",
  "manageable.notifica.no": "Lascia com'è",

  "manageable.timeline.prova":
    "Gli eventi non si modificano né si tolgono: fanno prova. Per correggere, aggiungi un evento nuovo che rettifica.",
  "manageable.timeline.test_read": "Gli eventi non si modificano né si tolgono: fanno prova.",

  "manageable.problema.collega": "Collega un lavoro che c'è",
  "manageable.problema.link_text": "Scegli un lavoro già creato: da ora risulta nato da questo problema.",
  "manageable.problema.lavoro": "Lavoro",
  "manageable.problema.cerca": "Cerca per chiave o titolo",
  "manageable.problema.link_yes": "Collega",
  "manageable.problema.drop": "Togli",
  "manageable.problema.drop_title": "Togliere il collegamento con {work}?",
  "manageable.problema.drop_text":
    "Il lavoro non si cancella e non si chiude: resta dov'è, ma non risulta più nato da questo problema.",
  "manageable.problema.drop_continuity": "Il rilievo resta senza lavoro e se ne può creare un altro.",
  "manageable.problema.drop_yes": "Sì, togli il collegamento",
  "manageable.problema.drop_no": "No, lascialo",

  "manageable.evidenza.modifica": "Correggi l'evidenza",
  "manageable.evidenza.overdue_text":
    "L'evidenza è scaduta: se la correggi torna in bozza e deve essere validata di nuovo da un'altra persona.",
  "manageable.evidenza.valid_from": "Valida dal",
  "manageable.evidenza.save_draft": "Salva e rimetti in bozza",
  "manageable.evidenza.blocked":
    "L'evidenza è già approvata e firmata: non si modifica, altrimenti la firma non varrebbe più.",
  "manageable.evidenza.blocked_remedy":
    "L'evidenza è già approvata e firmata, quindi non si modifica (la firma non varrebbe più). Per cambiarla, revocala e carica quella giusta.",

  "manageable.audit.modifica": "Modifica l'incarico",
  "manageable.audit.chiuso":
    "L'incarico è chiuso e non si riapre: le conclusioni restano com'erano. Per continuare, apri un nuovo incarico sullo stesso perimetro.",
  "manageable.audit.controls_help":
    "Un controllo con campioni, esami, richieste o rilievi già registrati non si toglie.",
  "manageable.audit.change_controls": "Cambia i controlli ({count})",

  "manageable.sn.collega": "Collega a un incidente che c'è",
  "manageable.sn.link_text": "Se l'incidente è già in Regia, collegalo invece di crearne un altro.",
  "manageable.sn.cerca": "Cerca per chiave o titolo",
  "manageable.sn.link_yes": "Collega",
  "manageable.sn.not_relevant": "Non rilevanti ({count})",
  "manageable.sn.putBack": "Rimetti in attesa",
} satisfies Source;
