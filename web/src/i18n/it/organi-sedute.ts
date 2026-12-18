// Organi e sedute (verifica di usabilità, giro 10/12): finestre con «Cambia giorno o ora», avviso sulle feste,
// consegne con i ruoli negli organi, assenza di presidente e segretario, «Dove interviene questo organo»,
// «Riunisci questi organi» e i campi obbligatori del nuovo organo (pages/Governance.tsx, pages/agenda, comitati/).
import type { Source } from "../types";

export default {
  // Finestre: prossime date a elenco chiuso
  "organi.finestre.prossime": "Prossime: {dates}",
  "organi.finestre.altre": " e altre {count}",
  "organi.finestre.da": "prenotata da {name}",
  "organi.finestre.spostaInvece":
    "Se serve solo un altro giorno o un'altra ora, sposta la finestra: le prenotazioni restano valide e chi le ha fatte riceve l'avviso.",
  "organi.finestre.spostaQuesta": "Sposta questa finestra",

  // «Cambia giorno o ora»
  "organi.sposta.apri": "Cambia giorno o ora",
  "organi.sposta.aiuto":
    "Scegli la serie e il nuovo giorno o la nuova ora. Le finestre restano le stesse, con le loro prenotazioni: cambia solo il quando. Prima di confermare vedi cosa si sposta e chi viene avvisato.",
  "organi.sposta.aiutoUna": "Cambia il giorno o l'ora di questa finestra. Le prenotazioni restano valide.",
  "organi.sposta.quale": "Quale serie",
  "organi.sposta.serie": {
    one: "Ogni {day} alle {time} ({count} finestra)",
    other: "Ogni {day} alle {time} ({count} finestre)",
  },
  "organi.sposta.nuovoGiorno": "Nuovo giorno della settimana",
  "organi.sposta.nuovaOra": "Nuova ora di inizio",
  "organi.sposta.calcolo": "Controllo cosa cambia…",
  "organi.sposta.anteprima": {
    one: "Si sposta {count} finestra, dal {from} al {to}.",
    other: "Si spostano {count} finestre: la prima dal {from} al {to}, l'ultima al {last}.",
  },
  "organi.sposta.prenotazioni": {
    one: "{count} prenotazione resta valida.",
    other: "{count} prenotazioni restano valide.",
  },
  "organi.sposta.nessunaPrenotazione": "Nessuna prenotazione da spostare.",
  "organi.sposta.avvisati": {
    zero: "Non c'è nessuno da avvisare.",
    one: "Riceve l'avviso {count} persona.",
    other: "Ricevono l'avviso {count} persone.",
  },
  "organi.sposta.feste": "Attenzione: queste nuove date cadono in un giorno di festa o di chiusura: {dates}.",
  "organi.sposta.conferma": { one: "Sposta la finestra", other: "Sposta le {count} finestre" },
  "organi.sposta.fatto": {
    one: "Fatto: spostata {count} finestra. Avvisate {notified} persone.",
    other: "Fatto: spostate {count} finestre. Avvisate {notified} persone.",
  },
  "organi.sposta.chiudi": "Chiudi",

  // Pubblicare nei giorni di festa
  "organi.pubblica.feste": {
    one: "Attenzione: una data cade in un giorno di festa o di chiusura: {dates}.",
    other: "Attenzione: {count} date cadono in un giorno di festa o di chiusura: {dates}.",
  },
  "organi.pubblica.salta": "Salta i giorni di festa e di chiusura",
  "organi.pubblica.saltate": { one: "Saltata {count} data di festa.", other: "Saltate {count} date di festa." },

  // Campi obbligatori del nuovo organo
  "organi.form.obbligatorio": "obbligatorio",
  "organi.form.tipoScegli": "Scegli il tipo",
  "organi.form.tipoManca": "Scegli il tipo dell'organo: se nessuno va bene, «Altro organo».",
  "organi.form.nomeManca": "Scrivi il nome dell'organo.",
  "organi.form.presidenteManca": "Scegli il presidente: ogni organo ne ha uno.",

  // Assenza di chi ha un ruolo nell'organo
  "organi.assente.presidente":
    "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non presiede le sedute",
  "organi.assente.segretario":
    "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non verbalizza le sedute",
  "organi.assente.membro": "assente fino al {date}: {name} lo sostituisce nelle approvazioni, ma non vota",
  "organi.assente.elenco": "Assenti adesso: {names}.",

  // Consegne: ruoli negli organi
  "organi.consegne.apri": "Organi e sedute",
  "organi.consegne.presidente": "Presidente di «{title}»",
  "organi.consegne.segretario": "Segretario di «{title}»",
  "organi.consegne.membroVota": "Membro votante di «{title}»",
  "organi.consegne.membroSenzaVoto": "Membro senza voto di «{title}»",
  "organi.consegne.nota":
    "Presidente e segretario passano alla persona scelta; i membri passano con lo stesso diritto di voto. Le sedute già fissate restano: la presenza si aggiorna alla convocazione.",

  // Calendario
  "organi.calendario.giaSopra": "Le sedute del mese sono quelle dell'elenco «Prossime sedute», qui sopra.",

  // Dove interviene l'organo
  "organi.dove.titolo": "Dove interviene questo organo",
  "organi.dove.nessuna":
    "Per ora nessuna regola di «Chi approva» nomina «{name}»: finché non lo aggiungi a un cancello o a una regola, non decide niente.",
  "organi.dove.perTipo": "indicato per tipo",
  "organi.dove.ambiguo": "più organi di questo tipo: decide il primo in ordine di nome",
  "organi.dove.inAttesa": {
    one: "{count} richiesta aspetta la decisione di questo organo.",
    other: "{count} richieste aspettano la decisione di questo organo.",
  },
  "organi.dove.aggiungi": "Aggiungilo a un cancello o a una regola di «Chi approva»",

  // Riunire due organi
  "organi.archivia.archivia": "Archivia",
  "organi.archivia.ripristina": "Ripristina",
  "organi.archivia.annulla": "Annulla",
  "organi.archivia.archiviaTitolo": "Archiviare «{name}»?",
  "organi.archivia.archiviaEffetto":
    "Non si potranno più convocare sedute né fare proposte a questo organo, e le finestre da prenotare spariscono. Le sedute e le decisioni passate restano. Lo puoi ripristinare quando vuoi.",
  "organi.archivia.regole": {
    one: "Una regola di «Chi approva» lo nomina e non lo troverà più: cambiala prima di archiviare.",
    other: "{count} regole di «Chi approva» lo nominano e non lo troveranno più: cambiale prima di archiviare.",
  },
  "organi.archivia.vaiRegole": "Vai a «Chi approva»",
  "organi.archivia.ripristinaTitolo": "Ripristinare «{name}»?",
  "organi.archivia.ripristinaEffetto":
    "L'organo torna tra quelli attivi: si possono di nuovo convocare sedute e fargli proposte, e le regole di «Chi approva» che lo nominano lo ritrovano.",
  "organi.archivia.mostra": { one: "Mostra l'organo archiviato", other: "Mostra i {count} organi archiviati" },
  "organi.archivia.nascondi": "Nascondi gli organi archiviati",

  "organi.riunisci.doppi":
    "Ci sono due organi dello stesso tipo ({kind}): {names}. Probabilmente sono lo stesso organo.",
  "organi.riunisci.apri": "Riunisci questi organi",
  "organi.riunisci.tieni": "Tieni questo organo",
  "organi.riunisci.sposta": "Riunisci in quello scelto l'organo",
  "organi.riunisci.anteprima":
    "In «{into}» passano da «{from}»: {members} membri, {groups} gruppi, {meetings} sedute e finestre (con {bookings} prenotazioni), {proposals} proposte, {steps} richieste in attesa e {rules} regole di «Chi approva».",
  "organi.riunisci.segretario": "«{into}» non aveva il segretario: prende quello dell'altro organo.",
  "organi.riunisci.presidente": "{name}, che presiedeva l'altro organo, resta tra i membri ma non presiede.",
  "organi.riunisci.archivia": "«{from}» si archivia: non lo perdi, resta tra gli organi archiviati.",
  "organi.riunisci.conferma": "Riunisci gli organi",
  "organi.riunisci.fatto": "Fatto: «{from}» è stato riunito in «{into}» e archiviato.",
} satisfies Source;
