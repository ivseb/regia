import { useState } from "react";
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
import { GateDelRilascio, bloccato, useGateRilascio } from "../GateRilascio";
import type { ReleaseGate } from "../../gateApi";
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

/** Chi è già installato in produzione e chi no: i nomi dei componenti, non degli ambienti. */
function installazione(g: Rilascio): { fatti: string[]; mancano: string[] } {
  const fatti = g.components.filter((c) => c.installed.length > 0).map((c) => c.service);
  const mancano = [...g.components.filter((c) => c.installed.length === 0).map((c) => c.service), ...g.expected.filter((e) => !e.installed).map((e) => e.name)];
  return { fatti, mancano };
}

type Stato = { testo: string; breve: string; tono: "ok" | "flag" | "muted" };

/** Lo stato del rilascio, uno solo: è ciò che si legge per primo. */
function statoDi(g: Rilascio): Stato {
  const fase = (k: Rilascio["phases"][number]["key"]) => g.phases.find((f) => f.key === k);
  const { fatti, mancano } = installazione(g);
  if (g.done) return { testo: tr("pannelli.ril.stato.fatto"), breve: tr("pannelli.ril.stato.fatto.breve"), tono: "ok" };
  if ((fase("installed")?.done ?? 0) > 0) return { testo: tr("pannelli.ril.stato.parte", { fatti: fatti.join(", "), mancano: mancano.join(", ") }), breve: tr("pannelli.ril.stato.parte.breve"), tono: "flag" };
  if ((fase("prepared")?.done ?? 0) < 1) return { testo: tr("pannelli.ril.stato.preparazione", pronti(g)), breve: tr("pannelli.ril.stato.preparazione.breve"), tono: "muted" };
  const app = fase("approved");
  if (app && app.done < 1) return { testo: tr("pannelli.ril.stato.approvare"), breve: tr("pannelli.ril.stato.approvare.breve"), tono: "flag" };
  return { testo: tr("pannelli.ril.stato.installare"), breve: tr("pannelli.ril.stato.installare.breve"), tono: "flag" };
}

/** Ciò che chiede attenzione anche se il resto va bene: ritorni indietro di versione, vulnerabilità gravi in più. */
function attenzioni(g: Rilascio): string[] {
  const out: string[] = [];
  const indietro = g.components.filter((c) => c.downgrade);
  if (indietro.length > 0) out.push(tr("pannelli.ril.att.indietro", { names: indietro.map((c) => `${c.service} (${c.from} → ${c.to})`).join(", "), count: indietro.length }));
  const piu = g.components.filter((c) => c.before !== null && c.after !== null && c.after > c.before);
  if (piu.length > 0) out.push(tr("pannelli.ril.att.gravi", { names: piu.map((c) => `${c.service} (${c.before} → ${c.after})`).join(", "), count: piu.length }));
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
  return <span className={`tabular ${grande ? `text-[26px] leading-tight font-bold ${tono}` : ""}`}>{before !== null && <>{before} → </>}<b className={tono}>{after}</b></span>;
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
      <button type="button" className="btn py-1.5" disabled={m.isPending} onClick={() => m.mutate()} data-testid="certifica-versione">{tr("pannelli.ril.certifica", { service: c.service, version: c.to })}</button>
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
      <p className={`m-0 font-semibold ${stale.length ? "" : "text-ok"}`}>{versioni.length ? tr("pannelli.ril.certificato_per", { day: giorno(g.certified_at), by, versions: versioni.join(", ") }) : tr("pannelli.ril.certificato", { day: giorno(g.certified_at), by })}</p>
      {stale.length > 0 && <p className="m-0 text-flag">{tr("pannelli.ril.certificato_non_copre", { names: stale.join(", ") })}</p>}
    </div>
  );
}

/** Le risposte del gate che riguardano le versioni di questo rilascio. */
function gateDi(g: Rilascio, all: ReleaseGate[] | undefined): ReleaseGate[] {
  const mine = new Set(g.components.filter((c) => c.application_ref).map((c) => `${c.application_ref!.toLowerCase()}|${c.to.toLowerCase()}`));
  return (all ?? []).filter((x) => mine.has(`${x.application.key.toLowerCase()}|${x.version.toLowerCase()}`) || (x.application.code && mine.has(`${x.application.code.toLowerCase()}|${x.version.toLowerCase()}`)));
}

