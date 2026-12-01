// «Chi sei per Regia» in testa a «Da fare» (docs/sviluppo/lavoro.md): i profili della persona, letti
// dai ruoli che ha davvero (internal/api/ruoli.go), e per ognuno il prossimo passo con il link alla
// pagina da cui partire. Non nasconde niente: orienta. Senza profili invita alla visita guidata.
import { useId } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { dafareApi } from "../dafareApi";
import { useMe } from "../shell";
import { moduleOn, type ModuleKey } from "../modules";
import { useT } from "../i18n/react";
import { getLang } from "../i18n/core";
import type { Key } from "../i18n/core";
import { startVisita } from "../visita";

type Profile = { name: Key; next: Key; link: Key; to: string; module?: ModuleKey };

const PROFILES: Record<string, Profile> = {
  admin: { name: "dafare.ruolo.admin.name", next: "dafare.ruolo.admin.next", link: "dafare.ruolo.admin.link", to: "/configurazione" },
  demand_manager: { name: "dafare.ruolo.demand.name", next: "dafare.ruolo.demand.next", link: "dafare.ruolo.demand.link", to: "/richieste", module: "demand" },
  decider: { name: "dafare.ruolo.decider.name", next: "dafare.ruolo.decider.next", link: "dafare.ruolo.decider.link", to: "/approvazioni", module: "demand" },
  project_manager: { name: "dafare.ruolo.pm.name", next: "dafare.ruolo.pm.next", link: "dafare.ruolo.pm.link", to: "/progetti", module: "projects" },
  team: { name: "dafare.ruolo.team.name", next: "dafare.ruolo.team.next", link: "dafare.ruolo.team.link", to: "/delivery/board", module: "work" },
  finance: { name: "dafare.ruolo.finance.name", next: "dafare.ruolo.finance.next", link: "dafare.ruolo.finance.link", to: "/finanza", module: "demand" },
  assurance: { name: "dafare.ruolo.assurance.name", next: "dafare.ruolo.assurance.next", link: "dafare.ruolo.assurance.link", to: "/valutazioni", module: "demand" },
  requester: { name: "dafare.ruolo.requester.name", next: "dafare.ruolo.requester.next", link: "dafare.ruolo.requester.link", to: "/richieste/nuova", module: "demand" },
};

export function ChiSeiPerRegia() {
  const t = useT();
  const me = useMe().data;
  const id = useId();
  const q = useQuery({ queryKey: ["me", "profilo"], queryFn: dafareApi.profile, staleTime: 5 * 60_000 });
  if (!q.data) return null;
  const list = q.data.profiles.filter((p) => PROFILES[p] && (!PROFILES[p].module || moduleOn(me, PROFILES[p].module!)));
  const nameOf = (p: string) => (p === "team" && q.data.teams.length > 0 ? t("dafare.ruolo.team.named", { teams: q.data.teams.join(", ") }) : t(PROFILES[p].name));
  const names = new Intl.ListFormat(getLang(), { type: "conjunction" }).format(list.map(nameOf));
  return (
    <section aria-labelledby={id} data-testid="chi-sei" className="flex flex-col gap-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2.5">
      <h2 id={id} className="m-0 text-[15px] leading-snug font-bold">
        {list.length > 0 ? t("dafare.ruolo.title", { roles: names }) : t("dafare.ruolo.noneTitle")}
      </h2>
      {list.length > 0 ? (
        <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
          {list.map((p) => (
            <li key={p} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5" data-profile={p}>
              <span className="min-w-0">
                <span className="font-semibold">{nameOf(p)}.</span> {t(PROFILES[p].next)}
              </span>
              <Link to={PROFILES[p].to as never} className="touch-44 inline-flex items-center text-accent underline md:min-h-0">
                {t(PROFILES[p].link)}
              </Link>
            </li>
          ))}
        </ul>
      ) : (
        <p className="m-0 text-[13px]">{t("dafare.ruolo.none")}</p>
      )}
      <p className="m-0 text-[12.5px] text-muted">
        {t("dafare.ruolo.tour")}{" "}
        <button type="button" className="touch-44 inline-flex items-center text-accent underline md:min-h-0" onClick={() => startVisita()}>
          {t("visita.start")}
        </button>
      </p>
    </section>
  );
}
