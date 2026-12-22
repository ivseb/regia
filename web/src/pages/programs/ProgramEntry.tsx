import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { programsApi } from "../../api/programsApi";
import { useT } from "../../i18n/react";
export function ProgramEntry() {
  const t = useT();
  const { data } = useQuery({ queryKey: ["programs"], queryFn: programsApi.overview });
  return data?.programs.length || data?.conditions.length || data?.shared ? (
    <Link className="btn min-h-11" to="/portal/programs">
      {t("programs.shared")}
    </Link>
  ) : null;
}
