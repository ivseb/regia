// Monitoraggio per eccezione (ondata 5, C15): si guarda solo ciò che è fuori tolleranza.
import type { Source } from "../types";

export default {
  "monitoraggio.nav": "Monitoraggio",
  "monitoraggio.path": "Governo / Monitoraggio",
  "monitoraggio.title": "Monitoraggio",
  "monitoraggio.intro":
    "Solo ciò che è fuori tolleranza: gli indicatori in attenzione o in allarme e i progetti con un semaforo rosso. Ciò che va bene non compare.",
  "monitoraggio.indicatori": "Indicatori fuori soglia",
  "monitoraggio.indicatori.vuoto": "Nessun indicatore fuori soglia.",
  "monitoraggio.progetti": "Progetti fuori tolleranza",
  "monitoraggio.progetti.vuoto": "Nessun progetto fuori tolleranza.",
  "monitoraggio.progetti.di": {
    one: "Su {count} progetto attivo che vedi.",
    other: "Su {count} progetti attivi che vedi.",
  },
  "monitoraggio.budget": "Budget da guardare",
  "monitoraggio.budget.vuoto": "Nessun progetto con il budget in allarme.",
  "monitoraggio.ambito.schedule": "Tempi",
  "monitoraggio.ambito.budget": "Budget",
  "monitoraggio.ambito.scope": "Perimetro",
  "monitoraggio.ambito.quality": "Qualità",
  "monitoraggio.segnale.green": "Verde",
  "monitoraggio.segnale.amber": "Giallo",
  "monitoraggio.segnale.red": "Rosso",
  "monitoraggio.segnale.hidden": "Non visibile",
  "monitoraggio.qualita.critical_vulns": "Vulnerabilità critiche aperte",
  "monitoraggio.qualita.high_vulns": "Vulnerabilità alte aperte",
  "monitoraggio.qualita.blocking_defects": "Difetti bloccanti oltre la soglia",
  "monitoraggio.tuttoBene": "Tutto nella tolleranza: niente da guardare oggi.",
  "monitoraggio.fuoriSoglia": "Indicatori fuori soglia",
  "monitoraggio.fuoriSoglia.n": { one: "{count} fuori soglia", other: "{count} fuori soglia" },
  "monitoraggio.fuoriSoglia.nessuno": "Nessun indicatore fuori soglia",
  "monitoraggio.punto": "Monitoraggio: {name}",
  "monitoraggio.puntoNota": "Fuori tolleranza su: {ambiti}.",
} satisfies Source;
