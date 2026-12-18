import { useState } from "react";
import { DeliveryGuide } from "../change/DeliveryGuide";
import { usePages } from "../../components/Pages";
import { PlanOverview } from "../Scope";
// DevSecOps, «Rilasci e certificazioni» (/rilasci): un rilascio raccoglie i componenti che escono con lo
// stesso change, anche uno solo (internal/modules/devsecops/relboard.go). Approvato e installato sono due
// momenti. Sotto: il lavoro non ancora rilasciato e le certificazioni firmate. L'elenco di tutti i rilasci,
// con i filtri, resta in pages/Rilasci.tsx.
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { tr } from "../../i18n/core";
import { pannelliApi, type Componente, type Rilascio } from "../../pannelliApi";
import { releaseName } from "../../releaseNotes";
import { ErrorNote, Loading } from "../../ui";
import { BottonePianifica } from "./BottonePianifica";
import { useCanCreateChange } from "../change/NuovoChange";
import { GateDelRilascio, StatoGate, useGateRilascio } from "../GateRilascio";
import { gateCoverage, releaseChecks, releaseDestinations, type GateCoverage } from "../../releaseGateChecks";
import { moduleOn, pathOn } from "../../modules";
import { useMe } from "../../shell";
import { Azione, Mono, NomeServizio, Pannello, Sezione, giorno } from "./parti";

const PROVA: Record<Componente["proofs"][number]["key"], () => string> = {
  scan: () => tr("pannelli.ril.prova.scan"),
  tests: () => tr("pannelli.ril.prova.tests"),
  quality: () => tr("pannelli.ril.prova.quality"),
  review: () => tr("pannelli.ril.prova.review"),
};

function manca(m: Rilascio["missing"][number]): string {
  const names = m.names.join(", ");
  switch (m.code) {
    case "expected":
      return tr("pannelli.ril.manca.expected", { names });
    case "hotfix":
      return tr("pannelli.ril.manca.hotfix", { names });
    case "provisional":
      return tr("pannelli.ril.manca.provisional", { names });
    case "scan":
      return tr("pannelli.ril.manca.scan", { names });
    case "tests":
      return tr("pannelli.ril.manca.tests", { names });
    case "quality":
      return tr("pannelli.ril.manca.quality", { names });
    case "review":
      return tr("pannelli.ril.manca.review", { names });
    case "approval":
      return tr("pannelli.ril.manca.approval");
    case "install":
      return names ? tr("pannelli.ril.manca.install_di", { names }) : tr("pannelli.ril.manca.install");
    default:
      return m.text ?? "";
  }
}

/** Quanti componenti ci sono e quanti ne sono arrivati. */
function pronti(g: Rilascio): { n: number; total: number } {
  const total = g.components.length + g.expected.length;
  return { n: total - g.expected.filter((e) => !e.arrived).length, total };
}

/** Un componente può essere già installato in una produzione e atteso in un'altra. */
function installazione(g: Rilascio): { fatti: string[]; mancano: string[] } {
  const fatti: string[] = [];
  const mancano: string[] = [];
  for (const c of g.components) {
    const targets = releaseDestinations(c);
    for (const target of targets) {
      const label = targets.length > 1 && target.environment ? `${c.service} (${target.environment})` : c.service;
      const replacement = c.replaced?.find((x) => x.environment === target.environment);
      (target.installed ? fatti : mancano).push(
        replacement ? tr("rilasci.desk.now", { service: label, version: replacement.version }) : label,
      );
    }
  }
  for (const e of g.expected) (e.installed ? fatti : mancano).push(e.name);
  if (!mancano.length) mancano.push(tr("rilasci.gate.otherTargets"));
  return { fatti, mancano };
}

type Stato = { testo: string; breve: string; tono: "ok" | "flag" | "muted" };

