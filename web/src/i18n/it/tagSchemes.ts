// Testi dei gruppi di chiavi «tagSchemes.title.», «tagSchemes.intro.», «tagSchemes.question.», «tagSchemes.scheme.», «tagSchemes.all.», «tagSchemes.save.», «tagSchemes.note.», «tagSchemes.saved.» e altre.
import type { Source } from "../types";

export default {
  "tagSchemes.title": "Quale tag è il rilascio?",
  "tagSchemes.intro":
    "Questi repository pubblicano più tag per ogni versione, per esempio quello del chart e quello dell'applicazione. Se valgono tutti come rilascio, le metriche DORA li contano due volte.",
  "tagSchemes.question": "{repo}: quale schema di tag è il rilascio vero?",
  "tagSchemes.scheme": {
    one: "{count} tag recente: {examples}",
    other: "{count} tag recenti, per esempio {examples}",
  },
  "tagSchemes.all": "Tutti: ogni tag è un rilascio",
  "tagSchemes.save": "Salva",
  "tagSchemes.note":
    "La scelta va nel profilo della pipeline dell'integrazione (tag_filter del repository) e si cambia da lì.",
  "tagSchemes.saved": "Salvato nel profilo «{profile}», versione {version}.",
  "tagSchemes.savedNew": "Creato il profilo «{profile}» e collegato all'integrazione.",
  "tagSchemes.pruned": {
    one: "Tolto {count} rilascio già letto dell'altro schema.",
    other: "Tolti {count} rilasci già letti degli altri schemi.",
  },
} satisfies Source;
