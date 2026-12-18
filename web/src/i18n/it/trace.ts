import type { Source } from "../types";

export default {
  "trace.title": "Riconcilia impatti e lavoro",
  "trace.help":
    "Ogni pacchetto concorre una sola volta ai totali. Le stime degli impatti restano nella richiesta. I collegamenti aggiuntivi descrivono quali interventi coprono ciascun impatto.",
  "trace.origin": "Origine",
  "trace.hypothesis": "Fuori piano o da verificare",
  "trace.work": "{n} pacchetti · {d} giorni stimati · {h} ore registrate",
  "trace.money": "Stima dei pacchetti {estimate} · spesa registrata {actual}",
  "trace.missing": "Stime da completare su {n} pacchetti",
  "trace.empty": "Nessun impatto visibile sulle richieste collegate.",
  "trace.assign": "Associa un pacchetto",
  "trace.choose": "Scegli un pacchetto",
  "trace.remove": "Scollega {key}",
  "trace.none": "Nessun pacchetto collegato",
} satisfies Source;
