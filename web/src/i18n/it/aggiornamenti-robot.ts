// Aggiornamenti delle dipendenze letti dai connettori: le pull request aperte dai robot
// (internal/modules/devsecops/connectors/github/updates.go; pagina Gitea).
import type { Source } from "../types";

export default {
  "aggiornamenti.robot.authors": "Autori degli aggiornamenti",
  "aggiornamenti.robot.authorsPh": "renovate",
  "aggiornamenti.robot.authorsHelp":
    "Le pull request aperte da renovate[bot] e dependabot[bot] si leggono sempre come aggiornamenti delle dipendenze, senza job nel CI. Qui aggiungi altri autori, uno per riga o separati da virgole: per esempio l'utente con cui gira il Renovate self-hosted.",
} satisfies Source;
