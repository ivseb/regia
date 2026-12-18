// Ciò che si vede si può anche cambiare: asset, campagne e ricette, notifiche normative, collegamenti dei problemi,
// evidenze, incarichi di audit, incidenti letti da ServiceNow (C7-C21).
import type { Source } from "../types";

export default {
  "gestibile.salva": "Salva",
  "gestibile.modifica": "Modifica",
  "gestibile.annulla": "Annulla",

  "gestibile.cmp.titolo": "Modifica {code}",
  "gestibile.cmp.fatto": "Campagna {code} aggiornata.",
  "gestibile.cmp.soggetto":
    "La CVE e il pacchetto non si cambiano: da loro dipende l'elenco dei servizi. Se il soggetto è sbagliato, chiudi la campagna e aprine un'altra.",

  "gestibile.ricette.sezione": "Ricette di correzione",
  "gestibile.ricette.riga": "Ricette ({count})",
  "gestibile.ricette.titolo": "Modifica {code}",
  "gestibile.ricette.fatto": "Ricetta {code} aggiornata.",
  "gestibile.ricette.tolta": "Ricetta {code} tolta.",
  "gestibile.ricette.usata": { one: "usata da {count} campagna", other: "usata da {count} campagne" },
  "gestibile.ricette.libera": "non usata",
  "gestibile.ricette.usata_modifica": {
    one: "La usa {count} campagna: vedrà la ricetta corretta.",
    other: "La usano {count} campagne: vedranno la ricetta corretta.",
  },
  "gestibile.ricette.togli": "Togli",
  "gestibile.ricette.togli_titolo": "Togliere la ricetta {code} ({pkg})?",
  "gestibile.ricette.togli_usata": {
    one: "La usa {count} campagna: resta aperta, ma senza ricetta.",
    other: "La usano {count} campagne: restano aperte, ma senza ricetta.",
  },
  "gestibile.ricette.togli_libera": "Nessuna campagna la usa. Non si può rimettere: se serve, la si scrive di nuovo.",
  "gestibile.ricette.togli_si": "Sì, togli la ricetta",
  "gestibile.ricette.togli_no": "No, tienila",

  "gestibile.notifica.correggi": "Correggi l'invio",
  "gestibile.notifica.riapri": "Torna indietro: la notifica è dovuta",
  "gestibile.notifica.correggi_titolo": "Correggere l'invio registrato?",
  "gestibile.notifica.riapri_titolo": "Rimettere la notifica tra quelle da fare?",
  "gestibile.notifica.correggi_testo":
    "Cambia data, protocollo o canale. L'invio di prima resta scritto nella cronologia dell'incidente, con il motivo.",
  "gestibile.notifica.riapri_testo":
    "Non è più «non dovuta»: torna da fare e la scadenza riparte. Il motivo di prima resta nella cronologia.",
  "gestibile.notifica.motivo": "Perché (obbligatorio)",
  "gestibile.notifica.correggi_si": "Correggi l'invio",
  "gestibile.notifica.riapri_si": "Rimetti da fare",
  "gestibile.notifica.no": "Lascia com'è",

  "gestibile.timeline.prova":
    "Gli eventi non si modificano né si tolgono: fanno prova. Per correggere, aggiungi un evento nuovo che rettifica.",
  "gestibile.timeline.prova_lettura": "Gli eventi non si modificano né si tolgono: fanno prova.",

  "gestibile.problema.collega": "Collega un lavoro che c'è",
  "gestibile.problema.collega_testo": "Scegli un lavoro già creato: da ora risulta nato da questo problema.",
  "gestibile.problema.lavoro": "Lavoro",
  "gestibile.problema.cerca": "Cerca per chiave o titolo",
  "gestibile.problema.collega_si": "Collega",
  "gestibile.problema.togli": "Togli",
  "gestibile.problema.togli_titolo": "Togliere il collegamento con {work}?",
  "gestibile.problema.togli_testo":
    "Il lavoro non si cancella e non si chiude: resta dov'è, ma non risulta più nato da questo problema.",
  "gestibile.problema.togli_continuita": "Il rilievo resta senza lavoro e se ne può creare un altro.",
  "gestibile.problema.togli_si": "Sì, togli il collegamento",
  "gestibile.problema.togli_no": "No, lascialo",

  "gestibile.evidenza.modifica": "Correggi l'evidenza",
  "gestibile.evidenza.scaduta_testo":
    "L'evidenza è scaduta: se la correggi torna in bozza e deve essere validata di nuovo da un'altra persona.",
  "gestibile.evidenza.valida_dal": "Valida dal",
  "gestibile.evidenza.salva_bozza": "Salva e rimetti in bozza",
  "gestibile.evidenza.bloccata":
    "L'evidenza è già approvata e firmata: non si modifica, altrimenti la firma non varrebbe più.",
  "gestibile.evidenza.bloccata_rimedio":
    "L'evidenza è già approvata e firmata, quindi non si modifica (la firma non varrebbe più). Per cambiarla, revocala e carica quella giusta.",

  "gestibile.audit.modifica": "Modifica l'incarico",
  "gestibile.audit.chiuso":
    "L'incarico è chiuso e non si riapre: le conclusioni restano com'erano. Per continuare, apri un nuovo incarico sullo stesso perimetro.",
  "gestibile.audit.controlli_aiuto":
    "Un controllo con campioni, esami, richieste o rilievi già registrati non si toglie.",
  "gestibile.audit.cambia_controlli": "Cambia i controlli ({count})",

  "gestibile.sn.collega": "Collega a un incidente che c'è",
  "gestibile.sn.collega_testo": "Se l'incidente è già in Regia, collegalo invece di crearne un altro.",
  "gestibile.sn.cerca": "Cerca per chiave o titolo",
  "gestibile.sn.collega_si": "Collega",
  "gestibile.sn.non_rilevanti": "Non rilevanti ({count})",
  "gestibile.sn.rimetti": "Rimetti in attesa",
} satisfies Source;
