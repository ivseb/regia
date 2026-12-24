// I tipi di problema (librerie, immagini, segreti, codice, configurazioni, licenze) e il loro dettaglio:
// pages/vulnerabilities/FindingKind.tsx e pages/devsecops/Interventions.tsx.
import type { Source } from "../types";

export default {
  "vulnerabilities.kind.label": "Tipo",
  "vulnerabilities.kind.all": "Tutti i tipi",
  "vulnerabilities.kind.library": "Librerie",
  "vulnerabilities.kind.image": "Immagini",
  "vulnerabilities.kind.secret": "Segreti nel codice",
  "vulnerabilities.kind.code": "Errori nel codice",
  "vulnerabilities.kind.config": "Configurazioni",
  "vulnerabilities.kind.license": "Licenze",
  "vulnerabilities.kind.manual": "Segnalati a mano",
  "vulnerabilities.validity.valid": "Funziona ancora",
  "vulnerabilities.validity.valid.do":
    "Revocalo da chi l'ha rilasciato e creane uno nuovo, poi toglilo dal codice. Cancellarlo dal file non basta: resta nella storia.",
  "vulnerabilities.validity.invalid": "Non funziona più",
  "vulnerabilities.validity.invalid.do": "Toglilo dal codice: non serve revocarlo.",
  "vulnerabilities.validity.unknown": "Non si sa se funziona ancora",
  "vulnerabilities.validity.unknown.do": "Chiedi a chi lo usa se è vero. Se lo è, revocalo; poi toglilo dal codice.",
  "vulnerabilities.kind.must_revoke": "Finché funziona non si può accettare come rischio: lo dicono le vostre regole.",
  "vulnerabilities.kind.test": "In un file di prova: di solito è finto",
  "vulnerabilities.kind.test.do":
    "Guarda se qualcuno è vero. Per quelli finti scegli «Falso positivo»: dopo non tornano più.",
  "vulnerabilities.kind.test.title": {
    one: "Un segreto in un file di prova",
    other: "{count} segreti in file di prova",
  },
  "vulnerabilities.kind.places": { one: "In un punto", other: "In {count} punti" },
  "vulnerabilities.kind.places.more": { one: "e un altro punto", other: "e altri {count} punti" },
  "vulnerabilities.kind.open": "Apri nell'elenco",
  "vulnerabilities.kind.open.test": "Di' quali sono finti",
  "vulnerabilities.kind.where": "Dove",
  "vulnerabilities.kind.expected": "Che cosa serve",
  "vulnerabilities.kind.actual": "Che cosa c'è",
  "vulnerabilities.kind.platform": "Riguarda",
  "vulnerabilities.kind.base_image": "Arriva con l'immagine di base",
  "vulnerabilities.kind.base_image.update": "Aggiornare l'immagine di base {image}",
  "vulnerabilities.kind.base_image.files": "Usata in {files}",
  "vulnerabilities.kind.base_image.fixes": {
    zero: "Nessuno di questi problemi ha ancora una correzione: conviene cambiare immagine",
    one: "Una versione più nuova ne corregge uno",
    other: "Una versione più nuova ne corregge {count}",
  },
  "vulnerabilities.kind.base_image.only":
    "Il pacchetto non è nel vostro codice: si corregge passando a una versione più nuova dell'immagine.",
  "vulnerabilities.kind.tool.not_exploitable": "Lo strumento lo dà per non sfruttabile: va confermato qui",
  "vulnerabilities.kind.tool.proposed_not_exploitable": "Qualcuno ha proposto di darlo per non sfruttabile",
  "vulnerabilities.kind.tool.confirmed": "Confermato da chi usa lo strumento",
  "vulnerabilities.kind.tool.urgent": "Segnato come urgente da chi usa lo strumento",
} satisfies Source;
