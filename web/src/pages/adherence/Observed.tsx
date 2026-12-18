import { useFilteredPages } from "../../components/Pages";
// «Cosa fanno oggi le pipeline» in /devsecops/aderenza: prima il colpo d'occhio (una riga per
// servizio, una colonna per famiglia di controlli), poi, richiudibili, ogni controllo riportato
// servizio per servizio e tutti i nomi dei job così come arrivano. La guida in testa dice a cosa
// serve la pagina quando la politica non c'è ancora.
import { Link, useNavigate } from "@tanstack/react-router";
import {
  MODE_NAME,
  PREFILL_KEY,
  type ObservedCheck,
  type ObservedControl,
  type ObservedFamily,
  type ObservedPipelines,
  type ObservedService,
} from "../../policyApi";
import { SectionTitle, ago } from "../../ui";
import { tr } from "../../i18n/core";
import type { Key } from "../../i18n/core";

const OUTCOME: Record<string, () => string> = {
  passed: () => tr("adherence.osservata.esito.passed"),
  failed: () => tr("adherence.osservata.esito.failed"),
  skipped: () => tr("adherence.osservata.esito.skipped"),
  not_run: () => tr("adherence.osservata.esito.not_run"),
};

const FAMILY: Record<string, Key> = {
  build: "adherence.famiglia.build",
  test: "adherence.famiglia.test",
  quality: "adherence.famiglia.quality",
  vuln: "adherence.famiglia.vuln",
  sbom: "adherence.famiglia.sbom",
  deploy: "adherence.famiglia.deploy",
  updates: "adherence.famiglia.updates",
  other: "adherence.famiglia.other",
};
const familyName = (k: string) => (FAMILY[k] ? tr(FAMILY[k]) : k);

function useCreateFromObserved(obs: ObservedPipelines) {
  const navigate = useNavigate();
  return () => {
    sessionStorage.setItem(PREFILL_KEY, JSON.stringify(obs.draft));
    void navigate({ to: "/configurazione/devsecops/politica", search: { tab: "matrice" } });
  };
}

/** In testa alla pagina senza politica: a cosa serve e i tre passi. */
export function AderenzaGuida({ obs }: { obs: ObservedPipelines | null | undefined }) {
  return (
    <section
      className="flex max-w-3xl flex-col gap-3 border-l-[3px] border-accent bg-sel/40 px-4 py-3"
      aria-label={tr("adherence.guida.titolo")}
      data-testid="aderenza-guida"
    >
      <h2 className="m-0 text-[16px] font-bold">{tr("adherence.guida.titolo")}</h2>
      <p className="m-0">{tr("adherence.guida.cosa")}</p>
      <ol className="m-0 flex list-decimal flex-col gap-1 pl-5 text-[13.5px]">
        <li>{tr("adherence.guida.passo1")}</li>
        <li>{tr("adherence.guida.passo2")}</li>
        <li>{tr("adherence.guida.passo3")}</li>
      </ol>
      {obs && <CreaPolitica obs={obs} configured={false} />}
      <p className="m-0 text-[12.5px] text-muted" data-testid="aderenza-rimando-pipeline">
        {tr("context.pipeline.aderenza_rimando")}
      </p>
    </section>
  );
}

function CreaPolitica({ obs, configured }: { obs: ObservedPipelines; configured: boolean }) {
  const create = useCreateFromObserved(obs);
  if (obs.services.length === 0) return null;
  if (!obs.can_configure)
    return <p className="m-0 text-[12.5px] text-muted">{tr("adherence.osservata.solo_chi_configura")}</p>;
  return (
    <div className="flex flex-col gap-1.5">
      <button
        type="button"
        className="btn btn-primary min-h-[44px] self-start md:min-h-0"
        onClick={create}
        data-testid="crea-politica-da-osservato"
      >
        {configured ? tr("adherence.osservata.aggiorna") : tr("adherence.osservata.crea")}
      </button>
      <p className="m-0 text-[12.5px] text-muted">
        {configured ? tr("adherence.osservata.aggiorna_aiuto") : tr("adherence.osservata.crea_aiuto")}
      </p>
    </div>
  );
}

/** L'esito di una famiglia: il segno e la parola, mai il solo colore. */
function Esito({ f }: { f: ObservedFamily }) {
  const detail = f.artifact
    ? tr("adherence.matrice.da_dato")
    : f.checks > 0
      ? tr("adherence.matrice.controlli_n", { count: f.checks })
      : tr("adherence.matrice.nessuno");
  if (f.outcome === "failed")
    return (
      <span className="font-semibold text-danger" title={detail}>
        ✕ {tr("adherence.osservata.esito.failed")}
      </span>
    );
  if (f.outcome === "passed")
    return (
      <span className="text-ok" title={detail}>
        ✓ <span className="sr-only">{tr("adherence.matrice.si")}</span>
      </span>
    );
  if (f.outcome === "skipped")
    return (
      <span className="text-muted" title={detail}>
        {tr("adherence.osservata.esito.skipped")}
      </span>
    );
  return (
    <span className="text-muted" title={detail}>
      — <span className="sr-only">{tr("adherence.matrice.nessuno")}</span>
    </span>
  );
}

