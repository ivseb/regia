// Riga del cruscotto: quanti indicatori sono fuori soglia, con il link al monitoraggio. Non compare se nessuno è configurato.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { indicatorsApi } from "../../api/indicatorsApi";
import { useT } from "../../i18n/react";

export function OutOfThreshold() {
  const t = useT();
  const q = useQuery({ queryKey: ["indicators-summary"], queryFn: indicatorsApi.summary, retry: false });
  if (!q.data || q.data.total === 0) return null;
  const n = q.data.off_threshold;
  return (
    <p className="m-0 text-[13px]" data-testid="riga-fuori-soglia">
      <span className="font-semibold">{t("monitoring.overThreshold")}: </span>
      {n === 0 ? t("monitoring.overThreshold.nessuno") : t("monitoring.overThreshold.n", { count: n })}
      {" · "}
      <Link to="/monitoring">{t("monitoring.nav")}</Link>
    </p>
  );
}