/** Lo stato del rilascio, uno solo: è ciò che si legge per primo. */
function statoDi(g: Rilascio): Stato {
  const fase = (k: Rilascio["phases"][number]["key"]) => g.phases.find((f) => f.key === k);
  const { fatti, mancano } = installazione(g);
  if (g.components.some((c) => c.replaced?.length)) {
    const current =
      g.components.filter((c) => c.installed.length > 0).length + g.expected.filter((e) => e.installed).length;
    return {
      testo: tr("rilasci.desk.current", { current, total: g.components.length + g.expected.length }),
      breve: tr("rilasci.desk.replaced"),
      tono: "flag",
    };
  }
  if (g.done) return { testo: tr("pannelli.ril.stato.fatto"), breve: tr("pannelli.ril.stato.fatto.breve"), tono: "ok" };
  if ((fase("installed")?.done ?? 0) > 0)
    return {
      testo: tr("pannelli.ril.stato.parte", { fatti: fatti.join(", "), mancano: mancano.join(", ") }),
      breve: tr("pannelli.ril.stato.parte.breve"),
      tono: "flag",
    };
  if ((fase("prepared")?.done ?? 0) < 1)
    return {
      testo: tr("pannelli.ril.stato.preparazione", pronti(g)),
      breve: tr("pannelli.ril.stato.preparazione.breve"),
      tono: "muted",
    };
  const app = fase("approved");
  if (app && app.done < 1)
    return { testo: tr("pannelli.ril.stato.approvare"), breve: tr("pannelli.ril.stato.approvare.breve"), tono: "flag" };
  return { testo: tr("pannelli.ril.stato.installare"), breve: tr("pannelli.ril.stato.installare.breve"), tono: "flag" };
}

/** Ciò che chiede attenzione anche se il resto va bene: ritorni indietro di versione, vulnerabilità gravi in più. */
function attenzioni(g: Rilascio): string[] {
  const out: string[] = [];
  const indietro = g.components.filter((c) => c.downgrade);
  if (indietro.length > 0)
    out.push(
      tr("pannelli.ril.att.indietro", {
        names: indietro.map((c) => `${c.service} (${c.from} → ${c.to})`).join(", "),
        count: indietro.length,
      }),
    );
  const piu = g.components.filter((c) => c.before !== null && c.after !== null && c.after > c.before);
  if (piu.length > 0)
    out.push(
      tr("pannelli.ril.att.gravi", {
        names: piu.map((c) => `${c.service} (${c.before} → ${c.after})`).join(", "),
        count: piu.length,
      }),
    );
  return out;
}

function faseTesto(g: Rilascio, f: Rilascio["phases"][number]): string {
  if (f.done >= 1) return f.at ? giorno(f.at) : tr("pannelli.ril.fase.fatto");
  if (f.key === "prepared" && f.done > 0) return tr("pannelli.ril.fase.pronti_su", pronti(g));
  if (f.key === "installed") {
    const { fatti, mancano } = installazione(g);
    if (f.done > 0) return tr("pannelli.ril.fase.in_parte", { fatti: fatti.join(", "), mancano: mancano.join(", ") });
    if (g.planned_for) return tr("pannelli.ril.fase.previsto", { day: giorno(g.planned_for) });
  }
  return tr("pannelli.ril.fase.non_ancora");
}
const FASE: Record<Rilascio["phases"][number]["key"], () => string> = {
  prepared: () => tr("pannelli.ril.fase.prepared"),
  approved: () => tr("pannelli.ril.fase.approved"),
  installed: () => tr("pannelli.ril.fase.installed"),
};

/** «8 → 1»: quante erano e quante restano; senza un'analisi si dice. */
function PrimaDopo({ before, after, grande }: { before: number | null; after: number | null; grande?: boolean }) {
  if (after === null) return <span className="text-muted">{tr("pannelli.mai_analizzata")}</span>;
  const tono = after > 0 ? "text-flag" : "text-ok";
  return (
    <span className={`tabular ${grande ? `text-[26px] leading-tight font-bold ${tono}` : ""}`}>
      {before !== null && <>{before} → </>}
      <b className={tono}>{after}</b>
    </span>
  );
}

