import type { Translation } from "../types";
import type it from "../it/lavoro-requisiti";

export default {
  "lavoro.requisitiQ.proposti.titolo": "Requirements proposed by the answers",
  "lavoro.requisitiQ.proposti.guida":
    "They become real requirements when the assessment is closed with a favorable outcome or with directives; the assessing team verifies them.",
  "lavoro.requisitiQ.proposti.nessuno": "None for now: they depend on the answers.",
  "lavoro.requisitiQ.proposti.manuale": "Manual verification with a signature",
  "lavoro.requisitiQ.proposti.daEvidenza": "Verification from evidence ({check})",
} satisfies Translation<typeof it>;
