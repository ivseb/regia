// Capacità dei ruoli sugli oggetti: che cosa può fare chi ha il ruolo e chi lo nomina (configurazione, Ruoli sugli oggetti).
import type { Source } from "../types";

export default {
  "roles.open": "Che cosa può fare",
  "roles.titolo": "che cosa può fare chi ha questo ruolo",
  "roles.aiuto.open": "Spiegazione: che cosa può fare un ruolo",
  "roles.aiuto.testo":
    "Spunta ciò che questo ruolo può fare sugli oggetti dove è assegnato. Il nome del ruolo non conta: contano le caselle. Le caselle di partenza fanno ciò che questi ruoli facevano da sempre.",
  "roles.cap.plans": "Può pianificare il progetto",
  "roles.cap.plans.aiuto": "Modifica il piano e decide su avanzamenti e consegne dei progetti dove ha il ruolo.",
  "roles.cap.plans_part": "Può pianificare la sua parte del progetto",
  "roles.cap.plans_part.aiuto":
    "Sul work package dove ha il ruolo aggiunge attività e milestone e scrive la stima di costo. Il resto del progetto resta a chi lo coordina.",
  "roles.cap.single": "Ne basta uno per oggetto",
  "roles.cap.single.aiuto":
    "Su ogni oggetto il ruolo ha un solo titolare: assegnarlo a un'altra persona sostituisce chi c'era, e serve dire perché.",
  "roles.cap.creates_project": "Può creare il progetto dalla richiesta",
  "roles.cap.creates_project.aiuto": "Quando la richiesta è approvata, può farne il progetto.",
  "roles.cap.manages_documents": "Può gestire il piano dei documenti",
  "roles.cap.manages_documents.aiuto": "Sceglie quali documenti servono al progetto e a che fase.",
  "roles.cap.edits_demand": "Può modificare i dati della richiesta",
  "roles.cap.edits_demand.aiuto":
    "Cambia titolo, stime e altri dati della richiesta anche senza il permesso di modifica.",
  "roles.cap.verifies_estimate": "Può verificare la stima",
  "roles.cap.verifies_estimate.aiuto": "Legge la stima scritta da chi chiede e la conferma. Se poi cambia, la rilegge.",
  "roles.nomina.titolo": "chi lo nomina",
  "roles.nomina.aiuto":
    "Se scegli qualcuno, solo loro possono assegnare questo ruolo su un oggetto; l'amministratore può sempre. Se non scegli nessuno, vale la regola di sempre.",
  "roles.nomina.ruoli": "Chi ha uno di questi ruoli sull'oggetto",
  "roles.nomina.organi": "Chi fa parte di un organo di questo tipo",
  "roles.nomina.team": "Il responsabile del team",
  "roles.nomina.organo": "Organo: {kind}",
  "roles.nomina.fase": "In quale fase si nomina",
  "roles.nomina.fase.aiuto": "Per ora è solo un promemoria che resta scritto accanto al ruolo.",
  "roles.nomina.fase.segnaposto": "Per esempio: Pianificazione",
  "roles.salva": "Salva",
  "roles.salvato": "Salvato",
} satisfies Source;
