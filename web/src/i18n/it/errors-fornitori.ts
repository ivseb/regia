// Errori dei fornitori delegati e del loro perimetro (internal/api/fornitori.go, migrazione 0231).
import type { Source } from "../types";

export default {
  "errors.perimeter.outside": "Questa pagina non è disponibile per le persone dei fornitori.",
  "errors.perimeter.not_supplier": "Il portale è per le persone dei fornitori.",
  "errors.validation.supplier_exists": "Esiste già un fornitore con questo nome.",
  "errors.validation.supplier_archived": "Il fornitore è archiviato: riattivalo prima.",
  "errors.validation.supplier_application": "Scegli un'applicazione del catalogo.",
  "errors.validation.supplier_ends_on": "Serve la data di fine dell'affidamento.",
  "errors.validation.supplier_period": "La fine va dopo l'inizio, al massimo un anno dopo.",
  "errors.validation.supplier_assigned": "L'applicazione è già affidata a questo fornitore: revoca l'affidamento in corso per cambiarne le date.",
  "errors.validation.supplier_action": "Azione non disponibile per i fornitori.",
  "errors.validation.supplier_no_roles": "Una persona del fornitore non riceve ruoli né gruppi: vede solo le applicazioni affidate al suo fornitore.",
} satisfies Source;
