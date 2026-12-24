// Organi e sedute: finestre con «Cambia giorno o ora», avviso sulle feste,
// consegne con i ruoli negli organi, assenza di presidente e segretario, «Dove interviene questo organo»,
// «Riunisci questi organi» e i campi obbligatori del nuovo organo (pages/committees/Governance.tsx, pages/agenda, comitati/).
import type { Source } from "../types";

export default {
  // Finestre: prossime date a elenco chiuso
  "bodies.finestre.upcoming": "Prossime: {dates}",
  "bodies.finestre.altre": " e altre {count}",
  "bodies.finestre.da": "prenotata da {name}",
  "bodies.finestre.moveInstead":
    "Se serve solo un altro giorno o un'altra ora, sposta la finestra: le prenotazioni restano valide e chi le ha fatte riceve l'avviso.",
  "bodies.finestre.moveThis": "Sposta questa finestra",

  // «Cambia giorno o ora»
  "bodies.sposta.open": "Cambia giorno o ora",
  "bodies.sposta.aiuto":
    "Scegli la serie e il nuovo giorno o la nuova ora. Le finestre restano le stesse, con le loro prenotazioni: cambia solo il quando. Prima di confermare vedi cosa si sposta e chi viene avvisato.",
  "bodies.sposta.helpA": "Cambia il giorno o l'ora di questa finestra. Le prenotazioni restano valide.",
  "bodies.sposta.quale": "Quale serie",
  "bodies.sposta.serie": {
    one: "Ogni {day} alle {time} ({count} finestra)",
    other: "Ogni {day} alle {time} ({count} finestre)",
  },
  "bodies.sposta.newDay": "Nuovo giorno della settimana",
  "bodies.sposta.newTime": "Nuova ora di inizio",
  "bodies.sposta.calcolo": "Controllo cosa cambia…",
  "bodies.sposta.anteprima": {
    one: "Si sposta {count} finestra, dal {from} al {to}.",
    other: "Si spostano {count} finestre: la prima dal {from} al {to}, l'ultima al {last}.",
  },
  "bodies.sposta.bookings": {
    one: "{count} prenotazione resta valida.",
    other: "{count} prenotazioni restano valide.",
  },
  "bodies.sposta.noBooking": "Nessuna prenotazione da spostare.",
  "bodies.sposta.notified": {
    zero: "Non c'è nessuno da avvisare.",
    one: "Riceve l'avviso {count} persona.",
    other: "Ricevono l'avviso {count} persone.",
  },
  "bodies.sposta.feste": "Attenzione: queste nuove date cadono in un giorno di festa o di chiusura: {dates}.",
  "bodies.sposta.conferma": { one: "Sposta la finestra", other: "Sposta le {count} finestre" },
  "bodies.sposta.fatto": {
    one: "Fatto: spostata {count} finestra. Avvisate {notified} persone.",
    other: "Fatto: spostate {count} finestre. Avvisate {notified} persone.",
  },
  "bodies.sposta.close": "Chiudi",

  // Pubblicare nei giorni di festa
  "bodies.pubblica.feste": {
    one: "Attenzione: una data cade in un giorno di festa o di chiusura: {dates}.",
    other: "Attenzione: {count} date cadono in un giorno di festa o di chiusura: {dates}.",
  },
  "bodies.pubblica.salta": "Salta i giorni di festa e di chiusura",
  "bodies.pubblica.saltate": { one: "Saltata {count} data di festa.", other: "Saltate {count} date di festa." },

  // Campi obbligatori del nuovo organo
  "bodies.form.obbligatorio": "obbligatorio",
  "bodies.form.typeChoose": "Scegli il tipo",
  "bodies.form.typeMissing": "Scegli il tipo dell'organo: se nessuno va bene, «Altro organo».",
  "bodies.form.nameMissing": "Scrivi il nome dell'organo.",
  "bodies.form.assignLater": "Da assegnare",

  // Assenza di chi ha un ruolo nell'organo
  "bodies.assente.presidente":
    "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non presiede le sedute",
  "bodies.assente.secretary":
    "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non verbalizza le sedute",
  "bodies.assente.membro": "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non vota",
  "bodies.assente.elenco": "Assenti adesso: {names}.",

  // Consegne: ruoli negli organi
  "bodies.consegne.open": "Organi e sedute",
  "bodies.empty.title": "Nessun organo: serve solo se da voi si decide insieme",
  "bodies.empty.text":
    "Un organo è un gruppo che decide in seduta: un comitato investimenti, un CAB. Se da voi decide una persona sola potete farne a meno.",
  "bodies.empty.create": "Crea il primo organo",
  "bodies.empty.whoApproves": "Scegli chi decide in «Chi approva»",
  "bodies.consegne.presidente": "Presidente di «{title}»",
  "bodies.consegne.secretary": "Segretario di «{title}»",
  "bodies.consegne.memberVotes": "Membro votante di «{title}»",
  "bodies.consegne.memberWithoutVote": "Membro senza voto di «{title}»",
  "bodies.consegne.nota":
    "Presidente e segretario passano alla persona scelta; i membri passano con lo stesso diritto di voto. Le sedute già fissate restano: la presenza si aggiorna alla convocazione.",

  // Calendario
  "bodies.calendario.alreadyAbove": "Le sedute del mese sono quelle dell'elenco «Prossime sedute», qui sopra.",

  // Dove interviene l'organo
  "bodies.dove.titolo": "Dove interviene questo organo",
  "bodies.dove.nessuna":
    "Per ora nessuna regola di «Chi approva» nomina «{name}»: finché non lo aggiungi a un cancello o a una regola, non decide niente.",
  "bodies.dove.perType": "indicato per tipo",
  "bodies.dove.ambiguous": "più organi di questo tipo: decide il primo in ordine di nome",
  "bodies.dove.pending": {
    one: "{count} richiesta aspetta la decisione di questo organo.",
    other: "{count} richieste aspettano la decisione di questo organo.",
  },
  "bodies.dove.add": "Aggiungilo a un cancello o a una regola di «Chi approva»",

  // Riunire due organi
  "bodies.archive.archive": "Archivia",
  "bodies.archive.ripristina": "Ripristina",
  "bodies.archive.annulla": "Annulla",
  "bodies.archive.archiveTitle": "Archiviare «{name}»?",
  "bodies.archive.archiveEffect":
    "Non si potranno più convocare sedute né fare proposte a questo organo, e le finestre da prenotare spariscono. Le sedute e le decisioni passate restano. Lo puoi ripristinare quando vuoi.",
  "bodies.archive.regole": {
    one: "Una regola di «Chi approva» lo nomina e non lo troverà più: cambiala prima di archiviare.",
    other: "{count} regole di «Chi approva» lo nominano e non lo troveranno più: cambiale prima di archiviare.",
  },
  "bodies.archive.goToRules": "Vai a «Chi approva»",
  "bodies.archive.restoreTitle": "Ripristinare «{name}»?",
  "bodies.archive.restoreEffect":
    "L'organo torna tra quelli attivi: si possono di nuovo convocare sedute e fargli proposte, e le regole di «Chi approva» che lo nominano lo ritrovano.",
  "bodies.archive.show": { one: "Mostra l'organo archiviato", other: "Mostra i {count} organi archiviati" },
  "bodies.archive.hide": "Nascondi gli organi archiviati",

  "bodies.riunisci.duplicates":
    "Ci sono due organi dello stesso tipo ({kind}): {names}. Probabilmente sono lo stesso organo.",
  "bodies.riunisci.open": "Riunisci questi organi",
  "bodies.riunisci.keep": "Tieni questo organo",
  "bodies.riunisci.sposta": "Riunisci in quello scelto l'organo",
  "bodies.riunisci.anteprima":
    "In «{into}» passano da «{from}»: {members} membri, {groups} gruppi, {meetings} sedute e finestre (con {bookings} prenotazioni), {proposals} proposte, {steps} richieste in attesa e {rules} regole di «Chi approva».",
  "bodies.riunisci.secretary": "«{into}» non aveva il segretario: prende quello dell'altro organo.",
  "bodies.riunisci.presidente": "{name}, che presiedeva l'altro organo, resta tra i membri ma non presiede.",
  "bodies.riunisci.archive": "«{from}» si archivia: non lo perdi, resta tra gli organi archiviati.",
  "bodies.riunisci.conferma": "Riunisci gli organi",
  "bodies.riunisci.fatto": "Fatto: «{from}» è stato riunito in «{into}» e archiviato.",
} satisfies Source;
