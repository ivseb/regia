import type { Translation } from "../types";
import type it from "../it/accordatura3-c";

export default {
  "accordatura3.c.row.mandatoryDown":
    "A regulatory obligation stays above non-mandatory requests: it cannot go below one.",
  "accordatura3.c.row.plainUp":
    "Non-mandatory requests stay below regulatory obligations: this one cannot go above one.",
  "accordatura3.c.row.plainDown": "This one is already at the bottom of the ranking.",
  "accordatura3.c.row.firstUp": "This one is already at the top of the ranking.",
  "accordatura3.c.link.noNodes":
    "This fiscal year has no node to draw from: the budget is created without one, or create the node first in «Budget by area».",
} satisfies Translation<typeof it>;
