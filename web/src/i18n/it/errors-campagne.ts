// Errori di Renovate governato e delle campagne (internal/modules/devsecops/renovate.go, campaigns.go;
// internal/api/devsecops_campaign.go, connectors/github/renovate.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.renovate_classes": "Indica giorni di stabilità e unione da sé per ogni criticità.",
  "errors.validation.devsecops.renovate_days": "I giorni di stabilità vanno da 0 a {max}.",
  "errors.validation.devsecops.renovate_automerge_critical": "Sulle applicazioni critiche nessun aggiornamento si unisce da sé.",
  "errors.validation.devsecops.renovate_timezone": "Fuso orario non valido (per esempio Europe/Rome).",
  "errors.validation.devsecops.renovate_config_too_big": "Il file di configurazione di Renovate è troppo grande.",
  "errors.validation.devsecops.updates_too_many": "Al massimo {max} aggiornamenti per invio.",
  "errors.validation.devsecops.update_ref": "Aggiornamento {item}: serve il riferimento (il ramo o il numero della pull request).",
  "errors.validation.devsecops.update_impact": "Aggiornamento {item}: i numeri dell'impatto devono stare tra 0 e {max}.",
  "errors.validation.devsecops.update_state": "Aggiornamento {item}: lo stato «{state}» non è valido (open o pending_approval).",
  "errors.validation.devsecops.recipe_strategy": "Strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.recipe_parent": "Per una dipendenza indiretta indica il padre che la include.",
  "errors.validation.devsecops.campaign_subject": "Indica la CVE o il pacchetto vulnerabile.",
  "errors.validation.devsecops.campaign_due": "La scadenza va da oggi a un anno.",
  "errors.validation.devsecops.campaign_no_targets": "Nessun servizio ha questa vulnerabilità da correggere: non c'è niente da coordinare.",
  "errors.validation.devsecops.campaign_upstream": "Il servizio a monte non esiste.",
  "errors.validation.devsecops.campaign_closed": "La campagna è già chiusa.",
  "errors.validation.devsecops.campaign_close_note": { one: "{count} bersaglio non è ancora chiuso: spiega perché chiudi lo stesso.", other: "{count} bersagli non sono ancora chiusi: spiega perché chiudi lo stesso." },
  "errors.renovate.no_connector": "Nessun connettore sa leggere o scrivere questo repository: copia il file e apri la pull request a mano.",
  "errors.renovate.aligned": "Il repository ha già questa configurazione: non c'è niente da proporre.",
  "errors.renovate.no_write": "Il connettore non ha il permesso di scrivere sul repository: copia il file e apri la pull request a mano.",
  "errors.renovate.github": "GitHub non ha accettato la richiesta.",
} satisfies Source;
