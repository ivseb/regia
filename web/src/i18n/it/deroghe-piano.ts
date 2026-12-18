// Ondata 4 (C12): eccezione o piano di rimedio nella richiesta, e tappe, classe e rinnovi sulle schede del registro.
import type { Source } from "../types";

export default {
  "deroghe.piano.intro": {
    one: "Il piano di rimedio impegna a correggere {count} vulnerabilità entro la data obiettivo, a tappe: ogni tappa ha la sua data e, se passa senza essere fatta, Regia avvisa. Se sono di applicazioni diverse si apre un piano per applicazione. Lo decide chi è indicato nella politica di approvazione: chi lo chiede non lo approva.",
    other:
      "Il piano di rimedio impegna a correggere {count} vulnerabilità entro la data obiettivo, a tappe: ogni tappa ha la sua data e, se passa senza essere fatta, Regia avvisa. Se sono di applicazioni diverse si apre un piano per applicazione. Lo decide chi è indicato nella politica di approvazione: chi lo chiede non lo approva.",
  },
  "deroghe.piano.tipo": "Che cosa chiedi",
  "deroghe.piano.tipo.eccezione": "Eccezione",
  "deroghe.piano.tipo.eccezione.aiuto": "Si accetta il rischio fino alla scadenza, senza impegno a correggere.",
  "deroghe.piano.tipo.piano": "Piano di rimedio",
  "deroghe.piano.tipo.piano.aiuto":
    "Ci si impegna a correggere entro la data obiettivo, a tappe con una data ciascuna.",
  "deroghe.piano.obiettivo": "Data obiettivo",
  "deroghe.piano.tappe": "Tappe del piano",
  "deroghe.piano.tappa": "Tappa {n}",
  "deroghe.piano.azione": "Che cosa si fa",
  "deroghe.piano.entro": "Entro il",
  "deroghe.piano.aggiungi": "Aggiungi una tappa",
  "deroghe.piano.togli": "Togli",
  "deroghe.piano.serveTappa": "Un piano di rimedio ha almeno una tappa, con l'azione e la data.",
  "deroghe.piano.classe": "Classe: {name}",
  "deroghe.piano.rinnovi": "Rinnovi: {used} di {max}",
  "deroghe.piano.rinnoviSenzaMax": "Rinnovi: {used}",
  "deroghe.piano.rinnovoDi": "Rinnova {key}",
  "deroghe.piano.fatta": "Fatta",
  "deroghe.piano.segnaFatta": "Segna fatta",
  "deroghe.piano.inRitardo": "in ritardo",
  "deroghe.piano.rinnovaDaScadenze": "Rinnovi e revoche si fanno anche da Scadenze",
} satisfies Source;
