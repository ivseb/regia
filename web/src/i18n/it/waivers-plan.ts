// Eccezione o piano di rimedio nella richiesta, e tappe, classe e rinnovi sulle schede del registro.
import type { Source } from "../types";

export default {
  "waivers.piano.intro": {
    one: "Il piano di rimedio impegna a correggere {count} vulnerabilità entro la data obiettivo, a tappe: ogni tappa ha la sua data e, se passa senza essere fatta, Regia avvisa. Se sono di applicazioni diverse si apre un piano per applicazione. Lo decide chi è indicato nella politica di approvazione: chi lo chiede non lo approva.",
    other:
      "Il piano di rimedio impegna a correggere {count} vulnerabilità entro la data obiettivo, a tappe: ogni tappa ha la sua data e, se passa senza essere fatta, Regia avvisa. Se sono di applicazioni diverse si apre un piano per applicazione. Lo decide chi è indicato nella politica di approvazione: chi lo chiede non lo approva.",
  },
  "waivers.piano.tipo": "Che cosa chiedi",
  "waivers.piano.tipo.eccezione": "Eccezione",
  "waivers.piano.tipo.eccezione.aiuto": "Si accetta il rischio fino alla scadenza, senza impegno a correggere.",
  "waivers.piano.tipo.piano": "Piano di rimedio",
  "waivers.piano.tipo.piano.aiuto":
    "Ci si impegna a correggere entro la data obiettivo, a tappe con una data ciascuna.",
  "waivers.piano.obiettivo": "Data obiettivo",
  "waivers.piano.tappe": "Tappe del piano",
  "waivers.piano.tappa": "Tappa {n}",
  "waivers.piano.azione": "Che cosa si fa",
  "waivers.piano.entro": "Entro il",
  "waivers.piano.aggiungi": "Aggiungi una tappa",
  "waivers.piano.togli": "Togli",
  "waivers.piano.serveTappa": "Un piano di rimedio ha almeno una tappa, con l'azione e la data.",
  "waivers.piano.classe": "Classe: {name}",
  "waivers.piano.rinnovi": "Rinnovi: {used} di {max}",
  "waivers.piano.rinnoviSenzaMax": "Rinnovi: {used}",
  "waivers.piano.rinnovoDi": "Rinnova {key}",
  "waivers.piano.fatta": "Fatta",
  "waivers.piano.segnaFatta": "Segna fatta",
  "waivers.piano.inRitardo": "in ritardo",
  "waivers.piano.rinnovaDaScadenze": "Rinnovi e revoche si fanno anche da Scadenze",
} satisfies Source;