function CertificaVersione({ c }: { c: Componente }) {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const m = useMutation({
    mutationFn: () => pannelliApi.certifica(c.release_id),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["pannelli"] });
      const numero = (r as { change?: { number?: string } }).change?.number;
      if (numero) navigate({ to: "/change/$numero/certificazione", params: { numero } });
    },
  });
  return (
    <span className="flex flex-col items-start gap-1">
      <button
        type="button"
        className="btn py-1.5"
        disabled={m.isPending}
        onClick={() => m.mutate()}
        data-testid="certifica-versione"
      >
        {tr("pannelli.ril.certifica", { service: c.service, version: c.to })}
      </button>
      <ErrorNote error={m.error} />
    </span>
  );
}

/** «Certificato il 10 dicembre per sinistri-api 4.12.0»: vale per quelle versioni; se oggi ce ne sono altre lo dice. */
function Certificato({ g }: { g: Rilascio }) {
  const versioni = (g.certified ?? []).map((x) => (x.planned ? x.version : `${x.service} ${x.version}`));
  const stale = g.cert_stale ?? [];
  const by = g.certified_by ? tr("pannelli.ril.certificato_da", { by: g.certified_by }) : "";
  return (
    <div className="flex flex-col gap-0.5" data-testid="rilascio-certificato">
      <p className={`m-0 font-semibold ${stale.length ? "" : "text-ok"}`}>
        {versioni.length
          ? tr("pannelli.ril.certificato_per", { day: giorno(g.certified_at), by, versions: versioni.join(", ") })
          : tr("pannelli.ril.certificato", { day: giorno(g.certified_at), by })}
      </p>
      {stale.length > 0 && (
        <p className="m-0 text-flag">{tr("pannelli.ril.certificato_non_copre", { names: stale.join(", ") })}</p>
      )}
    </div>
  );
}

