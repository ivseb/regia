// Vista «Per ambiente» della pagina delle vulnerabilità: il riepilogo di ogni ambiente, la mappa
// di calore team × ambiente (critiche e alte da correggere) e le versioni che girano senza
// nessuna analisi. I dati vengono da GET /devsecops/vuln/by-env (ambienti.tsx) con i filtri
// della pagina; gli ambienti sono quelli dei deploy, con i loro nomi.
import type { CSSProperties } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { envApi, type EnvColumn, type EnvSecurity, type EnvSevCount, type EnvSummary } from "../../ambienti";
import { tr } from "../../i18n/core";
import { ErrorNote, SectionTitle, ago } from "../../ui";
import { SEV_MARK, day } from "./parti";

/** I filtri della pagina che valgono anche qui (l'ambiente no: la vista li mostra tutti). */
export type FiltriAmbiente = { team: string; application: string; severity: string; q: string; mine: boolean; kev: boolean; origin?: string };

type Props = {
  filtri: FiltriAmbiente;
  /** L'ambiente scelto in «Stai guardando» («*» tutti): la sua scheda è segnata. */
  env: string;
  narrow: boolean;
  /** Clic su una cella: l'elenco di quel team (id vuoto: senza team) in quell'ambiente. */
  onCella: (teamId: string, env: string) => void;
  /** «Vedi l'elenco» di una scheda: l'elenco di quell'ambiente. */
  onAmbiente: (env: string) => void;
};

export function PerAmbiente({ filtri, env, narrow, onCella, onAmbiente }: Props) {
  const q = useQuery({ queryKey: ["devsecops", "vuln-by-env", filtri], queryFn: () => envApi.security(filtri), placeholderData: keepPreviousData });
  const data = q.data;
  return (
    <section className="flex min-w-0 flex-col gap-8" data-testid="vista-per-ambiente" aria-label={tr("ambienti.vuln.vista")}>
      <ErrorNote error={q.error} />
      {!data && !q.error && <p className="m-0 text-muted">{tr("ambienti.vuln.caricamento")}</p>}
      {data && data.envs.length === 0 && <p className="m-0 text-muted">{tr("ambienti.vuln.nessun_ambiente")}</p>}
      {data && data.envs.length > 0 && (
        <>
          <Riepilogo summary={data.summary} env={env} onAmbiente={onAmbiente} />
          <Mappa data={data} narrow={narrow} onCella={onCella} />
        </>
      )}
      {data && <MaiAnalizzate rows={data.never_analyzed} envs={data.envs} narrow={narrow} />}
    </section>
  );
}

// ---------------------------------------------------------------------
// Riepilogo: una scheda per ambiente

function Numero({ n, label, tone }: { n: number; label: string; tone?: string }) {
  return (
    <span className="flex items-baseline gap-1.5">
      <span className={`font-mono text-[17px] font-semibold tabular ${n > 0 ? tone ?? "text-fg" : "text-muted"}`}>{n}</span>
      <span className="text-[12px] text-muted">{label}</span>
    </span>
  );
}

