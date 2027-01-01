// Conferme di un processo: che cosa succede agli elementi archiviandolo o pubblicando una versione nuova.
import type { Source } from "../types";

export default {
  "settings.processEffects.archive.question": "Archiviare il processo «{name}»?",
  "settings.processEffects.archive.unused":
    "I nuovi elementi di tipo «{type}» non lo usano già adesso: non cambia niente.",
  "settings.processEffects.archive.rest": "I nuovi elementi di tipo «{type}» seguiranno «{rest}».",
  "settings.processEffects.archive.someThenRest":
    "I nuovi elementi di tipo «{type}» seguiranno {some} se ne rispettano la condizione, altrimenti «{rest}».",
  "settings.processEffects.archive.someOnly":
    "I nuovi elementi di tipo «{type}» seguiranno {some} se ne rispettano la condizione. Quelli che non la rispettano non si potranno creare.",
  "settings.processEffects.archive.nobody":
    "Nessun altro processo vale per il tipo «{type}»: i nuovi elementi nasceranno senza fasi guidate e senza approvazioni.",
  "settings.processEffects.archive.started": {
    one: "L'elemento già nato con questo processo continua a seguirlo.",
    other: "I {count} elementi già nati con questo processo continuano a seguirlo.",
  },
  "settings.processEffects.publish.question": "Pubblicare la v{version}?",
  "settings.processEffects.publish.loading": "Cerco gli elementi già avviati…",
  "settings.processEffects.publish.replaces":
    "La {version} prende subito il posto della {current}: i nuovi elementi seguono questa.",
  "settings.processEffects.publish.first": "La {version} entra in vigore subito e vale per i nuovi elementi.",
  "settings.processEffects.publish.moves": {
    one: "1 elemento in «{phase}» passa dalla {from} alla {version}.",
    other: "{count} elementi in «{phase}» passano dalla {from} alla {version}.",
  },
  "settings.processEffects.publish.movesTo": {
    one: "1 elemento in «{phase}» passa dalla {from} alla {version}, in «{target}».",
    other: "{count} elementi in «{phase}» passano dalla {from} alla {version}, in «{target}».",
  },
  "settings.processEffects.publish.manual": {
    one: "1 elemento in «{phase}» ({from}) resta da spostare a mano: nella {version} quella fase non c'è.",
    other: "{count} elementi in «{phase}» ({from}) restano da spostare a mano: nella {version} quella fase non c'è.",
  },
  "settings.processEffects.publish.stay": {
    one: "1 altro elemento già avviato continua con la versione con cui è partito.",
    other: "{count} altri elementi già avviati continuano con la versione con cui sono partiti.",
  },
  "settings.processEffects.publish.choose": "Scegli una data, o che cosa fare fase per fase",
  "settings.processEffects.publish.unsaved": "Hai cambiato il testo: salva la bozza prima di pubblicare.",
} satisfies Source;
