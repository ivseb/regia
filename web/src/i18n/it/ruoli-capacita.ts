// Capacità dei ruoli sugli oggetti: che cosa può fare chi ha il ruolo e chi lo nomina (configurazione, Ruoli sugli oggetti).
import type { Source } from "../types";

export default {
  "ruoli.apri": "Che cosa può fare",
  "ruoli.titolo": "che cosa può fare chi ha questo ruolo",
  "ruoli.aiuto.apri": "Spiegazione: che cosa può fare un ruolo",
  "ruoli.aiuto.testo":
    "Spunta ciò che questo ruolo può fare sugli oggetti dove è assegnato. Il nome del ruolo non conta: contano le caselle. Le caselle di partenza fanno ciò che questi ruoli facevano da sempre.",
  "ruoli.cap.plans": "Può pianificare il progetto",
  "ruoli.cap.plans.aiuto": "Modifica il piano e decide su avanzamenti e consegne dei progetti dove ha il ruolo.",
  "ruoli.cap.plans_part": "Può pianificare la sua parte del progetto",
  "ruoli.cap.plans_part.aiuto":
    "Sul work package dove ha il ruolo aggiunge attività e milestone e scrive la stima di costo. Il resto del progetto resta a chi lo coordina.",
  "ruoli.cap.single": "Ne basta uno per oggetto",
  "ruoli.cap.single.aiuto":
    "Su ogni oggetto il ruolo ha un solo titolare: assegnarlo a un'altra persona sostituisce chi c'era, e serve dire perché.",
  "ruoli.cap.creates_project": "Può creare il progetto dalla richiesta",
  "ruoli.cap.creates_project.aiuto": "Quando la richiesta è approvata, può farne il progetto.",
  "ruoli.cap.manages_documents": "Può gestire il piano dei documenti",
  "ruoli.cap.manages_documents.aiuto": "Sceglie quali documenti servono al progetto e a che fase.",
  "ruoli.cap.edits_demand": "Può modificare i dati della richiesta",
  "ruoli.cap.edits_demand.aiuto":
    "Cambia titolo, stime e altri dati della richiesta anche senza il permesso di modifica.",
  "ruoli.nomina.titolo": "chi lo nomina",
  "ruoli.nomina.aiuto":
    "Se scegli qualcuno, solo loro possono assegnare questo ruolo su un oggetto; l'amministratore può sempre. Se non scegli nessuno, vale la regola di sempre.",
  "ruoli.nomina.ruoli": "Chi ha uno di questi ruoli sull'oggetto",
  "ruoli.nomina.organi": "Chi fa parte di un organo di questo tipo",
  "ruoli.nomina.team": "Il responsabile del team",
  "ruoli.nomina.organo": "Organo: {kind}",
  "ruoli.nomina.fase": "In quale fase si nomina",
  "ruoli.nomina.fase.aiuto": "Per ora è solo un promemoria che resta scritto accanto al ruolo.",
  "ruoli.nomina.fase.segnaposto": "Per esempio: Pianificazione",
  "ruoli.salva": "Salva",
  "ruoli.salvato": "Salvato",
} satisfies Source;
