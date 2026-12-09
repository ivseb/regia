import type { Translation } from "../types";
import type it from "../it/valutazioni-dossier";

export default {
  "valutazioni.dossier.fonte": "Data «{name}» from {source}",
  "valutazioni.dossier.fonteSenzaElemento": "Data «{name}»",
  "valutazioni.dossier.differenza": "The answer differs from the declared data.",
  "valutazioni.dossier.aggiorna": "Reload the data",
  "valutazioni.dossier.campo": "Dossier data",
  "valutazioni.dossier.nessuno": "No data",
  "valutazioni.dossier.campoAiuto": "The answer is prefilled from the data and, if the data is empty, fills it in.",
  "valutazioni.dossier.daRivedere": "To review",
  "valutazioni.dossier.daRivedereMotivo": "A data point used by the answers changed after the conclusion: {fields}.",
  "valutazioni.dossier.nota": "Why it is still valid",
  "valutazioni.dossier.conferma": "Still valid",
  "valutazioni.dossier.coda": "Assessments to review",
  "valutazioni.dossier.catalogo": "Catalog",
  "valutazioni.dossier.baseline": "Baseline",
  "valutazioni.dossier.voci": "Items",
  "valutazioni.dossier.proposteCatalogo": "Proposed catalog items",
} satisfies Translation<typeof it>;
