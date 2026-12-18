// Lavoro: richieste, dettaglio, board, backlog, sprint, tempo, graduatoria, portafoglio, portale.
// Le chiavi iniziano con «work.»: vedi web/src/i18n/GLOSSARIO.md e docs/development/texts-and-languages.md.
// Diviso in gruppi di pagine (it/work/*.ts) per lavorare in parallelo; stesso schema in en/.
import type { Source } from "../types";
import areas from "./work/areas.gen.ts";

export default areas satisfies Source;
