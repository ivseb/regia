// Un rilascio aperto: lo stato, il gate, che cosa merita attenzione, le fasi, i componenti e che cosa manca.
import { Link } from "@tanstack/react-router";
import { tr } from "../../i18n/core";
import type { Rilascio } from "../../api/panelsApi";
import { replaced } from "../../lib/releases";
import { moduleOn, pathOn } from "../../modules";
import { useMe } from "../../shell";
import { useFirst } from "./First";
import { giorno } from "./parts";
import { Certified, CertifyVersion } from "./ReleaseCertified";
import { BeforeAfter, ReleaseComponents } from "./ReleaseComponents";
import { GateDelRilascio } from "./ReleaseGate";
import type { GateCoverage } from "./releaseGateChecks";
import { attentions, few, missingText, STAGE, stageText, statusOf } from "./releaseWords";

/** Le versioni che in produzione hanno già lasciato il posto a un'altra. */
function ReplacedVersions({ g }: { g: Rilascio }) {
  const all = g.components.flatMap((c) => (c.replaced ?? []).map((x) => ({ c, x })));
  const shown = useFirst(all, 3);
  if (!replaced(g)) return null;
  return (
    <div className="flex min-w-0 flex-col gap-2">
      {shown.items.map(({ c, x }) => (
        <section
          key={c.service_id + x.environment}
          data-testid="rilascio-sostituito"
          className="flex flex-col gap-1 border-l-2 border-flag bg-sel/30 p-3 text-sm [overflow-wrap:anywhere]"
        >
          <strong>
            {tr("releases.desk.history", {
              service: c.service,
              version: c.to,
              current: x.version,
              env: x.environment,
              when: giorno(x.since),
            })}
          </strong>
          {x.version === c.to && <b className="text-flag">{tr("releases.desk.artifactChanged")}</b>}
          <span>{tr("releases.desk.recheck")}</span>
          <div className="flex flex-wrap gap-3">
            {c.release_id && (
              <Link
                className="touch-44 max-md:inline-flex max-md:items-center"
                to="/releases/$id"
                params={{ id: c.release_id }}
              >
                {tr("releases.desk.original")}
              </Link>
            )}
            {x.release_id && (
              <Link
                className="touch-44 max-md:inline-flex max-md:items-center"
                to="/releases/$id"
                params={{ id: x.release_id }}
              >
                {tr("releases.desk.successor")}
              </Link>
            )}
          </div>
        </section>
      ))}
      {shown.more}
    </div>
  );
}

export function ReleaseBody({
  g,
  canCertify,
  canPlan,
  coverage,
}: {
  g: Rilascio;
  canCertify: boolean;
  canPlan: boolean;
  coverage: GateCoverage;
}) {
  const me = useMe().data;
  const changes = pathOn(me, "/change/calendar");
  const fuori = g.assets.flatMap((a) => a.excluded);
  const daCertificare =
    changes && canCertify && !g.change && !g.certified_at ? g.components.filter((c) => c.release_id) : [];
  const att = attentions(g);
  return (
    <div className="@container/rilascio flex min-w-0 flex-col gap-5 pt-4 pb-7">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <strong>{tr("testing.qa.live")}</strong>
        {pathOn(me, "/devsecops/environments") && (
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/devsecops/environments"
            search={{ kind: "all" }}
          >
            {tr("testing.qa.compare")}
          </Link>
        )}
      </div>
      <p className={`m-0 text-[17px] font-semibold ${g.done ? "text-ok" : ""}`} data-testid="stato-rilascio">
        {statusOf(g)}
      </p>
      <ReplacedVersions g={g} />
      <GateDelRilascio coverage={coverage} showApp={g.components.length > 1} />
      {att.length > 0 && (
        <ul
          className="m-0 flex list-none flex-col gap-1 border-l-2 border-flag pl-3 text-flag"
          data-testid="rilascio-attenzione"
        >
          {att.map((a) => (
            <li key={a}>{a}</li>
          ))}
        </ul>
      )}
      <ol className="m-0 grid list-none grid-cols-1 gap-1.5 p-0 md:grid-cols-3">
        {g.phases.map((f) => (
          <li
            key={f.key}
            className={`flex flex-col border-t-4 pt-2 pr-3 ${f.done >= 1 ? "border-ok" : f.done > 0 ? "border-flag" : "border-hair"}`}
          >
            <b>{STAGE[f.key]()}</b>
            <span className="text-[13.5px] text-muted">{stageText(g, f)}</span>
          </li>
        ))}
      </ol>
      <div className="grid grid-cols-1 gap-x-10 gap-y-5 @min-[60rem]/rilascio:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-4">
          {g.assets.length > 0 && (
            <p className="m-0">
              {tr("panels.rel.asset.asset")}:{" "}
              {g.assets.map((a, i) => (
                <span key={a.id}>
                  {i > 0 && ", "}
                  <Link to="/e/$key" params={{ key: a.key }} className="font-semibold">
                    {a.title}
                  </Link>
                </span>
              ))}
            </p>
          )}
          <ReleaseComponents g={g} coverage={coverage} />
          {fuori.length > 0 && (
            <p className="m-0 text-muted" data-testid="restano-fuori">
              {tr("panels.rel.outside")}: {few(fuori.map((x) => x.name))}.
            </p>
          )}
        </div>
        <div className="flex flex-col gap-4">
          {g.after !== null && (
            <p className="m-0">
              <BeforeAfter before={g.before} after={g.after} grande />
              <span className="block text-[13.5px] text-muted">{tr("panels.rel.before_after")}</span>
            </p>
          )}
          {g.missing.length > 0 && (
            <div>
              <h3>{tr("panels.rel.what_is_missing")}</h3>
              <ul className="mt-2 mb-0 flex list-disc flex-col gap-1 pl-5">
                {g.missing.map((m) => (
                  <li key={m.code + m.names.join()}>{missingText(m)}</li>
                ))}
              </ul>
            </div>
          )}
          {g.certified_at && <Certified g={g} />}
          <div className="flex flex-wrap gap-2">
            {canPlan &&
              !g.done &&
              g.assets.map((a) => (
                <Link
                  key={a.id}
                  to="/releases"
                  search={{ plan: true, edit: a.id }}
                  className="btn py-1.5 no-underline"
                  data-testid="modifica-rilascio"
                >
                  {g.assets.length > 1 ? tr("panels.rel.edit_of", { asset: a.title }) : tr("panels.rel.modifica")}
                </Link>
              ))}
            {changes && g.change && (
              <Link
                to="/change/$number/certification"
                params={{ number: g.change }}
                className="btn py-1.5 no-underline"
              >
                {tr(g.certified_at ? "panels.rel.see_tests" : "panels.rel.prepare_certification")}
              </Link>
            )}
            {daCertificare.map((c) => (
              <CertifyVersion key={c.service_id} c={c} />
            ))}
            {moduleOn(me, "demand") && g.request && (
              <Link to="/e/$key" params={{ key: g.request.key }} className="btn py-1.5 no-underline">
                {tr("panels.rel.richiesta", { key: g.request.key })}
              </Link>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
