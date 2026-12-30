// Nessuna applicazione da mostrare: o non ce n'è nessuna in tutto, o chi guarda vede solo quelle dei suoi team e non è
// referente di nessuno. Nel secondo caso si dice chi può indicarlo.
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { connectionsApi } from "../../api/connectionsApi";
import { Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { namesContacts } from "../../lib/firstApplication";
import { reads } from "../../lib/reads";
import { useMe } from "../../shell";
import { FirstApplication } from "../ea/FirstApplication";

/** Vero quando in tutta l'organizzazione non c'è nessuna applicazione: si chiede solo se i filtri non ne trovano. */
export function useNoApplications(noneFound: boolean) {
  const all = useQuery({
    queryKey: ["connections"],
    queryFn: connectionsApi.health,
    retry: false,
    enabled: noneFound,
  });
  return noneFound && all.data?.applications.length === 0;
}

/** mine: la pagina mostra a tutti solo le proprie, anche a chi leggerebbe quelle di tutti. */
export function EmptyFleet({ why, mine }: { why: string; mine?: boolean }) {
  const t = useT();
  const me = useMe().data;
  const everyone = !mine && reads(me?.active_tenant?.permissions ?? [], "vuln.read");
  const all = useQuery({
    queryKey: ["connections"],
    queryFn: connectionsApi.health,
    retry: false,
    enabled: !!me && !everyone,
  });
  if (everyone || all.data?.applications.length === 0) return <FirstApplication why={why} />;
  if (all.isPending || !me) return <Loading />;
  const names = namesContacts(me);
  return (
    <div className="flex max-w-3xl flex-col items-start gap-3" data-testid="none-mine">
      <p className="m-0">
        {t("posture.m.none")} {t(names ? "posture.m.noneName" : "posture.m.noneAsk")}
      </p>
      {names && (
        <Link to="/time/team" className="btn btn-primary no-underline">
          {t("posture.m.noneGo")}
        </Link>
      )}
    </div>
  );
}
