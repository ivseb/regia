// Configurazione → Applicazioni: i nomi della criticità scelti dall'azienda (pages/configuration/CriticalityConfig.tsx).
import type { Source } from "../types";

export default {
  "settings.criticita.path": "configurazione / applicazioni",
  "settings.criticita.title": "Applicazioni: nomi della criticità",
  "settings.criticita.intro":
    "Le applicazioni hanno quattro livelli di criticità. Qui scegli come li chiama la tua azienda (per esempio «Tier 1», «Tier 2»): i nuovi nomi compaiono ovunque al posto di quelli di sistema.",
  "settings.criticita.forbidden": "Per cambiare i nomi serve poter gestire il catalogo di architettura.",
  "settings.criticita.names": "Nomi",
  "settings.criticita.systemValue": "Livello di sistema",
  "settings.criticita.nameFor": "Nome dell'azienda per {name}",
  "settings.criticita.hint":
    "Lascia vuoto per tenere il nome di sistema. I tempi di correzione delle vulnerabilità e le regole continuano a usare i livelli di sistema: cambia solo il nome che si legge.",
  "settings.criticita.saved": "Nomi salvati.",
} satisfies Source;