function CorpoRilascio({ g, canCertify, canPlan, gates, canConfigure }: { g: Rilascio; canCertify: boolean; canPlan: boolean; gates: ReleaseGate[]; canConfigure: boolean }) {
  const fuori = g.assets.flatMap((a) => a.excluded);
  const daCertificare = canCertify && !g.change && !g.certified_at ? g.components.filter((c) => c.release_id) : [];
  const stato = statoDi(g);
  const att = attenzioni(g);
  return (
    <div className="@container/rilascio flex min-w-0 flex-col gap-5 pt-4 pb-7">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <strong>{tr("testing.qa.live")}</strong>
        <Link to="/devsecops/ambienti" search={{tipo:"tutti"}}>{tr("testing.qa.compare")}</Link>
      </div>
      <p className={`m-0 text-[17px] font-semibold ${stato.tono === "ok" ? "text-ok" : ""}`} data-testid="stato-rilascio">{stato.testo}</p>
      <GateDelRilascio gates={gates} canConfigure={canConfigure} showApp={g.components.length > 1} />
      {att.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-1 border-l-2 border-flag pl-3 text-flag" data-testid="rilascio-attenzione">
          {att.map((a) => <li key={a}>{a}</li>)}
        </ul>
      )}
      <ol className="m-0 grid list-none grid-cols-1 gap-1.5 p-0 md:grid-cols-3">
        {g.phases.map((f) => (
          <li key={f.key} className={`flex flex-col border-t-4 pt-2 pr-3 ${f.done >= 1 ? "border-ok" : f.done > 0 ? "border-flag" : "border-hair"}`}>
            <b>{FASE[f.key]()}</b>
            <span className="text-[13.5px] text-muted">{faseTesto(g, f)}</span>
          </li>
        ))}
      </ol>
      <div className="grid grid-cols-1 gap-x-10 gap-y-5 @min-[60rem]/rilascio:grid-cols-[minmax(0,1.9fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-4">
        {g.assets.length > 0 && <p className="m-0">{tr("pannelli.ril.asset.asset")}: {g.assets.map((a, i) => <span key={a.id}>{i > 0 && ", "}<Link to="/e/$key" params={{ key: a.key }} className="font-semibold">{a.title}</Link></span>)}</p>}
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
              return (
                <tr key={c.service_id}>
                  <td className="intera"><NomeServizio name={c.service} app={c.application_ref} title={c.application} /></td>
                  <td data-l={tr("pannelli.ril.col.da")}>{c.from ? <Mono>{c.from}</Mono> : <span className="text-muted whitespace-nowrap">{tr("pannelli.ril.prima_volta")}</span>}</td>
                  <td data-l={tr("pannelli.ril.col.a")}>
                    <div>
                      {c.release_id ? <Link to="/rilasci/$id" params={{ id: c.release_id }}><Mono>{c.to}</Mono></Link> : <Mono>{c.to}</Mono>}
                      {c.application_ref && g.change && <Link className="mt-1 block text-[13px]" to="/test/cicli" search={{app:c.application_ref,change:g.change,versione:c.to,tipo:"accettazione",stato:"all"}}>{tr("testing.qa.uat",{version:c.to})}</Link>}
                      {c.planned && <span className="block text-[13px] text-flag">{tr("pannelli.ril.era_prevista", { version: c.planned })}</span>}
                      {c.downgrade && <span className="block text-[13px] font-semibold text-flag" data-testid="componente-indietro">{tr("pannelli.ril.indietro", { from: c.from })}</span>}
                      {c.elsewhere.length > 0 && <span className="block text-[13px] text-muted">{tr("pannelli.ril.gia_in", { envs: c.elsewhere.join(", ") })}</span>}
                    </div>
                  </td>
                  <td data-l={tr("pannelli.ril.col.gravi")}>
                    <div>
                      <PrimaDopo before={c.before} after={c.after} />
                      {c.before !== null && c.after !== null && c.after > c.before && <span className="block text-[13px] font-semibold text-flag">{tr("pannelli.ril.piu_gravi", { count: c.after - c.before })}</span>}
                    </div>
                  </td>
                  <td data-l={tr("pannelli.ril.col.prove")}>
                    <div>
                      <span className={mancano.length ? "font-semibold text-flag" : "text-ok"}>{tr("pannelli.ril.prove_su", { ok, total: c.proofs.length })}</span>
                      {mancano.length > 0 && <span className="block text-[13px] text-muted">{tr("pannelli.ril.manca", { names: mancano.map((p) => PROVA[p.key]() + (p.state === "failed" ? ` (${tr("pannelli.svi.fase.failed")})` : "")).join(", ") })}</span>}
                      {/* L31: con prove che mancano ma versione già installata, dice chi ha accettato di andare avanti (o che nessuno l'ha fatto). */}
                      {mancano.length > 0 && c.installed.length > 0 && (g.certified_at || !gates.some((x) => x.accepted)) && (
                        <span className="block text-[13px] text-muted" data-testid="prove-accettate">
                          {g.certified_at ? tr("pannelli.ril.prove_accettate", { day: giorno(g.certified_at), by: g.certified_by ? tr("pannelli.ril.certificato_da", { by: g.certified_by }) : "" }) : tr("pannelli.ril.prove_non_accettate")}
                        </span>
                      )}
                    </div>
                  </td>
                </tr>
              );
            })}
            {g.expected.map((e) => (
              <tr key={e.plan_id} data-testid="atteso">
                <td className="intera"><NomeServizio name={e.name} app={e.application_ref} title={e.application} /></td>
                <td data-l={tr("pannelli.ril.col.da")}>{e.from && <Mono>{e.from}</Mono>}</td>
                <td data-l={tr("pannelli.ril.col.a")}><Link to="/rilasci/$id" params={{ id: e.plan_id }}><Mono>{e.version}</Mono></Link></td>
                <td colSpan={2} className={`intera ${e.arrived ? "text-ok" : "font-semibold text-flag"}`}>{tr(e.installed ? "pannelli.ril.gia_installata" : e.arrived ? "pannelli.ril.arrivata" : "pannelli.ril.attesa")}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {fuori.length > 0 && <p className="m-0 text-muted" data-testid="restano-fuori">{tr("pannelli.ril.fuori")}: {fuori.map((x) => x.name).join(", ")}.</p>}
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
              <ul className="mt-2 mb-0 flex list-disc flex-col gap-1 pl-5">{g.missing.map((m) => <li key={m.code + m.names.join()}>{manca(m)}</li>)}</ul>
            </div>
          )}
          {g.certified_at && <Certificato g={g} />}
          <div className="flex flex-wrap gap-2">
            {canPlan && !g.done && g.assets.map((a) => <Link key={a.id} to="/rilasci" search={{ pianifica: true, modifica: a.id }} className="btn py-1.5 no-underline" data-testid="modifica-rilascio">{g.assets.length > 1 ? tr("pannelli.ril.modifica_di", { asset: a.title }) : tr("pannelli.ril.modifica")}</Link>)}
            {g.change && <Link to="/change/$numero/certificazione" params={{ numero: g.change }} className="btn py-1.5 no-underline">{tr(g.certified_at ? "pannelli.ril.vedi_prove" : "pannelli.ril.prepara_certificazione")}</Link>}
            {daCertificare.map((c) => <CertificaVersione key={c.service_id} c={c} />)}
            {g.request && <Link to="/e/$key" params={{ key: g.request.key }} className="btn py-1.5 no-underline">{tr("pannelli.ril.richiesta", { key: g.request.key })}</Link>}
          </div>
        </div>
      </div>
    </div>
  );
}

