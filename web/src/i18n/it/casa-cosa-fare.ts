// Configurazione per chi non è tecnico: «Cosa vuoi fare?» (web/src/casa/questions.ts), sinonimi per la
// ricerca dell'indice ed etichetta «sola lettura» (web/src/casa/configIndex.ts, pages/ConfigHome.tsx).
import type { Source } from "../types";

export default {
  "casa.cosaFare.title": "Cosa vuoi fare?",
  "casa.cosaFare.intro": "Le cose che si chiedono più spesso. Vedi solo quelle che puoi fare.",
  "casa.cosaFare.altre": { one: "Un'altra domanda", other: "Altre {count} domande" },
  "casa.cosaFare.meno": "Mostra meno domande",
  "casa.cosaFare.q.riprendi": "Riprendere una richiesta ritirata o chiusa per errore",
  "casa.cosaFare.q.riprendi.h":
    "Apri la richiesta e usa «Riprendi» nel pannello «Percorso». Se manca, chi amministra i processi lo aggiunge da lì con un clic, oppure riporta solo quella richiesta in una fase già attraversata con «Correggi la fase».",
  "casa.cosaFare.q.coinvolgi": "Coinvolgere un team in un processo",
  "casa.cosaFare.q.obbligatorio": "Rendere obbligatorio un campo",
  "casa.cosaFare.q.obbligatorio.h": "Apri il campo e scegli da quale fase è obbligatorio.",
  "casa.cosaFare.q.fasiPiano": "Cambiare le fasi del piano di un progetto",
  "casa.cosaFare.q.fasiPiano.h":
    "I modelli di piano dicono con quali fasi nasce un progetto: duplicane uno e adattalo.",
  "casa.cosaFare.q.passaggio": "Cambiare i passaggi di stato di un tipo",
  "casa.cosaFare.q.passaggio.h":
    "Si sceglie il processo del tipo (richiesta, progetto…): il disegno dei passaggi è in cima alla pagina.",
  "casa.cosaFare.q.approva": "Decidere chi approva",
  "casa.cosaFare.q.approva.h": "Nel processo, apri il passaggio: lì scegli se serve un'approvazione e di chi.",
  "casa.cosaFare.q.comitato": "Cambiare i membri di un comitato",
  "casa.cosaFare.q.questionario": "Aggiungere una domanda a un questionario",
  "casa.cosaFare.q.persona": "Aggiungere una persona o cambiare che cosa può fare",
  "casa.cosaFare.q.sostituisci": "Sostituire chi è assente o se ne va",
  "casa.cosaFare.q.sostituisci.h":
    "Apri la persona: in fondo alla scheda, «Quando è assente», scegli chi decide al posto suo e fino a quando. Per chi lascia l'azienda usa «Sospendi» con il passaggio di consegne.",
  "casa.cosaFare.q.sostituisci.k":
    "ferie sostituto sostituti sostituire sostituzione sostituisce assente assenza assenze malattia delega delegare consegne passaggio se ne va lascia lascio licenziamento",
  "casa.cosaFare.q.avvisi": "Mandare un avviso o fare un'azione in automatico",
  "casa.cosaFare.q.avvisi.h":
    "Le regole «Quando… allora…» stanno nel processo. In Automazioni vedi quando sono partite.",
  "casa.cosaFare.q.norma": "Decidere a quali applicazioni vale una norma",
  "casa.cosaFare.q.rilascio": "Cambiare che cosa blocca un rilascio",
  "casa.cosaFare.q.sistema": "Collegare un sistema esterno",
  "casa.indice.readOnly": "sola lettura",
  "casa.indice.openReadOnly": "Apri {name} (sola lettura)",
  "casa.indice.e.people.k":
    "utenti utente membri invito invitare aggiungere persona permessi ruoli gruppi team accesso password mfa sicurezza sostituto sostituti sostituire sostituzione sostituisce assente assenza assenze ferie malattia delega consegne passaggio se ne va lascia",
  "casa.indice.e.fields.k": "obbligatorio obbligatori campo dato dati modulo attributo",
  "casa.indice.e.processes.k":
    "flusso workflow stati fase passaggio approvazione approvatore chi approva controllo controlli riaprire riprendere tornare indietro ritirata",
  "casa.indice.e.automations.k": "notifiche notifica avvisi email regole automatiche",
  "casa.indice.e.reviews.k":
    "questionario questionari domanda domande parere team sicurezza legale architetture privacy sollecito",
  "casa.indice.e.bodies.k": "comitato comitati chi approva approvatore approvazione consiglio",
  "casa.indice.e.scorecard.k": "priorità punteggio criteri pesi classifica",
  "casa.indice.e.gate.k": "rilascio deploy blocco produzione deroga deroghe",
  "casa.indice.e.vulns.k": "sicurezza cve scadenze sla renovate azioni ci workflow dipendenze correzioni",
  "casa.indice.e.rules.k": "legale normativa leggi dora nis2 gdpr compliance perimetro",
  "casa.indice.e.webhooks.k": "notifiche eventi sistema esterno integrazione collegare",
} satisfies Source;
