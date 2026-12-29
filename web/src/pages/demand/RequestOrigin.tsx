import { Link } from "@tanstack/react-router";
import type { ElementDetail } from "../../api";
import { useT } from "../../i18n/react";
import { useRequestSummary } from "./requestPage";

/** Accanto alla chiave: la Discovery da cui la richiesta è nata, per chi la può aprire. */
export function RequestOrigin({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const origin = useRequestSummary(detail).data?.origin;
  if (!origin) return null;
  return (
    <span data-testid="nata-da">
      {" · "}
      <Link to="/discovery" search={{ id: origin.id }} className="text-accent">
        {t("requestPage.from", { title: origin.title })}
      </Link>
    </span>
  );
}