function Riepilogo({ summary, env, onAmbiente }: { summary: EnvSummary[]; env: string; onAmbiente: (env: string) => void }) {
  return (
    <section className="flex min-w-0 flex-col gap-3" aria-label={tr("ambienti.vuln.riepilogo.titolo")}>
      <SectionTitle>{tr("ambienti.vuln.riepilogo.titolo")}</SectionTitle>
      <ul className="m-0 grid list-none grid-cols-1 gap-3 p-0 sm:grid-cols-2 lg:grid-cols-4">
        {summary.map((s) => {
          const scelto = env.toLowerCase() === s.name.toLowerCase();
          return (
            <li key={s.name} data-testid={`riepilogo-${s.name}`}
              className={`flex min-w-0 flex-col gap-2.5 border px-3.5 py-3 ${scelto ? "border-accent outline outline-1 -outline-offset-2 outline-accent" : "border-hair"}`}>
              <div className="flex flex-wrap items-baseline justify-between gap-x-2">
                <span className="min-w-0 break-words text-[15px] font-semibold">{s.name}</span>
                {s.production && <span className="label border border-rule px-1.5 text-[11px]">{tr("ambienti.vuln.riepilogo.produzione")}</span>}
              </div>
              <div className="grid grid-cols-2 gap-x-3 gap-y-1.5">
                <Numero n={s.critical} label={tr("ambienti.vuln.riepilogo.critiche")} tone="text-danger" />
                <Numero n={s.high} label={tr("ambienti.vuln.riepilogo.alte")} />
                <Numero n={s.kev} label={tr("ambienti.vuln.riepilogo.kev")} tone="text-danger" />
                <Numero n={s.fixable_critical} label={tr("ambienti.vuln.riepilogo.correggibili")} />
                <Numero n={s.exceptions} label={tr("ambienti.vuln.riepilogo.eccezioni")} />
              </div>
              <p className="m-0 text-[12.5px] text-muted">
                {tr("ambienti.vuln.riepilogo.versioni", { count: s.versions })}
                {", "}
                <span className={s.never_analyzed > 0 ? "font-semibold text-danger" : ""}>{tr("ambienti.vuln.riepilogo.mai", { count: s.never_analyzed })}</span>
              </p>
              <div className="mt-auto flex flex-wrap items-center gap-x-3 gap-y-1">
                <button type="button" className="btn min-h-[36px] py-1" onClick={() => onAmbiente(s.name)}>{tr("ambienti.vuln.riepilogo.vedi")}</button>
                {scelto && <span className="text-[12px] text-accent">{tr("ambienti.vuln.riepilogo.stai_guardando")}</span>}
              </div>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

// ---------------------------------------------------------------------
// Mappa di calore team × ambiente

/**
 * Lo sfondo di una cella: il rosso delle critiche, più intenso quante più sono rispetto alla
 * cella peggiore; con sole alte il grigio del testo, appena accennato.
 */
function sfondo(c: EnvSevCount | undefined, maxC: number, maxH: number): CSSProperties {
  if (!c) return {};
  if (c.critical > 0) return { background: `color-mix(in srgb, var(--danger) ${Math.round(10 + (28 * c.critical) / maxC)}%, transparent)` };
  if (c.high > 0) return { background: `color-mix(in srgb, var(--fg) ${Math.round(4 + (10 * c.high) / maxH)}%, transparent)` };
  return {};
}

function Conteggi({ c }: { c: EnvSevCount }) {
  return (
    <span className="inline-flex items-center gap-2 font-mono tabular">
      <span className="inline-flex items-center gap-1">
        <span aria-hidden="true" className={`inline-block size-2 ${SEV_MARK.critical}`} />
        <span className={c.critical > 0 ? "font-semibold text-danger" : "text-muted"}>{c.critical}</span>
      </span>
      <span className="inline-flex items-center gap-1">
        <span aria-hidden="true" className={`inline-block size-2 ${SEV_MARK.high}`} />
        <span className={c.high > 0 ? "font-semibold" : "text-muted"}>{c.high}</span>
      </span>
    </span>
  );
}

function Cella({ team, teamId, env, c, maxC, maxH, onCella, className = "", conNome }: { team: string; teamId: string; env: string; c: EnvSevCount | undefined; maxC: number; maxH: number; onCella: Props["onCella"]; className?: string; conNome?: boolean }) {
  if (!c) return <span className={`text-muted ${className}`}>—</span>;
  return (
    <button type="button" data-testid="cella-team-ambiente" data-team={teamId || "none"} data-env={env}
      aria-label={tr("ambienti.vuln.mappa.cella", { team, env, critical: c.critical, high: c.high })}
      onClick={() => onCella(teamId, env)} style={sfondo(c, maxC, maxH)}
      className={`cursor-pointer border border-hair px-2 py-1.5 text-[12.5px] text-fg hover:border-accent ${className}`}>
      {conNome && <span className="font-semibold">{env}</span>}
      <Conteggi c={c} />
    </button>
  );
}

function Mappa({ data, narrow, onCella }: { data: EnvSecurity; narrow: boolean; onCella: Props["onCella"] }) {
  const celle = data.teams.flatMap((t) => Object.values(t.cells));
  const maxC = Math.max(1, ...celle.map((c) => c.critical));
  const maxH = Math.max(1, ...celle.map((c) => c.high));
  const nome = (t: { team: string; team_id: string }) => t.team || tr("governance.vulnerabilities.senza_team");
  const vuota = celle.every((c) => c.critical === 0 && c.high === 0);
  return (
    <section className="flex min-w-0 flex-col gap-2" data-testid="mappa-team-ambiente" aria-label={tr("ambienti.vuln.mappa.titolo")}>
      <SectionTitle aside={!vuota && <span className="text-[12px] text-muted">{tr("ambienti.vuln.mappa.tocca")}</span>}>{tr("ambienti.vuln.mappa.titolo")}</SectionTitle>
      {vuota && <p className="m-0 text-muted">{tr("ambienti.vuln.mappa.vuota")}</p>}
      {/* Sul telefono un elenco per team: le celle in riga, che vanno a capo. */}
      {!vuota && narrow && (
        <ul className="m-0 flex list-none flex-col p-0">
          {data.teams.map((t) => (
            <li key={t.team_id || "none"} className="flex flex-col gap-1.5 border-b border-hair py-2.5">
              <span className={`text-[13.5px] font-medium ${t.team_id ? "" : "text-muted"}`}>{nome(t)}</span>
              <div className="flex flex-wrap gap-1.5">
                {data.envs.map((e) => {
                  const c = t.cells[e.name];
                  if (!c) return null;
                  return (
                    <Cella key={e.name} team={nome(t)} teamId={t.team_id} env={e.name} c={c} maxC={maxC} maxH={maxH} onCella={onCella} conNome
                      className="inline-flex min-h-[40px] items-center gap-2" />
                  );
                })}
              </div>
            </li>
          ))}
        </ul>
      )}
      {!vuota && !narrow && (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-[13px]">
            <thead>
              <tr className="label h-8 text-left text-muted">
                <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">{tr("ambienti.vuln.mappa.team")}</th>
                {data.envs.map((e) => (
                  <th key={e.name} scope="col" className={`border-b-2 border-rule px-1.5 text-center font-semibold ${e.production ? "text-fg" : ""}`}>
                    {e.name}
                    {e.production && <span className="block text-[10.5px] font-normal normal-case text-muted">{tr("ambienti.vuln.riepilogo.produzione")}</span>}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.teams.map((t) => (
                <tr key={t.team_id || "none"} className="border-b border-hair">
                  <th scope="row" className={`py-1.5 pr-3 text-left font-medium ${t.team_id ? "" : "text-muted"}`}>{nome(t)}</th>
                  {data.envs.map((e) => (
                    <td key={e.name} className="px-1.5 py-1.5 text-center">
                      <Cella team={nome(t)} teamId={t.team_id} env={e.name} c={t.cells[e.name]} maxC={maxC} maxH={maxH} onCella={onCella} className="w-full" />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {!vuota && (
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-[11.5px] text-muted">
          <span className="inline-flex items-center gap-1.5"><span aria-hidden="true" className={`inline-block size-2.5 ${SEV_MARK.critical}`} />{tr("ambienti.vuln.riepilogo.critiche")}</span>
          <span className="inline-flex items-center gap-1.5"><span aria-hidden="true" className={`inline-block size-2.5 ${SEV_MARK.high}`} />{tr("ambienti.vuln.riepilogo.alte")}</span>
          <span>{tr("ambienti.vuln.mappa.legenda")}</span>
        </div>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Versioni mai analizzate

function MaiAnalizzate({ rows, envs, narrow }: { rows: EnvSecurity["never_analyzed"]; envs: EnvColumn[]; narrow: boolean }) {
  const prod = new Set(envs.filter((e) => e.production).map((e) => e.name));
  return (
    <section className="flex min-w-0 flex-col gap-2" data-testid="mai-analizzate" aria-label={tr("ambienti.vuln.mai.titolo")}>
      <SectionTitle>{tr("ambienti.vuln.mai.titolo")}</SectionTitle>
      {rows.length === 0 ? (
        <p className="m-0 text-muted">{tr("ambienti.vuln.mai.nessuna")}</p>
      ) : (
        <>
          <p className="m-0 text-[12.5px] text-muted">{tr("ambienti.vuln.mai.spiega")}</p>
          {narrow ? (
            <ul className="m-0 flex list-none flex-col p-0">
              {rows.map((r) => (
                <li key={`${r.environment}-${r.service_id}`} className="flex flex-col gap-0.5 border-b border-hair py-2 text-[13px]">
                  <span><span className="font-medium">{r.service}</span> <span className="font-mono tabular">{r.version}</span></span>
                  <span className="text-[12px] text-muted">
                    <span className={prod.has(r.environment) ? "font-semibold text-fg" : ""}>{r.environment}</span>
                    {" · "}<span title={day(r.since)}>{ago(r.since)}</span>
                  </span>
                </li>
              ))}
            </ul>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-[13px]">
                <thead>
                  <tr className="label h-8 text-left text-muted">
                    <th scope="col" className="border-b-2 border-rule pr-3 font-semibold">{tr("ambienti.vuln.mai.ambiente")}</th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">{tr("ambienti.vuln.mai.servizio")}</th>
                    <th scope="col" className="border-b-2 border-rule px-2 font-semibold">{tr("ambienti.vuln.mai.versione")}</th>
                    <th scope="col" className="border-b-2 border-rule pl-2 font-semibold">{tr("ambienti.vuln.mai.da_quando")}</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => (
                    <tr key={`${r.environment}-${r.service_id}`} className="border-b border-hair">
                      <td className={`py-1.5 pr-3 ${prod.has(r.environment) ? "font-semibold" : ""}`}>{r.environment}</td>
                      <td className="px-2 py-1.5 font-medium">{r.service}</td>
                      <td className="px-2 py-1.5 font-mono tabular">{r.version}</td>
                      <td className="py-1.5 pl-2 tabular">{day(r.since)}{ago(r.since) !== day(r.since) && <span className="text-muted"> · {ago(r.since)}</span>}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
          <p className="m-0 border-l-2 border-flag bg-sel px-3 py-2 text-[12.5px]">
            {tr("ambienti.vuln.mai.suggerimento")}{" "}
            <Link to="/devsecops/vulnerabilita/prepara" className="font-semibold">{tr("ambienti.vuln.mai.prepara")}</Link>
          </p>
        </>
      )}
    </section>
  );
}
