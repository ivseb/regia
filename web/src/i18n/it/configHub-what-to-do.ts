// Configurazione per chi non è tecnico: «Cosa vuoi fare?» (web/src/configHub/questions.ts), sinonimi per la
// ricerca dell'indice ed etichetta «sola lettura» (web/src/configHub/configIndex.ts, pages/configuration/ConfigHome.tsx).
import type { Source } from "../types";

export default {
  "configHub.whatToDo.title": "Cosa vuoi fare?",
  "configHub.whatToDo.intro": "Le cose che si chiedono più spesso. Vedi solo quelle che puoi fare.",
  "configHub.whatToDo.altre": { one: "Un'altra domanda", other: "Altre {count} domande" },
  "configHub.whatToDo.less": "Mostra meno domande",
  "configHub.whatToDo.q.riprendi": "Riprendere una richiesta ritirata o chiusa per errore",
  "configHub.whatToDo.q.riprendi.h":
    "Apri la richiesta e usa «Riprendi» nel pannello «Percorso». Se manca, chi amministra i processi lo aggiunge da lì con un clic, oppure riporta solo quella richiesta in una fase già attraversata con «Correggi la fase».",
  "configHub.whatToDo.q.coinvolgi": "Coinvolgere un team in un processo",
  "configHub.whatToDo.q.obbligatorio": "Rendere obbligatorio un campo",
  "configHub.whatToDo.q.obbligatorio.h": "Apri il campo e scegli da quale fase è obbligatorio.",
  "configHub.whatToDo.q.fasiPiano": "Cambiare le fasi del piano di un progetto",
  "configHub.whatToDo.q.fasiPiano.h":
    "I modelli di piano dicono con quali fasi nasce un progetto: duplicane uno e adattalo.",
  "configHub.whatToDo.q.passaggio": "Cambiare i passaggi di stato di un tipo",
  "configHub.whatToDo.q.passaggio.h":
    "Si sceglie il processo del tipo (richiesta, progetto…): il disegno dei passaggi è in cima alla pagina.",
  "configHub.whatToDo.q.approva": "Decidere chi approva",
  "configHub.whatToDo.q.approva.h": "Nel processo, apri il passaggio: lì scegli se serve un'approvazione e di chi.",
  "configHub.whatToDo.q.comitato": "Cambiare i membri di un comitato",
  "configHub.whatToDo.q.questionario": "Aggiungere una domanda a un questionario",
  "configHub.whatToDo.q.persona": "Aggiungere una persona o cambiare che cosa può fare",
  "configHub.whatToDo.q.sostituisci": "Sostituire chi è assente o se ne va",
  "configHub.whatToDo.q.sostituisci.h":
    "Apri la persona: in fondo alla scheda, «Quando è assente», scegli chi decide al posto suo e fino a quando. Per chi lascia l'azienda usa «Sospendi» con il passaggio di consegne.",
  "configHub.whatToDo.q.sostituisci.k":
    "ferie sostituto sostituti sostituire sostituzione sostituisce assente assenza assenze malattia delega delegare consegne passaggio se ne va lascia lascio licenziamento",
  "configHub.whatToDo.q.avvisi": "Mandare un avviso o fare un'azione in automatico",
  "configHub.whatToDo.q.avvisi.h":
    "Le regole «Quando… allora…» stanno nel processo. In Automazioni vedi quando sono partite.",
  "configHub.whatToDo.q.norma": "Decidere a quali applicazioni vale una norma",
  "configHub.whatToDo.q.rilascio": "Cambiare che cosa blocca un rilascio",
  "configHub.whatToDo.q.sistema": "Collegare un sistema esterno",
  "configHub.indice.readOnly": "sola lettura",
  "configHub.indice.openReadOnly": "Apri {name} (sola lettura)",
  "configHub.indice.e.people.k":
    "utenti utente membri invito invitare aggiungere persona permessi ruoli gruppi team accesso password mfa sicurezza sostituto sostituti sostituire sostituzione sostituisce assente assenza assenze ferie malattia delega consegne passaggio se ne va lascia",
  "configHub.indice.e.fields.k": "obbligatorio obbligatori campo dato dati modulo attributo",
  "configHub.indice.e.processes.k":
    "flusso workflow stati fase passaggio approvazione approvatore chi approva controllo controlli riaprire riprendere tornare indietro ritirata",
  "configHub.indice.e.automations.k": "notifiche notifica avvisi email regole automatiche",
  "configHub.indice.e.reviews.k":
    "questionario questionari domanda domande parere team sicurezza legale architetture privacy sollecito",
  "configHub.indice.e.bodies.k": "comitato comitati chi approva approvatore approvazione consiglio",
  "configHub.indice.e.scorecard.k": "priorità punteggio criteri pesi classifica",
  "configHub.indice.e.gate.k": "rilascio deploy blocco produzione deroga deroghe",
  "configHub.indice.e.vulns.k": "sicurezza cve scadenze sla renovate azioni ci workflow dipendenze correzioni",
  "configHub.indice.e.rules.k": "legale normativa leggi dora nis2 gdpr compliance perimetro",
  "configHub.indice.e.webhooks.k": "notifiche eventi sistema esterno integrazione collegare",
} satisfies Source;
