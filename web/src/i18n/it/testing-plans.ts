// Testi dei gruppi di chiavi «testing.plans.».
import type { Source } from "../types";

export default {
  // 5-6. Test: ruoli che servono e piano fatto di cartelle
  "testing.plans.piano.cartelle":
    "Non c'è un «Nuovo piano»: il piano sono le cartelle. Crea una cartella per ogni piano (per esempio una per rilascio o per applicazione) e mettici i casi.",
  "testing.plans.piano.soloLettura":
    "Qui puoi solo consultare: per creare casi e cartelle serve il ruolo «Responsabile dei test»; per eseguire i test, nei Cicli, il ruolo «Tester».",
  "testing.plans.piano.soloScrittura":
    "Per creare casi e cartelle serve il ruolo «Responsabile dei test». I test si eseguono nei Cicli.",
  "testing.plans.cicli.soloLettura":
    "Qui puoi solo consultare: per eseguire i test serve il ruolo «Tester», per creare un ciclo il ruolo «Responsabile dei test».",
  "testing.plans.cicli.soloNuovo": "Per creare un ciclo serve il ruolo «Responsabile dei test».",
  "testing.plans.concede": "I ruoli li concede {nomi}.",
} satisfies Source;
