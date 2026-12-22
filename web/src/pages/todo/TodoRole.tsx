// «Chi sei per Regia» in testa a «Da fare» (docs/development/work.md): i profili della persona, letti
// dai ruoli che ha davvero (internal/api/roles.go), e per ognuno il prossimo passo con il link alla
// pagina da cui partire. Non nasconde niente: orienta. Senza profili invita alla visita guidata.
// Dalla verifica per compiti i ruoli specialistici (rischi, conformità, DPO, auditor, architettura,
// test, continuità, sicurezza, incidenti, documenti) e chi siede in un comitato hanno il proprio profilo.
import { PersonalTools } from "./PersonalTools";
import { useId, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { todoApi, type BodyRole, type MyProfile, type Todo } from "../../api/todoApi";
import { useMe } from "../../shell";
import { moduleOn, type ModuleKey } from "../../modules";
import { useT } from "../../i18n/react";
import { getLang } from "../../i18n/core";
import type { Key } from "../../i18n/core";
import { startVisita } from "../guided/visita";

type Profile = { name: Key; next: Key; link: Key; to: string; module?: ModuleKey };

const PROFILES: Record<string, Profile> = {
  admin: {
    name: "todo.ruolo.admin.name",
    next: "todo.ruolo.admin.next",
    link: "todo.ruolo.admin.link",
    to: "/settings",
  },
  demand_manager: {
    name: "todo.ruolo.demand.name",
    next: "todo.ruolo.demand.next",
    link: "todo.ruolo.demand.link",
    to: "/requests",
    module: "demand",
  },
  decider: {
    name: "todo.ruolo.decider.name",
    next: "todo.ruolo.decider.next",
    link: "todo.ruolo.decider.link",
    to: "/approvals",
    module: "demand",
  },
  project_manager: {
    name: "todo.ruolo.pm.name",
    next: "todo.ruolo.pm.next",
    link: "todo.ruolo.pm.link",
    to: "/projects",
    module: "projects",
  },
  team: {
    name: "todo.ruolo.team.name",
    next: "todo.ruolo.team.next",
    link: "todo.ruolo.team.link",
    to: "/delivery/board",
    module: "work",
  },
  finance: {
    name: "todo.ruolo.finance.name",
    next: "todo.ruolo.finance.next",
    link: "todo.ruolo.finance.link",
    to: "/finance",
    module: "demand",
  },
  // Il nome e il passo dipendono dal posto nell'organo (bodyName, committeeNext).
  committee: {
    name: "todo.tasks.ruolo.committee.member",
    next: "todo.tasks.ruolo.committee.next.member",
    link: "todo.tasks.ruolo.committee.link",
    to: "/governance",
    module: "demand",
  },
  risk: {
    name: "todo.tasks.ruolo.risk.name",
    next: "todo.tasks.ruolo.risk.next",
    link: "todo.tasks.ruolo.risk.link",
    to: "/risks",
    module: "grc",
  },
  compliance: {
    name: "todo.tasks.ruolo.compliance.name",
    next: "todo.tasks.ruolo.compliance.next",
    link: "todo.tasks.ruolo.compliance.link",
    to: "/compliance",
    module: "grc",
  },
  dpo: {
    name: "todo.tasks.ruolo.dpo.name",
    next: "todo.tasks.ruolo.dpo.next",
    link: "todo.tasks.ruolo.dpo.link",
    to: "/privacy",
    module: "grc",
  },
  auditor: {
    name: "todo.tasks.ruolo.auditor.name",
    next: "todo.tasks.ruolo.auditor.next",
    link: "todo.tasks.ruolo.auditor.link",
    to: "/audit-space",
    module: "grc",
  },
  architect: {
    name: "todo.tasks.ruolo.architect.name",
    next: "todo.tasks.ruolo.architect.next",
    link: "todo.tasks.ruolo.architect.link",
    to: "/architecture",
    module: "architecture",
  },
  tester: {
    name: "todo.tasks.ruolo.tester.name",
    next: "todo.tasks.ruolo.tester.next",
    link: "todo.tasks.ruolo.tester.link",
    to: "/test",
    module: "testing",
  },
  continuity: {
    name: "todo.tasks.ruolo.continuity.name",
    next: "todo.tasks.ruolo.continuity.next",
    link: "todo.tasks.ruolo.continuity.link",
    to: "/architecture/continuity",
    module: "continuity",
  },
  release: {
    name: "todo.ruolo.release.name",
    next: "todo.ruolo.release.next",
    link: "todo.ruolo.release.link",
    to: "/releases",
    module: "devsecops",
  },
  security: {
    name: "todo.tasks.ruolo.security.name",
    next: "todo.tasks.ruolo.security.next",
    link: "todo.tasks.ruolo.security.link",
    to: "/devsecops/vulnerabilities",
    module: "devsecops",
  },
  incident: {
    name: "todo.tasks.ruolo.incident.name",
    next: "todo.tasks.ruolo.incident.next",
    link: "todo.tasks.ruolo.incident.link",
    to: "/lists/incidents",
    module: "grc",
  },
  knowledge: {
    name: "todo.tasks.ruolo.knowledge.name",
    next: "todo.tasks.ruolo.knowledge.next",
    link: "todo.tasks.ruolo.knowledge.link",
    to: "/documents",
    module: "knowledge",
  },
  assurance: {
    name: "todo.ruolo.assurance.name",
    next: "todo.ruolo.assurance.next",
    link: "todo.ruolo.assurance.link",
    to: "/assessments",
    module: "demand",
  },
  requester: {
    name: "todo.ruolo.requester.name",
    next: "todo.ruolo.requester.next",
    link: "todo.ruolo.requester.link",
    to: "/requests/new",
    module: "demand",
  },
};

/** Le sezioni di «Da fare» che il testo del profilo può citare («le trovi qui sotto»): solo se hanno voci. */
const WHERE: Record<string, { count: "decisions" | "risks" | "tests" | "checks" | "meetings"; title: Key }> = {
  decider: { count: "decisions", title: "todo.sec.decisions" },
  risk: { count: "risks", title: "todo.tasks.sec.risks" },
  tester: { count: "tests", title: "todo.s.sec.tests" },
  knowledge: { count: "checks", title: "todo.s.sec.checks" },
};

/** Il nome di un profilo («Project manager»), per chi lo mostra altrove (la scelta di «Simula un utente»). */
export function profileNameKey(profile: string): Key | null {
  return PROFILES[profile]?.name ?? null;
}

const BODY_NAME: Record<BodyRole["role"], Key> = {
  chair: "todo.tasks.ruolo.committee.chair",
  secretary: "todo.tasks.ruolo.committee.secretary",
  member: "todo.tasks.ruolo.committee.member",
};
/** Il nome del profilo di chi siede in un organo («Presidente di «{body}»»), per chi lo mostra altrove. */
export function bodyNameKey(role: BodyRole["role"]): Key {
  return BODY_NAME[role] ?? BODY_NAME.member;
}

const BODY_NEXT: Record<BodyRole["role"], Key> = {
  chair: "todo.tasks.ruolo.committee.next.chair",
  secretary: "todo.tasks.ruolo.committee.next.secretary",
  member: "todo.tasks.ruolo.committee.next.member",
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
    return false; // si apre a richiesta: il primo schermo resta alle cose da fare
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

export function WhoYouAreForRegia({ todo }: { todo?: Todo }) {
  const t = useT();
  const me = useMe().data;
  const id = useId();
  const [open, setOpen] = useBoxOpen(me?.active_tenant?.member_id ?? "");
  const q = useQuery({ queryKey: ["me", "profilo"], queryFn: todoApi.profile, staleTime: 5 * 60_000 });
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
      ? t("todo.ruolo.team.named", { teams: data.teams.join(", ") })
      : p === "committee"
        ? fmt.format(bodies.map((b) => t(BODY_NAME[b.role] ?? BODY_NAME.member, { body: b.name })))
        : t(PROFILES[p].name);
  // Il passo è quello del posto più alto (l'elenco degli organi arriva già in quest'ordine).
  const nextOf = (p: string) =>
    p === "committee" ? t(BODY_NEXT[bodies[0].role] ?? BODY_NEXT.member) : t(PROFILES[p].next);
  // «Le trovi qui sotto, in «Sedute»» solo quando la sezione c'è davvero.
  const whereOf = (p: string): string => {
    const w =
      p === "committee"
        ? bodies[0]?.role !== "member"
          ? { count: "meetings" as const, title: "todo.tasks.sec.meetings" as Key }
          : undefined
        : WHERE[p];
    return w && (todo?.counts[w.count] ?? 0) > 0 ? t("todo.stuckOnes.where", { section: t(w.title) }) : "";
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
        <span className="min-w-0 text-[13px] [overflow-wrap:anywhere]">{t("todo.hints.youAre", { roles: names })}</span>
        <span className="shrink-0 text-[13px] text-accent underline">{t("todo.hints.show")}</span>
      </button>
    ) : (
      <section aria-labelledby={id} data-testid="chi-sei" className="flex flex-col gap-2 bg-sel/60 px-3 py-2.5">
        <div className="flex items-start justify-between gap-3">
          <h2 id={id} className="m-0 text-[15px] leading-snug font-bold">
            {list.length > 0 ? t("todo.ruolo.title", { roles: names }) : t("todo.ruolo.noneTitle")}
          </h2>
          {list.length > 0 && (
            <button
              type="button"
              aria-expanded="true"
              className="touch-44 shrink-0 text-[13px] text-accent underline md:min-h-0"
              onClick={() => setOpen(false)}
            >
              {t("todo.hints.hide")}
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
          <p className="m-0 text-[13px]">{t("todo.ruolo.none")}</p>
        )}
        <p className="m-0 text-[12.5px] text-muted">
          {t("todo.ruolo.tour")}{" "}
          <button
            type="button"
            className="touch-44 inline-flex items-center text-accent underline md:min-h-0"
            onClick={() => startVisita()}
          >
            {t("tour.start")}
          </button>
        </p>
      </section>
    );
  return (
    <>
      {box}
      <PersonalTools profiles={list} />
    </>
  );
}
