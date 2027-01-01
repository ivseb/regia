import type { Source } from "../types";

/** Quanto costa il piano di un progetto accanto ai soldi che ha, e ciò che legge chi sta per sbloccarli. */
export default {
  "planMoney.line": "Il piano costa {cost}, ne hai {approved}.",
  "planMoney.over": "Il piano costa {over} più del budget approvato",
  "planMoney.missing": {
    one: "Manca la stima di una parte: il costo vero può essere più alto.",
    other: "Mancano le stime di {count} parti: il costo vero può essere più alto.",
  },
  "planMoney.notStarted": "Il progetto non è ancora partito.",
  "planMoney.beyondUnlocked": "Spesi {spent}: più di quanto è stato sbloccato.",
} satisfies Source;
