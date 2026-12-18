// Configurazione → Applicazioni: i nomi della criticità scelti dall'azienda (pages/CriticalityConfig.tsx).
import type { Source } from "../types";

export default {
  "configurazione.criticita.path": "configurazione / applicazioni",
  "configurazione.criticita.title": "Applicazioni: nomi della criticità",
  "configurazione.criticita.intro":
    "Le applicazioni hanno quattro livelli di criticità. Qui scegli come li chiama la tua azienda (per esempio «Tier 1», «Tier 2»): i nuovi nomi compaiono ovunque al posto di quelli di sistema.",
  "configurazione.criticita.forbidden": "Per cambiare i nomi serve poter gestire il catalogo di architettura.",
  "configurazione.criticita.names": "Nomi",
  "configurazione.criticita.systemValue": "Livello di sistema",
  "configurazione.criticita.nameFor": "Nome dell'azienda per {name}",
  "configurazione.criticita.hint":
    "Lascia vuoto per tenere il nome di sistema. I tempi di correzione delle vulnerabilità e le regole continuano a usare i livelli di sistema: cambia solo il nome che si legge.",
  "configurazione.criticita.saved": "Nomi salvati.",
} satisfies Source;
