// «Chi sei per Regia» in testa a «Da fare» (docs/sviluppo/lavoro.md): i profili della persona, letti
// dai ruoli che ha davvero (internal/api/ruoli.go), e per ognuno il prossimo passo con il link alla
// pagina da cui partire. Non nasconde niente: orienta. Senza profili invita alla visita guidata.
// Dalla verifica per compiti i ruoli specialistici (rischi, conformità, DPO, auditor, architettura,
// test, continuità, sicurezza, incidenti, documenti) e chi siede in un comitato hanno il proprio profilo.
import { StrumentiPersonali } from "./StrumentiPersonali";
import { useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { dafareApi, type BodyRole, type MyProfile, type Todo } from "../dafareApi";
import { useMe } from "../shell";
import { moduleOn, type ModuleKey } from "../modules";
import { useT } from "../i18n/react";
import { getLang } from "../i18n/core";
import type { Key } from "../i18n/core";
import { startVisita } from "../visita";

type Profile = { name: Key; next: Key; link: Key; to: string; module?: ModuleKey };

const PROFILES: Record<string, Profile> = {
  admin: {
    name: "dafare.ruolo.admin.name",
    next: "dafare.ruolo.admin.next",
    link: "dafare.ruolo.admin.link",
    to: "/configurazione",
  },
  demand_manager: {
    name: "dafare.ruolo.demand.name",
    next: "dafare.ruolo.demand.next",
    link: "dafare.ruolo.demand.link",
    to: "/richieste",
    module: "demand",
  },
  decider: {
    name: "dafare.ruolo.decider.name",
    next: "dafare.ruolo.decider.next",
    link: "dafare.ruolo.decider.link",
    to: "/approvazioni",
    module: "demand",
  },
  project_manager: {
    name: "dafare.ruolo.pm.name",
    next: "dafare.ruolo.pm.next",
    link: "dafare.ruolo.pm.link",
    to: "/progetti",
    module: "projects",
  },
  team: {
    name: "dafare.ruolo.team.name",
    next: "dafare.ruolo.team.next",
    link: "dafare.ruolo.team.link",
    to: "/delivery/board",
    module: "work",
  },
  finance: {
    name: "dafare.ruolo.finance.name",
    next: "dafare.ruolo.finance.next",
    link: "dafare.ruolo.finance.link",
    to: "/finanza",
    module: "demand",
  },
  // Il nome e il passo dipendono dal posto nell'organo (bodyName, committeeNext).
  committee: {
    name: "ondata.compiti.ruolo.committee.member",
    next: "ondata.compiti.ruolo.committee.next.member",
    link: "ondata.compiti.ruolo.committee.link",
    to: "/governance",
    module: "demand",
  },
  risk: {
    name: "ondata.compiti.ruolo.risk.name",
    next: "ondata.compiti.ruolo.risk.next",
    link: "ondata.compiti.ruolo.risk.link",
    to: "/rischi",
    module: "grc",
  },
  compliance: {
    name: "ondata.compiti.ruolo.compliance.name",
    next: "ondata.compiti.ruolo.compliance.next",
    link: "ondata.compiti.ruolo.compliance.link",
    to: "/conformita",
    module: "grc",
  },
  dpo: {
    name: "ondata.compiti.ruolo.dpo.name",
    next: "ondata.compiti.ruolo.dpo.next",
    link: "ondata.compiti.ruolo.dpo.link",
    to: "/privacy",
    module: "grc",
  },
  auditor: {
    name: "ondata.compiti.ruolo.auditor.name",
    next: "ondata.compiti.ruolo.auditor.next",
    link: "ondata.compiti.ruolo.auditor.link",
    to: "/audit-spazio",
    module: "grc",
  },
  architect: {
    name: "ondata.compiti.ruolo.architect.name",
    next: "ondata.compiti.ruolo.architect.next",
    link: "ondata.compiti.ruolo.architect.link",
    to: "/architettura",
    module: "architecture",
  },
  tester: {
    name: "ondata.compiti.ruolo.tester.name",
    next: "ondata.compiti.ruolo.tester.next",
    link: "ondata.compiti.ruolo.tester.link",
    to: "/test",
    module: "testing",
  },
  continuity: {
    name: "ondata.compiti.ruolo.continuity.name",
    next: "ondata.compiti.ruolo.continuity.next",
    link: "ondata.compiti.ruolo.continuity.link",
    to: "/architettura/continuita",
    module: "continuity",
  },
  release: {
    name: "dafare.ruolo.release.name",
    next: "dafare.ruolo.release.next",
    link: "dafare.ruolo.release.link",
    to: "/rilasci",
    module: "devsecops",
  },
  security: {
    name: "ondata.compiti.ruolo.security.name",
    next: "ondata.compiti.ruolo.security.next",
    link: "ondata.compiti.ruolo.security.link",
    to: "/devsecops/vulnerabilita",
    module: "devsecops",
  },
  incident: {
    name: "ondata.compiti.ruolo.incident.name",
    next: "ondata.compiti.ruolo.incident.next",
    link: "ondata.compiti.ruolo.incident.link",
    to: "/elenco/incidenti",
    module: "grc",
  },
  knowledge: {
    name: "ondata.compiti.ruolo.knowledge.name",
    next: "ondata.compiti.ruolo.knowledge.next",
    link: "ondata.compiti.ruolo.knowledge.link",
    to: "/documenti",
    module: "knowledge",
  },
  assurance: {
    name: "dafare.ruolo.assurance.name",
    next: "dafare.ruolo.assurance.next",
    link: "dafare.ruolo.assurance.link",
    to: "/valutazioni",
    module: "demand",
  },
  requester: {
    name: "dafare.ruolo.requester.name",
    next: "dafare.ruolo.requester.next",
    link: "dafare.ruolo.requester.link",
    to: "/richieste/nuova",
    module: "demand",
  },
};

/** Le sezioni di «Da fare» che il testo del profilo può citare («le trovi qui sotto»): solo se hanno voci. */
const WHERE: Record<string, { count: "decisions" | "risks" | "tests" | "checks" | "meetings"; title: Key }> = {
  decider: { count: "decisions", title: "dafare.sec.decisions" },
  risk: { count: "risks", title: "ondata.compiti.sec.risks" },
  tester: { count: "tests", title: "dafare.s.sec.tests" },
  knowledge: { count: "checks", title: "dafare.s.sec.checks" },
};

/** Il nome di un profilo («Project manager»), per chi lo mostra altrove (la scelta di «Simula un utente»). */
export function profileNameKey(profile: string): Key | null {
  return PROFILES[profile]?.name ?? null;
}

const BODY_NAME: Record<BodyRole["role"], Key> = {
  chair: "ondata.compiti.ruolo.committee.chair",
  secretary: "ondata.compiti.ruolo.committee.secretary",
  member: "ondata.compiti.ruolo.committee.member",
};
/** Il nome del profilo di chi siede in un organo («Presidente di «{body}»»), per chi lo mostra altrove. */
export function bodyNameKey(role: BodyRole["role"]): Key {
  return BODY_NAME[role] ?? BODY_NAME.member;
}

const BODY_NEXT: Record<BodyRole["role"], Key> = {
  chair: "ondata.compiti.ruolo.committee.next.chair",
  secretary: "ondata.compiti.ruolo.committee.next.secretary",
  member: "ondata.compiti.ruolo.committee.next.member",
};

/** Scelta ricordata per persona; di partenza è chiuso, il primo schermo resta alle cose da fare. */
function useBoxOpen(member: string): [boolean, (v: boolean) => void] {
  const key = `regia.dafare.ruolo.${member}`;
  const [open, setOpen] = useState(() => {
    try {
      const v = localStorage.getItem(key);
      if (v === "open" || v === "closed") return v === "open";
    } catch {
      /* archivio non disponibile: vale il predefinito */
    }
    return false; // si apre a richiesta: il primo schermo resta alle cose da fare (L1)
  });
  return [
    open,
    (v) => {
      setOpen(v);
      try {
        localStorage.setItem(key, v ? "open" : "closed");
      } catch {
        /* non ricordata */
      }
    },
  ];
}

export function ChiSeiPerRegia({ todo }: { todo?: Todo }) {
  const t = useT();
  const me = useMe().data;
  const id = useId();
  const [open, setOpen] = useBoxOpen(me?.active_tenant?.member_id ?? "");
  const q = useQuery({ queryKey: ["me", "profilo"], queryFn: dafareApi.profile, staleTime: 5 * 60_000 });
  if (!q.data) return null;
  const data: MyProfile = q.data;
  const bodies = data.bodies ?? [];
  // «Richiedente» invita ad aprire una richiesta: lo vede solo chi può farlo (la stessa regola del
  // portale). Chi è richiedente di una richiesta altrui ma è solo Lettore non riceve l'invito.
  const perms = me?.active_tenant?.permissions;
  const canSubmit = !perms || perms.includes("*") || perms.includes("element.write") || perms.includes("portal.submit");
  const list = data.profiles.filter(
    (p) =>
      PROFILES[p] &&
      (!PROFILES[p].module || moduleOn(me, PROFILES[p].module!)) &&
      (p !== "committee" || bodies.length > 0) &&
      (p !== "requester" || canSubmit),
  );
  const fmt = new Intl.ListFormat(getLang(), { type: "conjunction" });
  // «Segretario del Comitato investimenti», più organi separati.
  const nameOf = (p: string) =>
    p === "team" && data.teams.length > 0
      ? t("dafare.ruolo.team.named", { teams: data.teams.join(", ") })
      : p === "committee"
        ? fmt.format(bodies.map((b) => t(BODY_NAME[b.role] ?? BODY_NAME.member, { body: b.name })))
        : t(PROFILES[p].name);
  // Il passo è quello del posto più alto (l'elenco degli organi arriva già in quest'ordine).
  const nextOf = (p: string) =>
    p === "committee" ? t(BODY_NEXT[bodies[0].role] ?? BODY_NEXT.member) : t(PROFILES[p].next);
  // «Le trovi qui sotto, in «Sedute»» solo quando la sezione c'è davvero (C32).
  const whereOf = (p: string): string => {
    const w =
      p === "committee"
        ? bodies[0]?.role !== "member"
          ? { count: "meetings" as const, title: "ondata.compiti.sec.meetings" as Key }
          : undefined
        : WHERE[p];
    return w && (todo?.counts[w.count] ?? 0) > 0 ? t("dafare.fermi.where", { section: t(w.title) }) : "";
  };
  const names = fmt.format(list.map(nameOf));
  const box =
    !open && list.length > 0 ? (
      <button
        type="button"
        data-testid="chi-sei"
        aria-expanded="false"
        className="touch-44 flex max-w-full min-w-0 shrink-0 items-center gap-2 p-0 text-left text-muted md:min-h-6 md:items-baseline"
        onClick={() => setOpen(true)}
      >
        <span className="min-w-0 text-[13px] [overflow-wrap:anywhere]">
          {t("accordatura.c.dafare.sei", { roles: names })}
        </span>
        <span className="shrink-0 text-[13px] text-accent underline">{t("accordatura.c.dafare.mostra")}</span>
      </button>
    ) : (
      <section aria-labelledby={id} data-testid="chi-sei" className="flex flex-col gap-2 bg-sel/60 px-3 py-2.5">
        <div className="flex items-start justify-between gap-3">
          <h2 id={id} className="m-0 text-[15px] leading-snug font-bold">
            {list.length > 0 ? t("dafare.ruolo.title", { roles: names }) : t("dafare.ruolo.noneTitle")}
          </h2>
          {list.length > 0 && (
            <button
              type="button"
              aria-expanded="true"
              className="touch-44 shrink-0 text-[13px] text-accent underline md:min-h-0"
              onClick={() => setOpen(false)}
            >
              {t("accordatura.c.dafare.nascondi")}
            </button>
          )}
        </div>
        {list.length > 0 ? (
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
            {list.map((p) => (
              <li key={p} className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5" data-profile={p}>
                <span className="min-w-0">
                  <span className="font-semibold">{nameOf(p)}.</span> {nextOf(p)} {whereOf(p)}
                </span>
                <Link
                  to={PROFILES[p].to as never}
                  className="touch-44 inline-flex items-center text-accent underline md:min-h-0"
                >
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
          <button
            type="button"
            className="touch-44 inline-flex items-center text-accent underline md:min-h-0"
            onClick={() => startVisita()}
          >
            {t("visita.start")}
          </button>
        </p>
      </section>
    );
  return (
    <>
      {box}
      <StrumentiPersonali profiles={list} />
    </>
  );
}