function CorpoRilascio({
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
  const testing = moduleOn(me, "testing");
  const changes = pathOn(me, "/change/calendario");
  const fuori = g.assets.flatMap((a) => a.excluded);
  const daCertificare =
    changes && canCertify && !g.change && !g.certified_at ? g.components.filter((c) => c.release_id) : [];
  const stato = statoDi(g);
  const att = attenzioni(g);
  return (
    <div className="@container/rilascio flex min-w-0 flex-col gap-5 pt-4 pb-7">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <strong>{tr("testing.qa.live")}</strong>
        {pathOn(me, "/devsecops/ambienti") && (
          <Link
            className="touch-44 max-md:inline-flex max-md:items-center"
            to="/devsecops/ambienti"
            search={{ tipo: "tutti" }}
          >
            {tr("testing.qa.compare")}
          </Link>
        )}
      </div>
      <p
        className={`m-0 text-[17px] font-semibold ${stato.tono === "ok" ? "text-ok" : ""}`}
        data-testid="stato-rilascio"
      >
        {stato.testo}
      </p>
      {g.components.flatMap((c) =>
        (c.replaced ?? []).map((x) => (
          <section
            key={c.service_id + x.environment}
            data-testid="rilascio-sostituito"
            className="flex flex-col gap-1 border-l-2 border-flag bg-sel/30 p-3 text-sm [overflow-wrap:anywhere]"
          >
            <strong>
              {tr("rilasci.desk.history", {
                service: c.service,
                version: c.to,
                current: x.version,
                env: x.environment,
                when: giorno(x.since),
              })}
            </strong>
            {x.version === c.to && <b className="text-flag">{tr("rilasci.desk.artifactChanged")}</b>}
            <span>{tr("rilasci.desk.recheck")}</span>
            <div className="flex flex-wrap gap-3">
              {c.release_id && (
                <Link
                  className="touch-44 max-md:inline-flex max-md:items-center"
                  to="/rilasci/$id"
                  params={{ id: c.release_id }}
                >
                  {tr("rilasci.desk.original")}
                </Link>
              )}
              {x.release_id && (
                <Link
                  className="touch-44 max-md:inline-flex max-md:items-center"
                  to="/rilasci/$id"
                  params={{ id: x.release_id }}
                >
                  {tr("rilasci.desk.successor")}
                </Link>
              )}
            </div>
          </section>
        )),
      )}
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
            <b>{FASE[f.key]()}</b>
            <span className="text-[13.5px] text-muted">{faseTesto(g, f)}</span>
          </li>
        ))}
      </ol>
      <div className="grid grid-cols-1 gap-x-10 gap-y-5 @min-[60rem]/rilascio:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-4">
          {g.assets.length > 0 && (
            <p className="m-0">
              {tr("pannelli.ril.asset.asset")}:{" "}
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
          <table className="tab-schede">
            <thead>
              <tr>
                <th scope="col">{tr("pannelli.ril.col.componente")}</th>
                <th scope="col">{tr("pannelli.ril.col.da")}</th>
                <th scope="col">{tr("pannelli.ril.col.a")}</th>
                <th scope="col">{tr("pannelli.ril.col.gravi")}</th>
                <th scope="col">{tr("pannelli.ril.col.prove")}</th>
              </tr>
            </thead>
            <tbody>
              {g.components.map((c) => {
                const ok = c.proofs.filter((p) => p.ok).length;
                const mancano = c.proofs.filter((p) => !p.ok);
                const installed = coverage.checks.filter(
                  ({ item }) => item.installed && item.service === c.service && item.version === c.to,
                );
                const noAcceptance =
                  installed.length > 0 &&
                  installed.every((check) => check.gate && !check.gate.accepted && !check.gate.recorded?.overridden);
                return (
                  <tr key={c.service_id}>
                    <td className="intera">
                      <NomeServizio name={c.service} app={c.application_ref} title={c.application} />
                    </td>
                    <td data-l={tr("pannelli.ril.col.da")}>
                      {c.from ? (
                        <Mono>{c.from}</Mono>
                      ) : (
                        <span className="text-muted whitespace-nowrap">{tr("pannelli.ril.prima_volta")}</span>
                      )}
                    </td>
                    <td data-l={tr("pannelli.ril.col.a")}>
                      <div>
                        {c.release_id ? (
                          <Link
                            className="touch-44 max-md:inline-flex max-md:items-center"
                            to="/rilasci/$id"
                            params={{ id: c.release_id }}
                          >
                            <Mono>{c.to}</Mono>
                          </Link>
                        ) : (
                          <Mono>{c.to}</Mono>
                        )}
                        {testing && c.application_ref && g.change && (
                          <Link
                            className="touch-44 max-md:inline-flex max-md:items-center mt-1 block text-[13px]"
                            to="/test/cicli"
                            search={{
                              app: c.application_ref,
                              change: g.change,
                              versione: c.to,
                              tipo: "accettazione",
                              stato: "all",
                            }}
                          >
                            {tr("testing.qa.uat", { version: c.to })}
                          </Link>
                        )}
                        {c.planned && (
                          <span className="block text-[13px] text-flag">
                            {tr("pannelli.ril.era_prevista", { version: c.planned })}
                          </span>
                        )}
                        {c.downgrade && (
                          <span className="block text-[13px] font-semibold text-flag" data-testid="componente-indietro">
                            {tr("pannelli.ril.indietro", { from: c.from })}
                          </span>
                        )}
                        {c.elsewhere.length > 0 && (
                          <span className="block text-[13px] text-muted">
                            {tr("pannelli.ril.gia_in", { envs: c.elsewhere.join(", ") })}
                          </span>
                        )}
                      </div>
                    </td>
                    <td data-l={tr("pannelli.ril.col.gravi")}>
                      <div>
                        <PrimaDopo before={c.before} after={c.after} />
                        {c.before !== null && c.after !== null && c.after > c.before && (
                          <span className="block text-[13px] font-semibold text-flag">
                            {tr("pannelli.ril.piu_gravi", { count: c.after - c.before })}
                          </span>
                        )}
                      </div>
                    </td>
                    <td data-l={tr("pannelli.ril.col.prove")}>
                      <div>
                        <span className={mancano.length ? "font-semibold text-flag" : "text-ok"}>
                          {tr("pannelli.ril.prove_su", { ok, total: c.proofs.length })}
                        </span>
                        {mancano.length > 0 && (
                          <span className="block text-[13px] text-muted">
                            {tr("pannelli.ril.manca", {
                              names: mancano
                                .map(
                                  (p) =>
                                    PROVA[p.key]() +
                                    (p.state === "failed" ? ` (${tr("pannelli.svi.fase.failed")})` : ""),
                                )
                                .join(", "),
                            })}
                          </span>
                        )}
                        {/* L31: con prove che mancano ma versione già installata, dice chi ha accettato di andare avanti (o che nessuno l'ha fatto). */}
                        {mancano.length > 0 && c.installed.length > 0 && (g.certified_at || noAcceptance) && (
                          <span className="block text-[13px] text-muted" data-testid="prove-accettate">
                            {g.certified_at
                              ? tr("pannelli.ril.prove_accettate", {
                                  day: giorno(g.certified_at),
                                  by: g.certified_by ? tr("pannelli.ril.certificato_da", { by: g.certified_by }) : "",
                                })
                              : tr("pannelli.ril.prove_non_accettate")}
                          </span>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
              {g.expected.map((e) => (
                <tr key={e.plan_id} data-testid="atteso">
                  <td className="intera">
                    <NomeServizio name={e.name} app={e.application_ref} title={e.application} />
                  </td>
                  <td data-l={tr("pannelli.ril.col.da")}>{e.from && <Mono>{e.from}</Mono>}</td>
                  <td data-l={tr("pannelli.ril.col.a")}>
                    <Link
                      className="touch-44 max-md:inline-flex max-md:items-center"
                      to="/rilasci/$id"
                      params={{ id: e.plan_id }}
                    >
                      <Mono>{e.version}</Mono>
                    </Link>
                  </td>
                  <td colSpan={2} className={`intera ${e.arrived ? "text-ok" : "font-semibold text-flag"}`}>
                    {tr(
                      e.installed
                        ? "pannelli.ril.gia_installata"
                        : e.arrived
                          ? "pannelli.ril.arrivata"
                          : "pannelli.ril.attesa",
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {fuori.length > 0 && (
            <p className="m-0 text-muted" data-testid="restano-fuori">
              {tr("pannelli.ril.fuori")}: {fuori.map((x) => x.name).join(", ")}.
            </p>
          )}
        </div>
        <div className="flex flex-col gap-4">
          {g.after !== null && (
            <p className="m-0">
              <PrimaDopo before={g.before} after={g.after} grande />
              <span className="block text-[13.5px] text-muted">{tr("pannelli.ril.prima_dopo")}</span>
            </p>
          )}
          {g.missing.length > 0 && (
            <div>
              <h3>{tr("pannelli.ril.che_manca")}</h3>
              <ul className="mt-2 mb-0 flex list-disc flex-col gap-1 pl-5">
                {g.missing.map((m) => (
                  <li key={m.code + m.names.join()}>{manca(m)}</li>
                ))}
              </ul>
            </div>
          )}
          {g.certified_at && <Certificato g={g} />}
          <div className="flex flex-wrap gap-2">
            {canPlan &&
              !g.done &&
              g.assets.map((a) => (
                <Link
                  key={a.id}
                  to="/rilasci"
                  search={{ pianifica: true, modifica: a.id }}
                  className="btn py-1.5 no-underline"
                  data-testid="modifica-rilascio"
                >
                  {g.assets.length > 1
                    ? tr("pannelli.ril.modifica_di", { asset: a.title })
                    : tr("pannelli.ril.modifica")}
                </Link>
              ))}
            {changes && g.change && (
              <Link
                to="/change/$numero/certificazione"
                params={{ numero: g.change }}
                className="btn py-1.5 no-underline"
              >
                {tr(g.certified_at ? "pannelli.ril.vedi_prove" : "pannelli.ril.prepara_certificazione")}
              </Link>
            )}
            {daCertificare.map((c) => (
              <CertificaVersione key={c.service_id} c={c} />
            ))}
            {moduleOn(me, "demand") && g.request && (
              <Link to="/e/$key" params={{ key: g.request.key }} className="btn py-1.5 no-underline">
                {tr("pannelli.ril.richiesta", { key: g.request.key })}
              </Link>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}

export function RilasciPannello({
  aperto,
  planning,
  filter,
  selected,
}: {
  aperto?: string;
  planning?: boolean;
  filter?: string;
  selected?: string;
}) {
  const q = useQuery({ queryKey: ["pannelli", "rilasci"], queryFn: () => pannelliApi.rilasci(), enabled: !planning });
  const d = planning ? undefined : q.data;
  const [filterGroups, setFilter] = useState("");
  const needle = filterGroups.trim().toLowerCase();
  const groups = (d?.groups ?? []).filter(
    (g) =>
      !needle ||
      [g.title, g.change, ...g.components.flatMap((c) => [c.service, c.to])].join(" ").toLowerCase().includes(needle),
  );
  const page = usePages(
    groups,
    JSON.stringify([needle, aperto]),
    15,
    groups.findIndex((g) => g.key === aperto),
  );
  const planPage = usePages(d?.plans ?? [], "", 12);
  const checks = page.items.map(releaseChecks);
  const gates = useGateRilascio(checks.flat());
  const coverage = checks.map((items) => gateCoverage(items, gates));
  const me = useMe().data;
  const canCreateChange = useCanCreateChange();
  return (
    <Pannello rilasci aiuto={tr("pannelli.ril.intro")} title={tr("pannelli.rilasci")} testid="pannello-rilasci">
      {d && (
        <DeliveryGuide
          plan={<BottonePianifica canPlan={d.can_plan} />}
          change={
            canCreateChange && (
              <Link
                to="/change/calendario"
                search={{ nuovo: true }}
                className="btn touch-44 no-underline"
                data-testid="nuovo-change"
              >
                {tr("change.nuovo.apri")}
              </Link>
            )
          }
        />
      )}
      <div className="mb-2 flex flex-wrap items-center gap-2 border-b border-hair pb-3">
        <Link
          className="btn no-underline aria-[current=page]:bg-sel"
          aria-current={planning ? "page" : undefined}
          to="/rilasci"
          search={{ vista: "pianificazione" }}
        >
          {tr("rilasci.scope.plan")}
        </Link>
        <Link
          className="btn no-underline aria-[current=page]:bg-sel"
          aria-current={!planning ? "page" : undefined}
          to="/rilasci"
        >
          {tr("rilasci.scope.active")}
        </Link>
        {pathOn(me, "/change/cab") && (
          <Link className="btn no-underline" to="/change/cab">
            {tr("rilasci.desk.cab")}
          </Link>
        )}
        <Link className="btn no-underline" to="/rilasci" search={{ elenco: true }}>
          {tr("scala.allReleases")}
        </Link>
        <Link className="btn no-underline" to="/rilasci" search={{ elenco: true, stato: "production" }}>
          {tr("rilasci.scope.history")}
        </Link>
      </div>
      {planning ? (
        <PlanOverview filter={filter} selected={selected} />
      ) : (
        <>
          <ErrorNote error={q.error} />
          {q.isPending && <Loading rows={5} />}
          {d && (
            <>
              <div className="flex flex-col border-t-2 border-rule">
                {d.groups.length === 0 && (
                  <p className="mt-4 mb-0 max-w-[70ch] text-muted" data-testid="rilasci-vuoto">
                    {tr("pannelli.ril.vuoto")}{" "}
                    <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link>
                  </p>
                )}
                {(d.truncated || d.groups.length > 15) && (
                  <div className="flex flex-wrap items-center gap-2 py-2">
                    <input
                      type="search"
                      className="field max-w-md"
                      placeholder={tr("scala.groups")}
                      aria-label={tr("scala.groups")}
                      value={filterGroups}
                      onChange={(e) => setFilter(e.target.value)}
                    />
                    {page.controls}
                    <Link to="/rilasci" search={{ elenco: true, q: filterGroups.trim() || undefined }}>
                      {tr("scala.findAll")}
                    </Link>
                    {!groups.length && <p role="status">{tr("scala.empty")}</p>}
                  </div>
                )}
                {page.items.map((g, i) => (
                  <details
                    key={g.key}
                    className="border-b border-rule"
                    open={aperto ? aperto === g.key : i === 0 && groups.length <= 15}
                    data-testid="rilascio"
                  >
                    <summary className="flex cursor-pointer flex-wrap items-baseline gap-x-4 gap-y-1 py-3.5">
                      <h2 className="apribile [overflow-wrap:anywhere]">{g.title}</h2>
                      <span className="text-muted">
                        {g.expected.length > 0
                          ? tr("pannelli.ril.pronti_su", pronti(g))
                          : tr("pannelli.ril.componenti", { count: g.components.length })}
                        , <b className={statoDi(g).tono === "ok" ? "text-ok" : "text-fg"}>{statoDi(g).breve}</b>
                      </span>
                      <StatoGate coverage={coverage[i]} />
                      <span className="md:ml-auto">
                        {g.change ? (
                          <>
                            {tr("pannelli.ril.change")} <Mono>{g.change}</Mono>
                            {g.provisional && <b className="ml-1.5 text-flag">{tr("pannelli.ril.provvisorio")}</b>}
                          </>
                        ) : (
                          <span className="text-muted">{tr("pannelli.ril.senza_change")}</span>
                        )}
                      </span>
                    </summary>
                    <CorpoRilascio g={g} canCertify={d.can_certify} canPlan={d.can_plan} coverage={coverage[i]} />
                  </details>
                ))}
                {d.truncated && <p className="mt-3 mb-0 text-[13.5px] text-flag">{tr("pannelli.troncato")}</p>}
              </div>
              {d.plans.length > 0 && (
                <Sezione title={tr("pannelli.ril.piani")} note={tr("pannelli.ril.piani.nota")}>
                  <ul className="m-0 list-none p-0">
                    {d.plans.length > 12 && <li className="py-2">{planPage.controls}</li>}
                    {planPage.items.map((p) => (
                      <li key={p.id} className="flex flex-wrap items-baseline gap-x-4 border-b border-hair py-2.5">
                        <Link
                          className="touch-44 max-md:inline-flex max-md:items-center font-semibold"
                          to="/rilasci/$id"
                          params={{ id: p.id }}
                        >
                          {releaseName(p.application ?? p.space ?? "", p.version)}
                        </Link>
                        <span className="text-muted">
                          {[
                            p.environment,
                            p.planned_for
                              ? tr("pannelli.previsto", { day: giorno(p.planned_for) })
                              : tr("pannelli.ril.senza_data"),
                          ]
                            .filter(Boolean)
                            .join(", ")}
                        </span>
                      </li>
                    ))}
                  </ul>
                </Sezione>
              )}
              {d.unreleased.length > 0 && (
                <Sezione title={tr("pannelli.ril.fermo")} note={tr("pannelli.ril.fermo.nota")} testid="non-rilasciato">
                  <table className="tab-schede">
                    <thead>
                      <tr>
                        <th scope="col" className="w-[40%]">
                          {tr("pannelli.col.applicazione")}
                        </th>
                        <th scope="col">{tr("pannelli.ril.fermo.versione")}</th>
                        <th scope="col">{tr("pannelli.ril.fermo.commit")}</th>
                        <th scope="col">
                          <span className="sr-only">{tr("pannelli.col.azione")}</span>
                        </th>
                      </tr>
                    </thead>
                    <tbody>
                      {d.unreleased.map((u) => (
                        <tr key={u.service_id}>
                          <td className="intera">
                            <NomeServizio name={u.service} app={u.application_ref} />
                          </td>
                          <td data-l={tr("pannelli.ril.fermo.versione")}>
                            <div>
                              <Mono>{u.version}</Mono>{" "}
                              <span className="text-[13px] text-muted">
                                {tr("pannelli.ril.fermo.del", { day: giorno(u.since) })}
                              </span>
                            </div>
                          </td>
                          <td data-l={tr("pannelli.ril.fermo.commit")} className="tabular">
                            {u.commits}
                          </td>
                          <td className="fai">
                            <Azione r={{ kind: "prepare_release", service: u.service_id }} />
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </Sezione>
              )}
              {pathOn(me, "/change/calendario") && (
                <Sezione
                  title={tr("pannelli.ril.certificazioni")}
                  note={tr("pannelli.ril.certificazioni.nota")}
                  testid="certificazioni"
                >
                  {d.certifications.length === 0 ? (
                    <p className="mt-4 mb-0 text-muted">{tr("pannelli.ril.certificazioni.vuoto")}</p>
                  ) : (
                    <table className="tab-schede">
                      <thead>
                        <tr>
                          <th scope="col" className="w-[50%]">
                            {tr("pannelli.ril.certificazioni.versioni")}
                          </th>
                          <th scope="col">{tr("pannelli.ril.certificazioni.quando")}</th>
                          <th scope="col">{tr("pannelli.ril.change")}</th>
                          <th scope="col">
                            <span className="sr-only">{tr("pannelli.col.azione")}</span>
                          </th>
                        </tr>
                      </thead>
                      <tbody>
                        {d.certifications.map((c) => (
                          <tr key={c.change + c.version}>
                            <td className="intera">
                              {c.components.map((x, i) => (
                                <span key={x.service + x.version}>
                                  {i > 0 && ", "}
                                  {x.planned ? (
                                    <>
                                      <b>{releaseName(x.service, x.version)}</b>{" "}
                                      <span className="text-muted">
                                        {tr("pannelli.ril.certificazioni.pianificata")}
                                      </span>
                                    </>
                                  ) : (
                                    <>
                                      <b>{x.service}</b> <Mono>{x.version}</Mono>
                                    </>
                                  )}
                                </span>
                              ))}
                            </td>
                            <td data-l={tr("pannelli.ril.certificazioni.quando")}>
                              <div>
                                {giorno(c.at)}
                                {c.by && <span className="block text-[13px] text-muted">{c.by}</span>}
                              </div>
                            </td>
                            <td data-l={tr("pannelli.ril.change")}>
                              {c.own_version ? (
                                <span className="text-muted">{tr("pannelli.ril.senza_change")}</span>
                              ) : (
                                <div>
                                  <Mono>{c.change}</Mono>
                                  {c.title && <span className="block text-[13px] text-muted">{c.title}</span>}
                                </div>
                              )}
                            </td>
                            <td className="fai">
                              <Link
                                to="/change/$numero/certificazione"
                                params={{ numero: c.change }}
                                search={{ versione: c.version }}
                                className="btn py-1.5 no-underline"
                              >
                                {tr("pannelli.ril.vedi_prove")}
                              </Link>
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  )}
                </Sezione>
              )}
              <p className="m-0 flex flex-wrap gap-x-5 gap-y-1.5">
                <Link
                  to="/rilasci"
                  search={{ elenco: true }}
                  className="touch-44 max-md:inline-flex max-md:items-center"
                  data-testid="tutti-i-rilasci"
                >
                  {tr("pannelli.ril.tutti")}
                </Link>
                <Link className="touch-44 max-md:inline-flex max-md:items-center" to="/devsecops/metriche">
                  {tr("shell.nav.metrics")}
                </Link>
              </p>
            </>
          )}
        </>
      )}
    </Pannello>
  );
}
