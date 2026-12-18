// Letture per modulo: note e avvisi quando un registro si vede in parte o non si apre.
import type { Source } from "../types";

export default {
  "reads.risks.partial":
    "Vedi solo i rischi che ti riguardano: quelli di cui sei titolare, che hai segnalato o che sono collegati ai progetti di cui sei project manager. Il registro completo lo legge chi ha il permesso «Vedere i rischi».",
  "reads.incidents.partial":
    "Vedi solo gli incidenti che segui o che hai segnalato. L'elenco completo lo legge chi ha il permesso «Vedere gli incidenti».",
  "reads.vulns.partial":
    "Vedi solo le vulnerabilità assegnate a te e quelle dei team di cui sei referente. L'elenco completo lo legge chi ha il permesso «Vedere le vulnerabilità».",
  "reads.vulns.tab.followed": "Quelle che segui",
  "reads.vulns.tab.teamExceptions": "Eccezioni e piani del tuo team",
  "reads.vulns.exceptions.team":
    "Qui trovi le eccezioni e i piani di rimedio che riguardano i team di cui sei referente: che cosa si è accettato, perché e fino a quando.",
  "reads.tab.denied": "Questa sezione si apre con il permesso «{perm}». Chiedilo a chi amministra l'organizzazione.",
  "reads.perm.risk": "Vedere i rischi",
  "reads.perm.incident": "Vedere gli incidenti",
  "reads.perm.provider": "Vedere fornitori e contratti",
  "reads.perm.vuln": "Vedere le vulnerabilità",
  "reads.link.noAccess": "senza accesso al dettaglio",
  "reads.link.noAccessAria": "{key}: lo vedi in breve, non hai il permesso di aprirlo",
  "reads.role.kept.title": "Questo ruolo ha tenuto quattro letture",
  "reads.role.kept.body":
    "Rischi, incidenti, fornitori con i contratti e vulnerabilità ora hanno un permesso di lettura ciascuno. Ai ruoli creati dalla tua organizzazione li abbiamo lasciati tutti e quattro, per non togliere nulla: controlla se a questo ruolo servono davvero e togli gli altri.",
  "reads.role.kept.seen": "Ho visto",
  "reads.role.kept.badge": "da rivedere",
  "reads.role.kept.summary": {
    one: "Un ruolo della tua organizzazione ha tenuto le letture di rischi, incidenti, fornitori e vulnerabilità. Aprilo e controlla se gli servono:",
    other:
      "{count} ruoli della tua organizzazione hanno tenuto le letture di rischi, incidenti, fornitori e vulnerabilità. Aprili e controlla se gli servono:",
  },
} satisfies Source;
