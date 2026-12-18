// Testi dei gruppi di chiavi «config.demandProjectModel.».
import type { Source } from "../types";

export default {
  "config.demandProjectModel.demand_progetto.nome": "Dal demand al progetto",
  "config.demandProjectModel.demand_progetto.testo":
    "La richiesta passa da candidata a «In portafoglio» dopo la verifica del budget; da lì nasce il progetto, che parte dal disegno e si avvia solo dentro il budget approvato.",
  "config.demandProjectModel.demand_progetto.cambia":
    "Pubblica nuove versioni dei processi della richiesta e del progetto, aggiunge il PMO di progetto e il PM d'area, i campi «cosa si chiede», il modello e la riga del documento dei requisiti di business. Le valutazioni tecniche passano al progetto e ai work package. Le richieste e i progetti già avviati restano sul loro percorso.",
  "config.demandProjectModel.demand_progetto.somma":
    "Si applica una volta sola, anche dopo gli altri modelli: include la parte di «Demand snello» sulle valutazioni.",
} satisfies Source;
