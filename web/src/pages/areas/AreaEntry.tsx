import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { areasApi } from "../../workAreasApi";
import { useT } from "../../i18n/react";
export function AreaEntry() {
  const t = useT();
  const { data } = useQuery({ queryKey: ["areas"], queryFn: areasApi.overview });
  return data?.areas.length || data?.conditions.length || data?.shared ? (
    <Link className="btn min-h-11" to="/portal/areas">
      {t("areas.shared")}
    </Link>
  ) : null;
}
