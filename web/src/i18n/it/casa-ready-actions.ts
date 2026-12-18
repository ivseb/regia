// Azioni pronte nelle Impostazioni: «Cosa vuoi fare?» e indice (web/src/casa/questions.ts, configIndex.ts).
import type { Source } from "../types";

export default {
  "casa.whatToDo.q.azDomanda": "Aggiungere o togliere una domanda nel questionario del mio team",
  "casa.whatToDo.q.azCampo": "Rendere obbligatorio un campo da una fase",
  "casa.whatToDo.q.azIndietro": "Aggiungere un passaggio per tornare indietro",
  "casa.whatToDo.q.azSla": "Cambiare i giorni per correggere le vulnerabilità di una gravità",
  "casa.whatToDo.q.azNorma": "Dire che una norma vale anche per un'applicazione",
  "casa.indice.e.azDomanda.t": "Domanda in un questionario",
  "casa.indice.e.azDomanda.d": "Aggiungi o togli una domanda nel questionario del tuo team, con anteprima.",
  "casa.indice.e.azDomanda.k": "azione pronta questionario domanda aggiungere togliere parere team",
  "casa.indice.e.azCampo.t": "Campo obbligatorio da una fase",
  "casa.indice.e.azCampo.d": "Scegli processo, fase e campo: il campo deve essere compilato per entrare nella fase.",
  "casa.indice.e.azCampo.k": "azione pronta obbligatorio obbligatori campo compilare fase controllo",
  "casa.indice.e.azIndietro.t": "Passaggio per tornare indietro",
  "casa.indice.e.azIndietro.d": "Aggiungi un passaggio da una fase a una precedente e sposta le richieste ferme.",
  "casa.indice.e.azIndietro.k": "azione pronta tornare indietro riaprire riprendere passaggio fase richieste ferme",
  "casa.indice.e.azSla.t": "Giorni per correggere",
  "casa.indice.e.azSla.d":
    "Cambia i giorni per correggere le vulnerabilità di una gravità, con quante cambiano scadenza.",
  "casa.indice.e.azSla.k": "azione pronta sla scadenza giorni gravità vulnerabilità sicurezza",
  "casa.indice.e.azNorma.t": "Norma valida per un'applicazione",
  "casa.indice.e.azNorma.d":
    "Segna una norma come applicabile a un'applicazione, con l'approvazione di un secondo responsabile.",
  "casa.indice.e.azNorma.k": "azione pronta legale norma normativa applicabilità applicazione perimetro",
} satisfies Source;
