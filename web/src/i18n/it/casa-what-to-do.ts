// Configurazione per chi non è tecnico: «Cosa vuoi fare?» (web/src/casa/questions.ts), sinonimi per la
// ricerca dell'indice ed etichetta «sola lettura» (web/src/casa/configIndex.ts, pages/ConfigHome.tsx).
import type { Source } from "../types";

export default {
  "casa.whatToDo.title": "Cosa vuoi fare?",
  "casa.whatToDo.intro": "Le cose che si chiedono più spesso. Vedi solo quelle che puoi fare.",
  "casa.whatToDo.altre": { one: "Un'altra domanda", other: "Altre {count} domande" },
  "casa.whatToDo.less": "Mostra meno domande",
  "casa.whatToDo.q.riprendi": "Riprendere una richiesta ritirata o chiusa per errore",
  "casa.whatToDo.q.riprendi.h":
    "Apri la richiesta e usa «Riprendi» nel pannello «Percorso». Se manca, chi amministra i processi lo aggiunge da lì con un clic, oppure riporta solo quella richiesta in una fase già attraversata con «Correggi la fase».",
  "casa.whatToDo.q.coinvolgi": "Coinvolgere un team in un processo",
  "casa.whatToDo.q.obbligatorio": "Rendere obbligatorio un campo",
  "casa.whatToDo.q.obbligatorio.h": "Apri il campo e scegli da quale fase è obbligatorio.",
  "casa.whatToDo.q.fasiPiano": "Cambiare le fasi del piano di un progetto",
  "casa.whatToDo.q.fasiPiano.h":
    "I modelli di piano dicono con quali fasi nasce un progetto: duplicane uno e adattalo.",
  "casa.whatToDo.q.passaggio": "Cambiare i passaggi di stato di un tipo",
  "casa.whatToDo.q.passaggio.h":
    "Si sceglie il processo del tipo (richiesta, progetto…): il disegno dei passaggi è in cima alla pagina.",
  "casa.whatToDo.q.approva": "Decidere chi approva",
  "casa.whatToDo.q.approva.h": "Nel processo, apri il passaggio: lì scegli se serve un'approvazione e di chi.",
  "casa.whatToDo.q.comitato": "Cambiare i membri di un comitato",
  "casa.whatToDo.q.questionario": "Aggiungere una domanda a un questionario",
  "casa.whatToDo.q.persona": "Aggiungere una persona o cambiare che cosa può fare",
  "casa.whatToDo.q.sostituisci": "Sostituire chi è assente o se ne va",
  "casa.whatToDo.q.sostituisci.h":
    "Apri la persona: in fondo alla scheda, «Quando è assente», scegli chi decide al posto suo e fino a quando. Per chi lascia l'azienda usa «Sospendi» con il passaggio di consegne.",
  "casa.whatToDo.q.sostituisci.k":
    "ferie sostituto sostituti sostituire sostituzione sostituisce assente assenza assenze malattia delega delegare consegne passaggio se ne va lascia lascio licenziamento",
  "casa.whatToDo.q.avvisi": "Mandare un avviso o fare un'azione in automatico",
  "casa.whatToDo.q.avvisi.h":
    "Le regole «Quando… allora…» stanno nel processo. In Automazioni vedi quando sono partite.",
  "casa.whatToDo.q.norma": "Decidere a quali applicazioni vale una norma",
  "casa.whatToDo.q.rilascio": "Cambiare che cosa blocca un rilascio",
  "casa.whatToDo.q.sistema": "Collegare un sistema esterno",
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
