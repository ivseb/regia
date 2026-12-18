// Monitoraggio per eccezione: si guarda solo ciò che è fuori tolleranza.
import type { Source } from "../types";

export default {
  "monitoring.nav": "Monitoraggio",
  "monitoring.path": "Governo / Monitoraggio",
  "monitoring.title": "Monitoraggio",
  "monitoring.intro":
    "Solo ciò che è fuori tolleranza: gli indicatori in attenzione o in allarme e i progetti con un semaforo rosso. Ciò che va bene non compare.",
  "monitoring.indicatori": "Indicatori fuori soglia",
  "monitoring.indicatori.vuoto": "Nessun indicatore fuori soglia.",
  "monitoring.progetti": "Progetti fuori tolleranza",
  "monitoring.progetti.vuoto": "Nessun progetto fuori tolleranza.",
  "monitoring.progetti.di": {
    one: "Su {count} progetto attivo che vedi.",
    other: "Su {count} progetti attivi che vedi.",
  },
  "monitoring.budget": "Budget da guardare",
  "monitoring.budget.vuoto": "Nessun progetto con il budget in allarme.",
  "monitoring.ambito.schedule": "Tempi",
  "monitoring.ambito.budget": "Budget",
  "monitoring.ambito.scope": "Perimetro",
  "monitoring.ambito.quality": "Qualità",
  "monitoring.segnale.green": "Verde",
  "monitoring.segnale.amber": "Giallo",
  "monitoring.segnale.red": "Rosso",
  "monitoring.segnale.hidden": "Non visibile",
  "monitoring.qualita.critical_vulns": "Vulnerabilità critiche aperte",
  "monitoring.qualita.high_vulns": "Vulnerabilità alte aperte",
  "monitoring.qualita.blocking_defects": "Difetti bloccanti oltre la soglia",
  "monitoring.allGood": "Tutto nella tolleranza: niente da guardare oggi.",
  "monitoring.overThreshold": "Indicatori fuori soglia",
  "monitoring.overThreshold.n": { one: "{count} fuori soglia", other: "{count} fuori soglia" },
  "monitoring.overThreshold.nessuno": "Nessun indicatore fuori soglia",
  "monitoring.punto": "Monitoraggio: {name}",
  "monitoring.notePoint": "Fuori tolleranza su: {ambiti}.",
} satisfies Source;
