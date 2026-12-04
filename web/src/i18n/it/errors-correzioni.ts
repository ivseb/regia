// Errori delle correzioni giudicate (internal/modules/devsecops/fixes.go, fixview.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.fix_matrix": "La tabella va compilata tutta: verde, giallo o rosso per ogni strada e criticità.",
  "errors.validation.devsecops.fix_too_many": "Al massimo {max} librerie per tentativo di correzione.",
  "errors.validation.devsecops.fix_strategy": "Libreria {item}: strada non valida (lockfile, direct, parent, major, override, base_image, os_packages, remove).",
  "errors.validation.devsecops.fix_not_pending": "Questa correzione non aspetta una firma.",
  "errors.validation.devsecops.fix_cannot_decide": "Non puoi firmare questa correzione.",
  "errors.validation.devsecops.fix_red_security": "Una correzione rossa la firma chi fa sicurezza.",
  "errors.validation.devsecops.fix_same_person": "Hai già firmato: serve la firma di un'altra persona.",
  "errors.validation.devsecops.fix_not_withdrawable": "La correzione è già chiusa: non si può ritirare.",
} satisfies Source;
