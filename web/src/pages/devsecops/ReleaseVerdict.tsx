// La prima riga di un rilascio: si può installare o no, e perché. Il dettaglio sta nei riquadri che seguono.
import { environmentName } from "../../components/environments";
import { date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { verdictOf, type Verdict } from "../../lib/releaseVerdict";
import type { ReleaseDetail } from "../../api/releasesApi";
import type { GateCoverage } from "./releaseGateChecks";
import { few } from "./releaseWords";

const TONE: Record<Verdict["tone"], string> = {
  ok: "border-ok",
  flag: "border-flag",
  danger: "border-danger",
  plain: "border-rule",
};

export function ReleaseVerdict({ d, coverage }: { d: ReleaseDetail; coverage: GateCoverage }) {
  const t = useT();
  const v = verdictOf(d, coverage);
  if (!v) return null;
  const env = environmentName(v.environment || (v.place.is === "planned" ? v.place.environment : ""));
  const rules = v.rules.join(", ");
  const place = () => {
    switch (v.place.is) {
      case "running":
        return t("releases.verdict.running", {
          env: few(v.place.environments.map((e) => environmentName(e))),
          date: date(v.place.since),
        });
      case "replaced":
        return t("releases.verdict.replaced", { env: environmentName(v.place.environment), version: v.place.version });
      case "waiting":
        return t("releases.verdict.waiting");
      default:
        return v.answer ? "" : t("releases.verdict.planned", { env: environmentName(v.place.environment) });
    }
  };
  const words = [place(), v.answer && t(`releases.verdict.gate.${v.answer}`, { env, rules })].filter(Boolean);
  return (
    <p
      role="status"
      className={`m-0 border-l-4 pl-3 text-[16px] leading-snug font-semibold ${TONE[v.tone]}`}
      data-testid="verdetto-rilascio"
      data-answer={v.answer ?? "none"}
    >
      {words.join(" ")}
    </p>
  );
}