export function RilasciPannello({ aperto }: { aperto?: string }) {
  const [planning,show]=useState(false);
  const q = useQuery({ queryKey: ["pannelli", "rilasci"], queryFn: () => pannelliApi.rilasci() });
  const d = q.data;
  // Che cosa dice il gate di produzione di ogni versione (una sola chiamata per tutto il pannello).
  const gate = useGateRilascio(
    (d?.groups ?? []).flatMap((g) =>
      g.components.filter((c) => c.application_ref).map((c) => ({ application: c.application_ref!, version: c.to, change: g.change || undefined, environment: c.installed[0] ?? c.waiting[0] ?? undefined, installed: c.installed.length > 0 })),
    ),
    !!d,
  );
  const canCreateChange = useCanCreateChange();
  return (
    <Pannello
      rilasci
      aiuto={tr("pannelli.ril.intro")}
      title={tr("pannelli.rilasci")}
      testid="pannello-rilasci"
      actions={
        d && (
          <span className="flex flex-wrap items-start gap-2">
            {/* «Nuovo change» si scrive nel calendario dei change, dove il change ha la sua finestra. */}
            {canCreateChange && <Link to="/change/calendario" search={{ nuovo: true }} className="btn touch-44 no-underline" data-testid="nuovo-change">{tr("change.nuovo.apri")}</Link>}
            <BottonePianifica canPlan={d.can_plan} />
          </span>
        )
      }
    >
      <div className="mb-2 flex flex-wrap items-center gap-2 border-b border-hair pb-3">
        <button className="btn aria-pressed:bg-sel aria-pressed:border-accent" aria-pressed={planning} onClick={()=>show(true)}>{tr("rilasci.scope.plan")}</button>
        <button className="btn aria-pressed:bg-sel aria-pressed:border-accent" aria-pressed={!planning} onClick={()=>show(false)}>{tr("rilasci.scope.active")}</button>
        <Link className="btn no-underline" to="/rilasci" search={{elenco:true,stato:"production"}}>{tr("rilasci.scope.history")}</Link>
      </div>
      {planning?<PlanOverview/>:<>
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={5} />}
      {d && (
        <>
          <div className="flex flex-col border-t-2 border-rule">
            {d.groups.length === 0 && <p className="mt-4 mb-0 max-w-[70ch] text-muted" data-testid="rilasci-vuoto">{tr("pannelli.ril.vuoto")} <Link to="/configurazione/collegamenti">{tr("pannelli.come_si_collega")}</Link></p>}
            {d.groups.map((g, i) => (
              <details key={g.key} className="border-b border-rule" open={aperto ? aperto === g.key : i === 0} data-testid="rilascio">
                <summary className="flex cursor-pointer flex-wrap items-baseline gap-x-4 gap-y-1 py-3.5">
                  <h2 className="apribile [overflow-wrap:anywhere]">{g.title}</h2>
                  <span className="text-muted">{g.expected.length > 0 ? tr("pannelli.ril.pronti_su", pronti(g)) : tr("pannelli.ril.componenti", { count: g.components.length })}, <b className={statoDi(g).tono === "ok" ? "text-ok" : "text-fg"}>{statoDi(g).breve}</b>
                    {bloccato(gateDi(g, gate.data?.items)) && <>, <b className="text-flag" data-testid="rilascio-bloccato-gate">{tr("rilasci.gate.tag")}</b></>}
                  </span>
                  <span className="md:ml-auto">
                    {g.change ? <>{tr("pannelli.ril.change")} <Mono>{g.change}</Mono>{g.provisional && <b className="ml-1.5 text-flag">{tr("pannelli.ril.provvisorio")}</b>}</> : <span className="text-muted">{tr("pannelli.ril.senza_change")}</span>}
                  </span>
                </summary>
                <CorpoRilascio g={g} canCertify={d.can_certify} canPlan={d.can_plan} gates={gateDi(g, gate.data?.items)} canConfigure={!!gate.data?.can_configure} />
              </details>
            ))}
            {d.truncated && <p className="mt-3 mb-0 text-[13.5px] text-flag">{tr("pannelli.troncato")}</p>}
          </div>
          {d.plans.length > 0 && (
            <Sezione title={tr("pannelli.ril.piani")} note={tr("pannelli.ril.piani.nota")}>
              <ul className="m-0 list-none p-0">
                {d.plans.map((p) => (
                  <li key={p.id} className="flex flex-wrap items-baseline gap-x-4 border-b border-hair py-2.5">
                    <Link to="/rilasci/$id" params={{ id: p.id }} className="font-semibold">{releaseName(p.application ?? p.space ?? "", p.version)}</Link>
                    <span className="text-muted">{[p.environment, p.planned_for ? tr("pannelli.previsto", { day: giorno(p.planned_for) }) : tr("pannelli.ril.senza_data")].filter(Boolean).join(", ")}</span>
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
                    <th scope="col" className="w-[40%]">{tr("pannelli.col.applicazione")}</th>
                    <th scope="col">{tr("pannelli.ril.fermo.versione")}</th>
                    <th scope="col">{tr("pannelli.ril.fermo.commit")}</th>
                    <th scope="col"><span className="sr-only">{tr("pannelli.col.azione")}</span></th>
                  </tr>
                </thead>
                <tbody>
                  {d.unreleased.map((u) => (
                    <tr key={u.service_id}>
                      <td className="intera"><NomeServizio name={u.service} app={u.application_ref} /></td>
                      <td data-l={tr("pannelli.ril.fermo.versione")}><div><Mono>{u.version}</Mono> <span className="text-[13px] text-muted">{tr("pannelli.ril.fermo.del", { day: giorno(u.since) })}</span></div></td>
                      <td data-l={tr("pannelli.ril.fermo.commit")} className="tabular">{u.commits}</td>
                      <td className="fai"><Azione r={{ kind: "prepare_release", service: u.service_id }} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </Sezione>
          )}
          <Sezione title={tr("pannelli.ril.certificazioni")} note={tr("pannelli.ril.certificazioni.nota")} testid="certificazioni">
            {d.certifications.length === 0 ? (
              <p className="mt-4 mb-0 text-muted">{tr("pannelli.ril.certificazioni.vuoto")}</p>
            ) : (
              <table className="tab-schede">
                <thead>
                  <tr>
                    <th scope="col" className="w-[50%]">{tr("pannelli.ril.certificazioni.versioni")}</th>
                    <th scope="col">{tr("pannelli.ril.certificazioni.quando")}</th>
                    <th scope="col">{tr("pannelli.ril.change")}</th>
                    <th scope="col"><span className="sr-only">{tr("pannelli.col.azione")}</span></th>
                  </tr>
                </thead>
                <tbody>
                  {d.certifications.map((c) => (
                    <tr key={c.change + c.version}>
                      <td className="intera">{c.components.map((x, i) => <span key={x.service + x.version}>{i > 0 && ", "}{x.planned ? <><b>{releaseName(x.service, x.version)}</b> <span className="text-muted">{tr("pannelli.ril.certificazioni.pianificata")}</span></> : <><b>{x.service}</b> <Mono>{x.version}</Mono></>}</span>)}</td>
                      <td data-l={tr("pannelli.ril.certificazioni.quando")}><div>{giorno(c.at)}{c.by && <span className="block text-[13px] text-muted">{c.by}</span>}</div></td>
                      <td data-l={tr("pannelli.ril.change")}>{c.own_version ? <span className="text-muted">{tr("pannelli.ril.senza_change")}</span> : <div><Mono>{c.change}</Mono>{c.title && <span className="block text-[13px] text-muted">{c.title}</span>}</div>}</td>
                      <td className="fai"><Link to="/change/$numero/certificazione" params={{ numero: c.change }} search={{ versione: c.version }} className="btn py-1.5 no-underline">{tr("pannelli.ril.vedi_prove")}</Link></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </Sezione>
          <p className="m-0 flex flex-wrap gap-x-5 gap-y-1.5">
            <Link to="/rilasci" search={{ elenco: true }} data-testid="tutti-i-rilasci">{tr("pannelli.ril.tutti")}</Link>
            <Link to="/devsecops/metriche">{tr("shell.nav.metrics")}</Link>
          </p>
        </>
      )}
    </>}
    </Pannello>
  );
}
