// Azioni pronte nelle Impostazioni: «Cosa vuoi fare?» e indice (web/src/configHub/questions.ts, configIndex.ts).
import type { Source } from "../types";

export default {
  "configHub.whatToDo.q.azDomanda": "Aggiungere o togliere una domanda nel questionario del mio team",
  "configHub.whatToDo.q.azCampo": "Rendere obbligatorio un campo da una fase",
  "configHub.whatToDo.q.azIndietro": "Aggiungere un passaggio per tornare indietro",
  "configHub.whatToDo.q.azSla": "Cambiare i giorni per correggere le vulnerabilità di una gravità",
  "configHub.whatToDo.q.azNorma": "Dire che una norma vale anche per un'applicazione",
  "configHub.indice.e.azDomanda.t": "Domanda in un questionario",
  "configHub.indice.e.azDomanda.d": "Aggiungi o togli una domanda nel questionario del tuo team, con anteprima.",
  "configHub.indice.e.azDomanda.k": "azione pronta questionario domanda aggiungere togliere parere team",
  "configHub.indice.e.azCampo.t": "Campo obbligatorio da una fase",
  "configHub.indice.e.azCampo.d":
    "Scegli processo, fase e campo: il campo deve essere compilato per entrare nella fase.",
  "configHub.indice.e.azCampo.k": "azione pronta obbligatorio obbligatori campo compilare fase controllo",
  "configHub.indice.e.azIndietro.t": "Passaggio per tornare indietro",
  "configHub.indice.e.azIndietro.d": "Aggiungi un passaggio da una fase a una precedente e sposta le richieste ferme.",
  "configHub.indice.e.azIndietro.k":
    "azione pronta tornare indietro riaprire riprendere passaggio fase richieste ferme",
  "configHub.indice.e.azSla.t": "Giorni per correggere",
  "configHub.indice.e.azSla.d":
    "Cambia i giorni per correggere le vulnerabilità di una gravità, con quante cambiano scadenza.",
  "configHub.indice.e.azSla.k": "azione pronta sla scadenza giorni gravità vulnerabilità sicurezza",
  "configHub.indice.e.azNorma.t": "Norma valida per un'applicazione",
  "configHub.indice.e.azNorma.d":
    "Segna una norma come applicabile a un'applicazione, con l'approvazione di un secondo responsabile.",
  "configHub.indice.e.azNorma.k": "azione pronta legale norma normativa applicabilità applicazione perimetro",
} satisfies Source;
