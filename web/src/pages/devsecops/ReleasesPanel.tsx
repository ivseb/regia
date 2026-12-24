// DevSecOps, «Rilasci e certificazioni» (/releases): i rilasci divisi per chi deve muoversi, una riga l'uno. Un rilascio
// raccoglie i componenti che escono con lo stesso change, anche uno solo (internal/modules/devsecops/release/relboard.go).
// Sotto: ciò che è in programma, il lavoro non ancora rilasciato e le certificazioni firmate. L'elenco di tutti i rilasci,
// con i filtri, resta in pages/devsecops/Releases.tsx.
import { useDeferredValue, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { panelsApi, type ReleasesPanel as Board, type Rilascio } from "../../api/panelsApi";
import { PlanOverview } from "../../components/Scope";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { byReleaseTurn, releasesMatching, turnOf, type ReleaseTurn } from "../../lib/releases";
import { pathOn } from "../../modules";
import { useMe } from "../../shell";
import { DeliveryGuide } from "../change/DeliveryGuide";
import { useCanCreateChange } from "../change/NewChangeDialog";
import { GroupHead } from "../fleet/parts";
import { Labelled } from "../reach/parts";
import { useFirst } from "./First";
import { Panel } from "./parts";
import { PlanButton } from "./PlanButton";
import { ReleaseItem } from "./ReleaseItem";
import { Certifications, PlannedOnes, Unreleased } from "./ReleaseSections";

type Props = { aperto?: string; planning?: boolean; filter?: string; selected?: string };
const FIRST = 6;

export function ReleasesPanel({ aperto, planning, filter, selected }: Props) {
  const t = useT();
  const [mine, setMine] = useState(false);
  const q = useQuery({
    queryKey: ["pannelli", "rilasci", mine],
    queryFn: () => panelsApi.rilasci(mine ? { mine } : undefined),
    enabled: !planning,
    placeholderData: keepPreviousData,
  });
  const d = planning ? undefined : q.data;
  const canCreateChange = useCanCreateChange();
  const change = canCreateChange && (
    <Link
      to="/change/calendar"
      search={{ create: true }}
      className="btn touch-44 no-underline"
      data-testid="nuovo-change"
    >
      {t("change.nuovo.open")}
    </Link>
  );
  // Finché non c'è niente si spiega come si comincia; dopo, bastano i pulsanti.
  const first = !!d && !mine && d.groups.length + d.plans.length === 0;
  return (
    <Panel
      rilasci
      aiuto={t("panels.rel.intro")}
      title={t("panels.rilasci")}
      testid="pannello-rilasci"
      actions={
        d &&
        !first && (
          <>
            {change}
            <PlanButton canPlan={d.can_plan} />
          </>
        )
      }
    >
      {first && <DeliveryGuide plan={<PlanButton canPlan={d.can_plan} />} change={change} />}
      <Views planning={planning} />
      {planning ? (
        <PlanOverview filter={filter} selected={selected} />
      ) : (
        <>
          <ErrorNote error={q.error} />
          {q.isPending && <Loading rows={5} />}
          {d && <Desk d={d} aperto={aperto} mine={mine} onMine={setMine} />}
        </>
      )}
    </Panel>
  );
}

function Views({ planning }: { planning?: boolean }) {
  const t = useT();
  const me = useMe().data;
  const view = "btn no-underline aria-[current=page]:bg-sel";
  return (
    <div className="flex flex-wrap items-center gap-2 border-b border-hair pb-3">
      <Link className={view} aria-current={planning ? "page" : undefined} to="/releases" search={{ view: "planning" }}>
        {t("releases.scope.plan")}
      </Link>
      <Link className={view} aria-current={!planning ? "page" : undefined} to="/releases">
        {t("releases.scope.active")}
      </Link>
      {pathOn(me, "/change/cab") && (
        <Link className={view} to="/change/cab">
          {t("releases.desk.cab")}
        </Link>
      )}
      <Link className={view} to="/releases" search={{ list: true }} data-testid="tutti-i-rilasci">
        {t("scale.allReleases")}
      </Link>
      <Link className={view} to="/releases" search={{ list: true, status: "production" }}>
        {t("releases.scope.history")}
      </Link>
    </div>
  );
}

type DeskProps = { d: Board; aperto?: string; mine: boolean; onMine: (mine: boolean) => void };

function Desk({ d, aperto, mine, onMine }: DeskProps) {
  const t = useT();
  const me = useMe().data;
  const [q, setQ] = useState("");
  const late = useDeferredValue(q);
  const shown = releasesMatching(d.groups, late);
  const groups = byReleaseTurn(shown);
  const acting = shown.filter((g) => turnOf(g) !== "done").length;
  const connect = <Link to="/settings/links">{t("panels.how_to_connect")}</Link>;
  return (
    <>
      <div className="flex min-w-0 flex-col gap-6">
        {(d.groups.length > FIRST || d.truncated || mine) && (
          <Filters q={q} onSearch={setQ} mine={mine} onMine={onMine} />
        )}
        {d.groups.length > 0 && (
          <p className="m-0 text-[17px] font-semibold" role="status">
            {acting > 0 ? t("panels.rel.sum", { count: acting }) : t("panels.rel.sumNone")}
          </p>
        )}
        {d.groups.length === 0 && (
          <p className="m-0 max-w-[70ch] text-muted" data-testid="rilasci-vuoto">
            {mine ? t("panels.rel.nothing") : t("panels.rel.vuoto")} {!mine && connect}
          </p>
        )}
        {d.groups.length > 0 && shown.length === 0 && (
          <p className="m-0 text-muted">
            {t("panels.rel.nothing")}{" "}
            <Link to="/releases" search={{ list: true, q: late.trim() || undefined }}>
              {t("scale.findAll")}
            </Link>
          </p>
        )}
        {groups.map((g) => (
          <Group
            key={g.turn}
            {...g}
            d={d}
            aperto={aperto}
            searching={!!late.trim()}
            // Con pochi rilasci in corso il primo è già aperto: non c'è da scegliere.
            openFirst={!aperto && acting <= 3 && g === groups[0] && g.turn !== "done"}
          />
        ))}
        {d.truncated && <p className="m-0 text-[13.5px] text-flag">{t("panels.truncated")}</p>}
      </div>
      <PlannedOnes plans={d.plans} />
      <Unreleased items={d.unreleased} />
      {pathOn(me, "/change/calendar") && <Certifications certs={d.certifications} />}
      <p className="m-0">
        <Link className="touch-44 max-md:inline-flex max-md:items-center" to="/devsecops/metrics">
          {t("shell.nav.metrics")}
        </Link>
      </p>
    </>
  );
}

type GroupProps = {
  turn: ReleaseTurn;
  items: Rilascio[];
  d: Board;
  aperto?: string;
  searching: boolean;
  openFirst: boolean;
};

function Group({ turn, items, d, aperto, searching, openFirst }: GroupProps) {
  const t = useT();
  const me = useMe().data;
  const at = items.findIndex((g) => g.key === aperto);
  const calm = turn === "done" && !searching;
  const [shut, setShut] = useState(at < 0);
  // Il rilascio a cui porta un collegamento sta sempre tra quelli in vista.
  const shown = useFirst(items, Math.max(FIRST, at + 1));
  const hidden = calm && shut;
  let extra: ReactNode = null;
  if (calm)
    extra = (
      <button type="button" className="btn btn-quiet" aria-expanded={!hidden} onClick={() => setShut(!shut)}>
        {t(hidden ? "fleet.n.show" : "fleet.n.hide")}
      </button>
    );
  else if (turn === "approve" && pathOn(me, "/change/calendar"))
    extra = (
      <Link to="/change/calendar" search={{ view: "log", filter: "decisions" }} className="text-[13px]">
        {t("scale.inbox")}
      </Link>
    );
  return (
    <section aria-label={t(`panels.rel.g.${turn}`)} data-testid={`turn-${turn}`} className="flex min-w-0 flex-col">
      <GroupHead
        title={t(`panels.rel.g.${turn}`)}
        note={`${t("panels.rel.g.count", { count: items.length })} · ${t(`panels.rel.g.${turn}Note`)}`}
      >
        {extra}
      </GroupHead>
      {!hidden &&
        shown.items.map((g, i) => (
          <ReleaseItem
            key={g.key}
            g={g}
            canCertify={d.can_certify}
            canPlan={d.can_plan}
            start={aperto ? aperto === g.key : openFirst && i === 0}
          />
        ))}
      {!hidden && shown.more}
    </section>
  );
}

function Filters({
  q,
  onSearch,
  mine,
  onMine,
}: {
  q: string;
  onSearch: (q: string) => void;
  mine: boolean;
  onMine: (mine: boolean) => void;
}) {
  const t = useT();
  return (
    <div role="group" aria-label={t("posture.f.region")} className="flex flex-wrap items-end gap-3 [&>label]:flex-none">
      <Labelled label={t("fleet.f.find")}>
        <input
          type="search"
          className="field sm:w-80"
          placeholder={t("panels.rel.findHint")}
          value={q}
          onChange={(e) => onSearch(e.target.value)}
        />
      </Labelled>
      <Labelled label={t("pipelines.f.mine")}>
        <Select className="field" value={mine ? "mine" : ""} onChange={(e) => onMine(e.target.value === "mine")}>
          <option value="">{t("panels.rel.mineAll")}</option>
          <option value="mine">{t("pipelines.f.mineOnly")}</option>
        </Select>
      </Labelled>
    </div>
  );
}
