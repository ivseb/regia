import type { Translation } from "../types";
import type it from "../it/configurazione-registro-indicatori";

export default {
  "configurazione.audit.action.report.indicator.create": "Indicator created",
  "configurazione.audit.action.report.indicator.update": "Indicator changed",
  "configurazione.audit.action.report.indicator.delete": "Indicator deleted",
  "configurazione.audit.action.report.indicator.starter": "Starter pack of indicators added",
  "configurazione.audit.action.report.indicator.compute": "Indicator recalculated",
  "configurazione.audit.action.report.indicator.quality": "Quality traffic-light threshold changed",
} satisfies Translation<typeof it>;
