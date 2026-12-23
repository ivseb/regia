// Una riga nelle «Mie applicazioni»: quante non mandano tutto. Se va tutto bene non c'è.
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { connectionsApi } from "../../api/connectionsApi";
import { useT } from "../../i18n/react";

export function MyConnections() {
  const t = useT();
  const q = useQuery({ queryKey: ["connections"], queryFn: connectionsApi.health, retry: false });
  const count = (q.data?.applications ?? []).filter(
    (a) => a.mine && a.state !== "all" && a.state !== "supplier",
  ).length;
  if (count === 0) return null;
  return (
    <p className="m-0" data-testid="miei-collegamenti">
      {t("posture.m.links", { count })}{" "}
      <Link to="/settings/links" search={{ mine: true }} className="text-accent underline">
        {t("posture.m.linksGo")}
      </Link>
    </p>
  );
}
