// Ciò che si vede si può anche cambiare: asset, campagne e ricette, notifiche normative, collegamenti dei problemi,
// evidenze, incarichi di audit, incidenti letti da ServiceNow.
import type { Source } from "../types";

export default {
  "manageable.salva": "Salva",
  "manageable.modifica": "Modifica",
  "manageable.annulla": "Annulla",

  "manageable.cmp.titolo": "Modifica {code}",
  "manageable.cmp.fatto": "Campagna {code} aggiornata.",
  "manageable.cmp.soggetto":
    "La CVE e il pacchetto non si cambiano: da loro dipende l'elenco dei servizi. Se il soggetto è sbagliato, chiudi la campagna e aprine un'altra.",

  "manageable.ricette.sezione": "Ricette di correzione",
  "manageable.ricette.riga": "Ricette ({count})",
  "manageable.ricette.titolo": "Modifica {code}",
  "manageable.ricette.fatto": "Ricetta {code} aggiornata.",
  "manageable.ricette.tolta": "Ricetta {code} tolta.",
  "manageable.ricette.usata": { one: "usata da {count} campagna", other: "usata da {count} campagne" },
  "manageable.ricette.libera": "non usata",
  "manageable.ricette.usata_modifica": {
    one: "La usa {count} campagna: vedrà la ricetta corretta.",
    other: "La usano {count} campagne: vedranno la ricetta corretta.",
  },
  "manageable.ricette.togli": "Togli",
  "manageable.ricette.togli_titolo": "Togliere la ricetta {code} ({pkg})?",
  "manageable.ricette.togli_usata": {
    one: "La usa {count} campagna: resta aperta, ma senza ricetta.",
    other: "La usano {count} campagne: restano aperte, ma senza ricetta.",
  },
  "manageable.ricette.togli_libera": "Nessuna campagna la usa. Non si può rimettere: se serve, la si scrive di nuovo.",
  "manageable.ricette.togli_si": "Sì, togli la ricetta",
  "manageable.ricette.togli_no": "No, tienila",

  "manageable.notifica.correggi": "Correggi l'invio",
  "manageable.notifica.riapri": "Torna indietro: la notifica è dovuta",
  "manageable.notifica.correggi_titolo": "Correggere l'invio registrato?",
  "manageable.notifica.riapri_titolo": "Rimettere la notifica tra quelle da fare?",
  "manageable.notifica.correggi_testo":
    "Cambia data, protocollo o canale. L'invio di prima resta scritto nella cronologia dell'incidente, con il motivo.",
  "manageable.notifica.riapri_testo":
    "Non è più «non dovuta»: torna da fare e la scadenza riparte. Il motivo di prima resta nella cronologia.",
  "manageable.notifica.motivo": "Perché (obbligatorio)",
  "manageable.notifica.correggi_si": "Correggi l'invio",
  "manageable.notifica.riapri_si": "Rimetti da fare",
  "manageable.notifica.no": "Lascia com'è",

  "manageable.timeline.prova":
    "Gli eventi non si modificano né si tolgono: fanno prova. Per correggere, aggiungi un evento nuovo che rettifica.",
  "manageable.timeline.prova_lettura": "Gli eventi non si modificano né si tolgono: fanno prova.",

  "manageable.problema.collega": "Collega un lavoro che c'è",
  "manageable.problema.collega_testo": "Scegli un lavoro già creato: da ora risulta nato da questo problema.",
  "manageable.problema.lavoro": "Lavoro",
  "manageable.problema.cerca": "Cerca per chiave o titolo",
  "manageable.problema.collega_si": "Collega",
  "manageable.problema.togli": "Togli",
  "manageable.problema.togli_titolo": "Togliere il collegamento con {work}?",
  "manageable.problema.togli_testo":
    "Il lavoro non si cancella e non si chiude: resta dov'è, ma non risulta più nato da questo problema.",
  "manageable.problema.togli_continuita": "Il rilievo resta senza lavoro e se ne può creare un altro.",
  "manageable.problema.togli_si": "Sì, togli il collegamento",
  "manageable.problema.togli_no": "No, lascialo",

  "manageable.evidenza.modifica": "Correggi l'evidenza",
  "manageable.evidenza.scaduta_testo":
    "L'evidenza è scaduta: se la correggi torna in bozza e deve essere validata di nuovo da un'altra persona.",
  "manageable.evidenza.valida_dal": "Valida dal",
  "manageable.evidenza.salva_bozza": "Salva e rimetti in bozza",
  "manageable.evidenza.bloccata":
    "L'evidenza è già approvata e firmata: non si modifica, altrimenti la firma non varrebbe più.",
  "manageable.evidenza.bloccata_rimedio":
    "L'evidenza è già approvata e firmata, quindi non si modifica (la firma non varrebbe più). Per cambiarla, revocala e carica quella giusta.",

  "manageable.audit.modifica": "Modifica l'incarico",
  "manageable.audit.chiuso":
    "L'incarico è chiuso e non si riapre: le conclusioni restano com'erano. Per continuare, apri un nuovo incarico sullo stesso perimetro.",
  "manageable.audit.controlli_aiuto":
    "Un controllo con campioni, esami, richieste o rilievi già registrati non si toglie.",
  "manageable.audit.cambia_controlli": "Cambia i controlli ({count})",

  "manageable.sn.collega": "Collega a un incidente che c'è",
  "manageable.sn.collega_testo": "Se l'incidente è già in Regia, collegalo invece di crearne un altro.",
  "manageable.sn.cerca": "Cerca per chiave o titolo",
  "manageable.sn.collega_si": "Collega",
  "manageable.sn.non_rilevanti": "Non rilevanti ({count})",
  "manageable.sn.rimetti": "Rimetti in attesa",
} satisfies Source;
