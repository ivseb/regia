// Organi e sedute: finestre con «Cambia giorno o ora», avviso sulle feste,
// consegne con i ruoli negli organi, assenza di presidente e segretario, «Dove interviene questo organo»,
// «Riunisci questi organi» e i campi obbligatori del nuovo organo (pages/Governance.tsx, pages/agenda, comitati/).
import type { Source } from "../types";

export default {
  // Finestre: prossime date a elenco chiuso
  "bodies.finestre.prossime": "Prossime: {dates}",
  "bodies.finestre.altre": " e altre {count}",
  "bodies.finestre.da": "prenotata da {name}",
  "bodies.finestre.spostaInvece":
    "Se serve solo un altro giorno o un'altra ora, sposta la finestra: le prenotazioni restano valide e chi le ha fatte riceve l'avviso.",
  "bodies.finestre.spostaQuesta": "Sposta questa finestra",

  // «Cambia giorno o ora»
  "bodies.sposta.apri": "Cambia giorno o ora",
  "bodies.sposta.aiuto":
    "Scegli la serie e il nuovo giorno o la nuova ora. Le finestre restano le stesse, con le loro prenotazioni: cambia solo il quando. Prima di confermare vedi cosa si sposta e chi viene avvisato.",
  "bodies.sposta.aiutoUna": "Cambia il giorno o l'ora di questa finestra. Le prenotazioni restano valide.",
  "bodies.sposta.quale": "Quale serie",
  "bodies.sposta.serie": {
    one: "Ogni {day} alle {time} ({count} finestra)",
    other: "Ogni {day} alle {time} ({count} finestre)",
  },
  "bodies.sposta.nuovoGiorno": "Nuovo giorno della settimana",
  "bodies.sposta.nuovaOra": "Nuova ora di inizio",
  "bodies.sposta.calcolo": "Controllo cosa cambia…",
  "bodies.sposta.anteprima": {
    one: "Si sposta {count} finestra, dal {from} al {to}.",
    other: "Si spostano {count} finestre: la prima dal {from} al {to}, l'ultima al {last}.",
  },
  "bodies.sposta.prenotazioni": {
    one: "{count} prenotazione resta valida.",
    other: "{count} prenotazioni restano valide.",
  },
  "bodies.sposta.nessunaPrenotazione": "Nessuna prenotazione da spostare.",
  "bodies.sposta.avvisati": {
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
  "bodies.sposta.chiudi": "Chiudi",

  // Pubblicare nei giorni di festa
  "bodies.pubblica.feste": {
    one: "Attenzione: una data cade in un giorno di festa o di chiusura: {dates}.",
    other: "Attenzione: {count} date cadono in un giorno di festa o di chiusura: {dates}.",
  },
  "bodies.pubblica.salta": "Salta i giorni di festa e di chiusura",
  "bodies.pubblica.saltate": { one: "Saltata {count} data di festa.", other: "Saltate {count} date di festa." },

  // Campi obbligatori del nuovo organo
  "bodies.form.obbligatorio": "obbligatorio",
  "bodies.form.tipoScegli": "Scegli il tipo",
  "bodies.form.tipoManca": "Scegli il tipo dell'organo: se nessuno va bene, «Altro organo».",
  "bodies.form.nomeManca": "Scrivi il nome dell'organo.",
  "bodies.form.presidenteManca": "Scegli il presidente: ogni organo ne ha uno.",

  // Assenza di chi ha un ruolo nell'organo
  "bodies.assente.presidente":
    "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non presiede le sedute",
  "bodies.assente.segretario":
    "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non verbalizza le sedute",
  "bodies.assente.membro": "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non vota",
  "bodies.assente.elenco": "Assenti adesso: {names}.",

  // Consegne: ruoli negli organi
  "bodies.consegne.apri": "Organi e sedute",
  "bodies.consegne.presidente": "Presidente di «{title}»",
  "bodies.consegne.segretario": "Segretario di «{title}»",
  "bodies.consegne.membroVota": "Membro votante di «{title}»",
  "bodies.consegne.membroSenzaVoto": "Membro senza voto di «{title}»",
  "bodies.consegne.nota":
    "Presidente e segretario passano alla persona scelta; i membri passano con lo stesso diritto di voto. Le sedute già fissate restano: la presenza si aggiorna alla convocazione.",

  // Calendario
  "bodies.calendario.giaSopra": "Le sedute del mese sono quelle dell'elenco «Prossime sedute», qui sopra.",

  // Dove interviene l'organo
  "bodies.dove.titolo": "Dove interviene questo organo",
  "bodies.dove.nessuna":
    "Per ora nessuna regola di «Chi approva» nomina «{name}»: finché non lo aggiungi a un cancello o a una regola, non decide niente.",
  "bodies.dove.perTipo": "indicato per tipo",
  "bodies.dove.ambiguo": "più organi di questo tipo: decide il primo in ordine di nome",
  "bodies.dove.inAttesa": {
    one: "{count} richiesta aspetta la decisione di questo organo.",
    other: "{count} richieste aspettano la decisione di questo organo.",
  },
  "bodies.dove.aggiungi": "Aggiungilo a un cancello o a una regola di «Chi approva»",

  // Riunire due organi
  "bodies.archivia.archivia": "Archivia",
  "bodies.archivia.ripristina": "Ripristina",
  "bodies.archivia.annulla": "Annulla",
  "bodies.archivia.archiviaTitolo": "Archiviare «{name}»?",
  "bodies.archivia.archiviaEffetto":
    "Non si potranno più convocare sedute né fare proposte a questo organo, e le finestre da prenotare spariscono. Le sedute e le decisioni passate restano. Lo puoi ripristinare quando vuoi.",
  "bodies.archivia.regole": {
    one: "Una regola di «Chi approva» lo nomina e non lo troverà più: cambiala prima di archiviare.",
    other: "{count} regole di «Chi approva» lo nominano e non lo troveranno più: cambiale prima di archiviare.",
  },
  "bodies.archivia.vaiRegole": "Vai a «Chi approva»",
  "bodies.archivia.ripristinaTitolo": "Ripristinare «{name}»?",
  "bodies.archivia.ripristinaEffetto":
    "L'organo torna tra quelli attivi: si possono di nuovo convocare sedute e fargli proposte, e le regole di «Chi approva» che lo nominano lo ritrovano.",
  "bodies.archivia.mostra": { one: "Mostra l'organo archiviato", other: "Mostra i {count} organi archiviati" },
  "bodies.archivia.nascondi": "Nascondi gli organi archiviati",

  "bodies.riunisci.doppi":
    "Ci sono due organi dello stesso tipo ({kind}): {names}. Probabilmente sono lo stesso organo.",
  "bodies.riunisci.apri": "Riunisci questi organi",
  "bodies.riunisci.tieni": "Tieni questo organo",
  "bodies.riunisci.sposta": "Riunisci in quello scelto l'organo",
  "bodies.riunisci.anteprima":
    "In «{into}» passano da «{from}»: {members} membri, {groups} gruppi, {meetings} sedute e finestre (con {bookings} prenotazioni), {proposals} proposte, {steps} richieste in attesa e {rules} regole di «Chi approva».",
  "bodies.riunisci.segretario": "«{into}» non aveva il segretario: prende quello dell'altro organo.",
  "bodies.riunisci.presidente": "{name}, che presiedeva l'altro organo, resta tra i membri ma non presiede.",
  "bodies.riunisci.archivia": "«{from}» si archivia: non lo perdi, resta tra gli organi archiviati.",
  "bodies.riunisci.conferma": "Riunisci gli organi",
  "bodies.riunisci.fatto": "Fatto: «{from}» è stato riunito in «{into}» e archiviato.",
} satisfies Source;