function ServiceName({ s }: { s: ObservedService }) {
  return (
    <span className="flex min-w-0 flex-col">
      <span className="font-medium break-words">{s.name}</span>
      {s.application && s.application_key && s.application !== s.name && (
        <Link
          to="/e/$key"
          params={{ key: s.application_key }}
          search={{ scheda: "produzione" }}
          className="text-[12px]"
        >
          {s.application}
        </Link>
      )}
    </span>
  );
}

function UltimaEsecuzione({ s }: { s: ObservedService }) {
  if (!s.last_run) return <span className="text-muted">{tr("adherence.matrice.mai_eseguita")}</span>;
  const failed = s.last_run.verdict === "failed";
  return (
    <span className={failed ? "text-danger" : "text-muted"}>
      {ago(s.last_run.at)}
      {s.last_run.verdict === "passed" || failed
        ? ` · ${tr(`adherence.osservata.verdetto.${s.last_run.verdict as "passed" | "failed"}`)}`
        : ""}
    </span>
  );
}

/** Il colpo d'occhio: una riga per servizio, una colonna per famiglia. Sotto md, una scheda per servizio. */
function Matrice({ obs }: { obs: ObservedPipelines }) {
  const cols = obs.families ?? [];
  return (
    <>
      <div className="hidden md:block">
        <table className="w-full border-collapse text-[13px]" data-testid="aderenza-matrice">
          <thead>
            <tr className="border-b-2 border-rule text-left align-bottom">
              <th scope="col" className="py-1.5 pr-3 text-[12px] font-semibold text-muted">
                {tr("adherence.matrice.servizio")}
              </th>
              {cols.map((k) => (
                <th key={k} scope="col" className="px-2 py-1.5 text-[12px] font-semibold text-muted">
                  {familyName(k)}
                </th>
              ))}
              <th scope="col" className="py-1.5 pl-3 text-[12px] font-semibold text-muted">
                {tr("adherence.matrice.ultima")}
              </th>
            </tr>
          </thead>
          <tbody>
            {obs.services.map((s) => (
              <tr key={s.id} className="border-b border-hair align-top" data-testid="aderenza-matrice-riga">
                <th scope="row" className="py-2 pr-3 text-left font-normal">
                  <ServiceName s={s} />
                </th>
                {(s.families ?? []).map((f) => (
                  <td key={f.key} className="px-2 py-2 whitespace-nowrap">
                    <Esito f={f} />
                  </td>
                ))}
                <td className="py-2 pl-3 text-[12.5px] whitespace-nowrap">
                  <UltimaEsecuzione s={s} />
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <ul className="m-0 flex list-none flex-col p-0 md:hidden" data-testid="aderenza-matrice-schede">
        {obs.services.map((s) => {
          const fams = s.families ?? [];
          const missing = fams.filter((f) => !f.outcome).map((f) => familyName(f.key));
          return (
            <li key={s.id} className="flex flex-col gap-1 border-t border-hair py-2.5">
              <ServiceName s={s} />
              <ul className="m-0 flex list-none flex-wrap gap-x-3 gap-y-0.5 p-0 text-[13px]">
                {fams
                  .filter((f) => f.outcome)
                  .map((f) => (
                    <li key={f.key}>
                      {familyName(f.key)} <Esito f={f} />
                    </li>
                  ))}
              </ul>
              {missing.length > 0 && (
                <span className="text-[12.5px] text-muted">
                  {tr("adherence.matrice.manca", { elenco: missing.join(", ") })}
                </span>
              )}
              <span className="text-[12.5px]">
                <UltimaEsecuzione s={s} />
              </span>
            </li>
          );
        })}
      </ul>
      <p className="m-0 max-w-3xl text-[12px] text-muted">{tr("adherence.matrice.legenda")}</p>
    </>
  );
}

function ObservedPill({ c }: { c: ObservedCheck }) {
  const name = c.control_name ?? c.name;
  const mode = c.mode === "off" || c.mode === "warn" || c.mode === "block" ? MODE_NAME[c.mode].toLowerCase() : "";
  const outcome = OUTCOME[c.outcome]?.() ?? c.outcome;
  const from = c.run_id
    ? c.ref
      ? tr("adherence.osservata.da_esecuzione_ref", { run: c.run_id, ref: c.ref })
      : tr("adherence.osservata.da_esecuzione", { run: c.run_id })
    : "";
  /* i18n-ok: classi CSS */ const tone =
    c.outcome === "failed"
      ? "border-danger text-danger"
      : c.mode === "block"
        ? "border-fg text-fg"
        : "border-hair text-fg";
  const title = [
    c.control_name && c.control_name !== c.name ? tr("adherence.osservata.come_arriva", { nome: c.name }) : "",
    from,
    c.summary ?? "",
  ]
    .filter(Boolean)
    .join(" · ");
  const body = (
    <>
      <span className="font-semibold">{name}</span>
      {mode ? ` · ${mode}` : ""} · {outcome}
    </>
  );
  const link = c.url || c.run_url;
  return (
    <li className={`border px-1.5 py-0.5 text-[12px] ${tone}`} title={title}>
      {link ? (
        <a href={link} target="_blank" rel="noopener noreferrer" className="no-underline">
          {body}
        </a>
      ) : (
        body
      )}
    </li>
  );
}

/** Ogni controllo riportato da un servizio, per famiglia, con analisi, SBOM e ultimo rilascio. */
function DettaglioServizio({ s }: { s: ObservedService }) {
  const fams = [...new Set(s.checks.map((c) => c.family || "other"))];
  const order = ["build", "test", "quality", "vuln", "sbom", "deploy", "updates", "other"];
  fams.sort((a, b) => order.indexOf(a) - order.indexOf(b));
  return (
    <details className="border-t border-hair" data-testid="servizio-osservato">
      <summary className="flex min-h-[44px] cursor-pointer flex-wrap items-baseline gap-x-2 gap-y-0.5 py-2 md:min-h-0">
        <span className="font-medium">{s.name}</span>
        {s.repository && <span className="font-mono text-[12px] text-muted break-all">{s.repository}</span>}
        <span className="text-[12px] text-muted">
          {s.checks.length > 0
            ? tr("adherence.matrice.controlli_n", { count: s.checks.length })
            : tr("adherence.osservata.nessun_controllo")}
          {s.last_run ? ` · ${tr("adherence.osservata.esecuzioni", { count: s.runs })}` : ""}
        </span>
      </summary>
      <div className="flex flex-col gap-2 pb-3 pl-1">
        {s.last_run?.url && (
          <a href={s.last_run.url} target="_blank" rel="noopener noreferrer" className="self-start text-[12.5px]">
            {tr("adherence.osservata.ultima_esecuzione", { quando: ago(s.last_run.at) })} ·{" "}
            {tr("adherence.osservata.apri_esecuzione")}
          </a>
        )}
        {fams.map((k) => (
          <div key={k} className="grid grid-cols-1 gap-x-3 gap-y-1 md:grid-cols-[9rem_minmax(0,1fr)]">
            <span className="text-[12.5px] text-muted">{familyName(k)}</span>
            <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
              {s.checks
                .filter((c) => (c.family || "other") === k)
                .map((c) => (
                  <ObservedPill key={c.name} c={c} />
                ))}
            </ul>
          </div>
        ))}
        <dl className="m-0 grid grid-cols-1 gap-x-6 gap-y-0.5 text-[12.5px] sm:grid-cols-3">
          <div className="flex flex-col">
            <dt className="text-muted">{tr("adherence.osservata.analisi")}</dt>
            <dd className="m-0">
              {s.vuln
                ? tr("adherence.osservata.analisi_valore", {
                    versione: s.vuln.version,
                    quando: ago(s.vuln.at),
                    scanner: s.vuln.detail || "—",
                  })
                : tr("adherence.osservata.mai")}
            </dd>
          </div>
          <div className="flex flex-col">
            <dt className="text-muted">{tr("adherence.osservata.sbom")}</dt>
            <dd className="m-0">
              {s.sbom
                ? tr("adherence.osservata.sbom_valore", {
                    versione: s.sbom.version,
                    quando: ago(s.sbom.at),
                    formato: s.sbom.detail,
                  })
                : tr("adherence.osservata.mai")}
            </dd>
          </div>
          <div className="flex flex-col">
            <dt className="text-muted">{tr("adherence.osservata.rilascio")}</dt>
            <dd className="m-0">
              {s.release
                ? tr("adherence.osservata.rilascio_valore", {
                    versione: s.release.version,
                    ambiente: s.release.detail,
                    quando: ago(s.release.at),
                  })
                : tr("adherence.osservata.mai")}
            </dd>
          </div>
        </dl>
      </div>
    </details>
  );
}

type Gruppo = {
  key: string;
  name: string;
  family: string;
  known: boolean;
  varianti: number;
  services: number;
  block: number;
};

/** I nomi dei job riuniti: le varianti («e2e (1/4)», «e2e (2/4)») fanno una voce sola. */
export function gruppiDiControlli(controls: ObservedControl[]): Gruppo[] {
  const by = new Map<string, Gruppo>();
  for (const c of controls) {
    const name = c.known ? c.name : c.group || c.name;
    const key = `${c.known ? "k" : "u"}:${name.toLowerCase()}`;
    const g = by.get(key);
    if (g) {
      g.varianti += 1;
      g.services = Math.max(g.services, c.services);
      g.block += c.block;
    } else
      by.set(key, {
        key,
        name,
        family: c.family || "other",
        known: c.known,
        varianti: 1,
        services: c.services,
        block: c.block,
      });
  }
  return [...by.values()];
}

function TuttiINomi({ obs }: { obs: ObservedPipelines }) {
  const gruppi = gruppiDiControlli(obs.controls);
  if (gruppi.length === 0) return null;
  const order = [...(obs.families ?? []), "other"];
  return (
    <details className="border-t border-hair" data-testid="controlli-osservati">
      <summary className="min-h-[44px] cursor-pointer py-2 font-medium md:min-h-0">
        {tr("adherence.nomi.titolo", { count: gruppi.length })}
      </summary>
      <div className="flex flex-col gap-2 pb-3">
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("adherence.nomi.aiuto")}</p>
        {order.map((k) => {
          const list = gruppi.filter((g) => g.family === k);
          if (list.length === 0) return null;
          return (
            <div key={k} className="grid grid-cols-1 gap-x-3 gap-y-1 md:grid-cols-[9rem_minmax(0,1fr)]">
              <span className="text-[12.5px] text-muted">{familyName(k)}</span>
              <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
                {list.map((g) => (
                  <li
                    key={g.key}
                    className={`border px-2 py-0.5 text-[12.5px] ${g.known ? "border-rule" : "border-hair"}`}
                  >
                    <span className="font-semibold">{g.name}</span>{" "}
                    <span className="text-muted">
                      {tr("adherence.osservata.servizi_n", { count: g.services })}
                      {g.varianti > 1 ? ` · ${tr("adherence.nomi.varianti", { count: g.varianti })}` : ""}
                      {g.block > 0 ? ` · ${tr("adherence.osservata.bloccante_n", { count: g.block })}` : ""}
                      {g.known ? ` · ${tr("adherence.nomi.del_catalogo")}` : ""}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          );
        })}
      </div>
    </details>
  );
}

export function ObservedSection({ obs, configured }: { obs: ObservedPipelines; configured: boolean }) {
  const pager = useFilteredPages(obs.services, (s) => [s.name, s.repository, s.application, s.application_key], 20);
  return (
    <section
      className="flex min-w-0 flex-col gap-3"
      aria-label={tr("adherence.osservata.titolo")}
      data-testid="aderenza-osservata"
    >
      <SectionTitle
        aside={
          <span className="text-[12px] text-muted">
            {tr("adherence.osservata.servizi_n", { count: obs.services.length })}
          </span>
        }
      >
        {tr("adherence.osservata.titolo")}
      </SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">
        {configured ? tr("adherence.osservata.aiuto_con_politica") : tr("adherence.osservata.aiuto_senza_politica")}
      </p>
      {pager.controls}
      {obs.services.length === 0 ? (
        <p className="m-0 text-muted">{tr("adherence.osservata.nessun_dato")}</p>
      ) : (
        <Matrice obs={{ ...obs, services: pager.items }} />
      )}
      {configured && (
        <div className="max-w-3xl border-l-2 border-rule pl-3">
          <CreaPolitica obs={obs} configured />
        </div>
      )}
      {obs.services.length > 0 && (
        <div className="flex flex-col">
          <span className="label pb-1">{tr("adherence.dettaglio.titolo")}</span>
          {pager.items.map((s) => (
            <DettaglioServizio key={s.id} s={s} />
          ))}
          <TuttiINomi obs={obs} />
        </div>
      )}
      {obs.silent > 0 && (
        <p className="m-0 text-[12px] text-muted" data-testid="aderenza-silenziosi">
          {tr("adherence.osservata.silenziosi", { count: obs.silent })}
          {obs.silent_names?.length
            ? ` ${obs.silent_names.join(", ")}${obs.silent > obs.silent_names.length ? "…" : ""}.`
            : ""}
        </p>
      )}
      {obs.truncated && <p className="m-0 text-[12px] text-muted">{tr("adherence.osservata.troncato")}</p>}
    </section>
  );
}
