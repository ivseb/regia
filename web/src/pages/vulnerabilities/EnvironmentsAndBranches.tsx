// «Ambienti e rami»: la configurazione degli ambienti arrivati dai deploy e dei rami duraturi.
// Regia non impone int/pre/prod: prende i nomi così come arrivano e qui si dice che cosa sono
// (tipo), quali non sono applicativi (da ignorare: fuori da matrice, numeri e filtri), con quali
// altri nomi arriva lo stesso ambiente (alias) e in che ordine stanno le colonne. Sotto, i rami
// duraturi: gli unici che compaiono nella matrice; le analisi degli altri rami restano «in arrivo».
// Si usa nella pagina «Prepara» e nella configurazione DevSecOps; chi non può configurare la vede
// in sola lettura.
import { useState, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ENV_KINDS, dsoApi, type Config, type EnvConfig, type EnvKind, type EnvPatch } from "../../api/devsecopsApi";
import { Select } from "../../components/select";
import { tr } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { fmtDate } from "../../i18n/format";
import { ErrorNote, SectionTitle, ago } from "../../components/ui";
import { useNarrow } from "../../components/timeline";

/** I rami duraturi predefiniti (envconfig.go, DefaultDurableBranches). */
const RAMI_PREDEFINITI = ["main", "master", "develop", "release/*", "hotfix/*"];

/**
 * Un nome che di solito non è un ambiente applicativo: pagine statiche, documentazione, anteprime,
 * e gli «environment» che GitHub usa per proteggere la pubblicazione di un pacchetto o di una
 * Release (release, npm, pypi…): lì non gira nessuna versione.
 */
const NON_APPLICATIVO =
  /^(github-pages|gh-pages|pages|docs|preview|preview-.+|releases?|publish|npm|pypi|crates-io|crates\.io|maven-central|docker-hub|dockerhub|ghcr|registry|packages?)$/i;

/** Gli ambienti nell'ordine delle colonne; gli ignorati in fondo. */
export function ordinati(envs: EnvConfig[]): EnvConfig[] {
  return [...envs].sort(
    (a, b) => Number(a.ignored) - Number(b.ignored) || a.ordinal - b.ordinal || a.name.localeCompare(b.name),
  );
}

/** Quanti ambienti hanno un tipo, quanti sono da rivedere (senza tipo e non ignorati), quanti ignorati. */
export function environmentsStatus(envs: EnvConfig[]): { recognized: number; toReview: number; ignorati: number } {
  let recognized = 0;
  let toReview = 0;
  let ignorati = 0;
  for (const e of envs) {
    if (e.ignored) ignorati++;
    else if (e.kind) recognized++;
    else toReview++;
  }
  return { recognized, toReview, ignorati };
}

function typeName(k: EnvKind): string {
  return k ? tr(`environments.rami.tipo.${k}`) : tr("environments.rami.tipo.not_necessarily");
}

/** L'ultimo deploy: relativo se recente, altrimenti giorno e mese. */
function quando(iso: string | null): string {
  if (!iso) return tr("environments.rami.mai");
  const giorni = (Date.now() - new Date(iso).getTime()) / 86_400_000;
  return giorni < 30 ? ago(iso) : fmtDate(iso, { day: "2-digit", month: "2-digit" });
}

/** Gli alias scritti nel campo: separati da virgole, senza vuoti né doppioni. */
function readAlias(s: string): string[] {
  const out: string[] = [];
  for (const a of s.split(",").map((x) => x.trim()))
    if (a && !out.some((o) => o.toLowerCase() === a.toLowerCase())) out.push(a);
  return out;
}

type Refresh = (e: EnvConfig, body: EnvPatch) => void;

type Fields = Record<"tipo" | "ignora" | "ordine" | "alias", ReactNode>;

/** I campi di un ambiente, usati sia dalla riga della tabella sia dalla scheda su schermo stretto. */
function campi(e: EnvConfig, ro: boolean, busy: boolean, aggiorna: Refresh): Fields {
  const tipo = (
    <Select
      className="field py-1"
      aria-label={tr("environments.rami.type_of", { name: e.name })}
      disabled={ro || busy || e.ignored}
      value={e.kind}
      onChange={(ev) => {
        const kind = ev.target.value as EnvKind;
        aggiorna(e, { kind, production: kind === "production" });
      }}
    >
      <option value="">{typeName("")}</option>
      {ENV_KINDS.map((k) => (
        <option key={k} value={k}>
          {typeName(k)}
        </option>
      ))}
    </Select>
  );
  const ignora = (
    <input
      type="checkbox"
      className="size-4"
      aria-label={tr("environments.rami.ignore_of", { name: e.name })}
      disabled={ro || busy}
      checked={e.ignored}
      onChange={(ev) => aggiorna(e, { ignored: ev.target.checked })}
    />
  );
  const ordine = (
    <input
      key={`o-${e.ordinal}`}
      type="number"
      className="field w-20 py-1 font-mono"
      min={0}
      max={1000}
      aria-label={tr("environments.rami.order_of", { name: e.name })}
      disabled={ro}
      defaultValue={e.ordinal}
      onBlur={(ev) => {
        const n = Number(ev.target.value);
        if (Number.isFinite(n) && n !== e.ordinal) aggiorna(e, { ordinal: n });
      }}
      onKeyDown={(ev) => ev.key === "Enter" && ev.currentTarget.blur()}
    />
  );
  const salvaAlias = (v: string) => {
    const list = readAlias(v);
    if (list.join("\n") !== e.aliases.join("\n")) aggiorna(e, { aliases: list });
  };
  const alias = (
    <input
      key={`a-${e.aliases.join(",")}`}
      className="field w-full py-1 font-mono"
      aria-label={tr("environments.rami.alias_di", { name: e.name })}
      placeholder={ro ? "" : tr("environments.rami.alias_example")}
      disabled={ro}
      defaultValue={e.aliases.join(", ")}
      onBlur={(ev) => salvaAlias(ev.target.value)}
      onKeyDown={(ev) => {
        if (ev.key === "Enter") {
          ev.preventDefault();
          salvaAlias(ev.currentTarget.value);
        }
      }}
    />
  );
  return { tipo, ignora, ordine, alias };
}

/** Il nome dell'ambiente, con il segno «ignorato». */
function Nome({ e }: { e: EnvConfig }) {
  return (
    <span className="inline-flex flex-wrap items-baseline gap-x-2">
      <span className="font-mono font-semibold">{e.name}</span>
      {e.ignored && <span className="text-[11.5px] text-muted">{tr("environments.rami.ignored")}</span>}
    </span>
  );
}

function Tabella({ envs, ro, busy, aggiorna }: { envs: EnvConfig[]; ro: boolean; busy: boolean; aggiorna: Refresh }) {
  const th = "border-b-2 border-rule px-2 font-semibold";
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-[13px]">
        <thead>
          <tr className="label h-9 text-left text-muted">
            <th scope="col" className={`${th} pl-0`}>
              {tr("environments.rami.col.ambiente")}
            </th>
            <th scope="col" className={th}>
              {tr("environments.rami.col.tipo")}
            </th>
            <th scope="col" className={th}>
              {tr("environments.rami.col.ignora")}
            </th>
            <th scope="col" className={th}>
              {tr("environments.rami.col.ordine")}
            </th>
            <th scope="col" className={th}>
              {tr("environments.rami.col.alias")}
            </th>
            <th scope="col" className={`${th} text-right`}>
              {tr("environments.rami.col.servizi")}
            </th>
            <th scope="col" className={`${th} pr-0 text-right`}>
              {tr("environments.rami.col.ultimo_deploy")}
            </th>
          </tr>
        </thead>
        <tbody>
          {envs.map((e) => {
            const c = campi(e, ro, busy, aggiorna);
            return (
              <tr
                key={e.id}
                className={`border-b border-hair ${e.ignored ? "opacity-60" : ""}`}
                data-testid="ambiente-config"
                data-ambiente={e.name}
              >
                <th scope="row" className="py-1.5 pr-2 text-left font-normal">
                  <Nome e={e} />
                </th>
                <td className="min-w-[155px] px-2 py-1.5">{c.tipo}</td>
                <td className="px-2 py-1.5">{c.ignora}</td>
                <td className="px-2 py-1.5">{c.ordine}</td>
                <td className="min-w-[180px] px-2 py-1.5">{c.alias}</td>
                <td className="px-2 py-1.5 text-right tabular">{e.services}</td>
                <td className="whitespace-nowrap py-1.5 pl-2 text-right text-muted">{quando(e.last_deploy)}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

/** Su schermo stretto: una scheda per ambiente, i campi uno sotto l'altro. */
function Schede({ envs, ro, busy, aggiorna }: { envs: EnvConfig[]; ro: boolean; busy: boolean; aggiorna: Refresh }) {
  return (
    <ul className="m-0 flex list-none flex-col gap-2 p-0">
      {envs.map((e) => {
        const c = campi(e, ro, busy, aggiorna);
        return (
          <li
            key={e.id}
            className={`flex flex-col gap-2 border border-hair px-3 py-2.5 ${e.ignored ? "opacity-60" : ""}`}
            data-testid="ambiente-config"
            data-ambiente={e.name}
          >
            <div className="flex flex-wrap items-baseline justify-between gap-x-3">
              <Nome e={e} />
              <span className="text-[12px] text-muted">
                {tr("environments.rami.servizi", { count: e.services })} ·{" "}
                {tr("environments.rami.ultimo_deploy", { quando: quando(e.last_deploy) })}
              </span>
            </div>
            <div className="grid grid-cols-[minmax(0,1fr)_auto] items-end gap-2">
              <label className="flex flex-col gap-1">
                <span className="label text-muted">{tr("environments.rami.col.tipo")}</span>
                {c.tipo}
              </label>
              <label className="flex flex-col gap-1">
                <span className="label text-muted">{tr("environments.rami.col.ordine")}</span>
                {c.ordine}
              </label>
            </div>
            <label className="flex flex-col gap-1">
              <span className="label text-muted">{tr("environments.rami.col.alias")}</span>
              {c.alias}
            </label>
            <label className="flex items-center gap-2 text-[13px]">
              {c.ignora}
              {tr("environments.rami.col.ignora")}
            </label>
          </li>
        );
      })}
    </ul>
  );
}

/** Gli ambienti senza tipo con un nome da sito o da anteprima: si propone di ignorarli. */
function Proposals({ envs, busy, aggiorna }: { envs: EnvConfig[]; busy: boolean; aggiorna: Refresh }) {
  const sospetti = envs.filter((e) => !e.kind && !e.ignored && NON_APPLICATIVO.test(e.name));
  if (sospetti.length === 0) return null;
  return (
    <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
      {sospetti.map((e) => (
        <li
          key={e.id}
          className="flex flex-wrap items-center gap-x-3 gap-y-1 border-l-2 border-flag pl-3 text-[13px]"
          data-testid="ambiente-proposta"
        >
          {tr("environments.rami.proposta", { name: e.name })}
          <button type="button" className="btn py-0.5" disabled={busy} onClick={() => aggiorna(e, { ignored: true })}>
            {tr("environments.rami.proposal_ignore")}
          </button>
        </li>
      ))}
    </ul>
  );
}

/** I rami duraturi: chip con ×, un campo per aggiungerne, il ritorno ai predefiniti. */
function RamiDuraturi({ ro }: { ro: boolean }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["dso-config", "branches"], queryFn: dsoApi.branches });
  const [nuovo, setNew] = useState("");
  const save = useMutation({
    mutationFn: dsoApi.saveBranches,
    onSuccess: (b) => {
      setNew("");
      qc.setQueryData(["dso-config", "branches"], b);
      void qc.invalidateQueries({ queryKey: ["devsecops"] });
      void qc.invalidateQueries({ queryKey: ["pannelli"] });
    },
  });
  const b = q.data;
  const list = b?.durable_branches ?? [];
  const aggiungi = () => {
    const n = nuovo.trim();
    if (!n || list.includes(n)) return setNew("");
    save.mutate({ durable_branches: [...list, n] });
  };
  const defaults = list.length === RAMI_PREDEFINITI.length && list.every((x, i) => x === RAMI_PREDEFINITI[i]);
  return (
    <div className="flex flex-col gap-2" data-testid="rami-duraturi">
      <span className="label">{tr("environments.rami.rami")}</span>
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("environments.rami.branches_explain")}</p>
      <ErrorNote error={q.error} />
      {b && (
        <>
          <ul className="m-0 flex list-none flex-wrap gap-1.5 p-0">
            {list.map((r) => (
              <li
                key={r}
                className="inline-flex items-center gap-1 border border-rule px-1.5 py-0.5 font-mono text-[12.5px]"
              >
                {r}
                {!ro && (
                  <button
                    type="button"
                    className="text-muted hover:text-danger"
                    aria-label={tr("environments.rami.drop", { name: r })}
                    disabled={save.isPending}
                    onClick={() => save.mutate({ durable_branches: list.filter((x) => x !== r) })}
                  >
                    ×
                  </button>
                )}
              </li>
            ))}
            {list.length === 0 && <li className="text-[12.5px] text-muted">{tr("environments.rami.branches_none")}</li>}
          </ul>
          <p className="m-0 text-[12px] text-muted">
            {b.default && <>{tr("environments.rami.default_branches")} </>}
            {!ro && tr("environments.rami.rami_jolly")}
          </p>
          {!ro && (
            <form
              className="flex max-w-md flex-wrap gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                aggiungi();
              }}
            >
              <input
                className="field min-w-0 flex-1 py-1 font-mono"
                aria-label={tr("environments.rami.new_branch")}
                placeholder={tr("environments.rami.branch_example")}
                value={nuovo}
                onChange={(e) => setNew(e.target.value)}
              />
              <button className="btn" disabled={!nuovo.trim() || save.isPending}>
                {tr("environments.rami.add")}
              </button>
              {!b.default && !defaults && (
                <button
                  type="button"
                  className="text-[12.5px] text-accent underline"
                  disabled={save.isPending}
                  onClick={() => save.mutate({ durable_branches: RAMI_PREDEFINITI })}
                >
                  {tr("environments.rami.ripristina")}
                </button>
              )}
            </form>
          )}
          <label className="flex flex-wrap items-center gap-x-2 gap-y-1 text-[13.5px]" data-testid="giorni-rami">
            {tr("panels.dev.giorni")}
            <input
              key={b.branch_days}
              type="number"
              min={1}
              max={365}
              className="field w-20 py-1 font-mono"
              disabled={ro || save.isPending}
              defaultValue={b.branch_days}
              onBlur={(e) => {
                const n = Number(e.target.value);
                if (Number.isInteger(n) && n > 0 && n !== b.branch_days)
                  save.mutate({ durable_branches: list, branch_days: n });
              }}
              onKeyDown={(e) => {
                if (e.key !== "Enter") return;
                e.preventDefault();
                e.currentTarget.blur();
              }}
            />
          </label>
          <ErrorNote error={save.error} />
        </>
      )}
    </div>
  );
}

/** Ambienti visti, proposte, rami duraturi e come si dice l'ambiente da una pipeline. */
export function EnvironmentsAndBranches({ c, titolo = true }: { c: Config; titolo?: boolean }) {
  const qc = useQueryClient();
  const narrow = useNarrow();
  const ro = !c.can_edit;
  const upd = useMutation({
    mutationFn: ({ id, body }: { id: string; body: EnvPatch }) => dsoApi.updateEnv(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["dso-config"] });
      void qc.invalidateQueries({ queryKey: ["devsecops"] });
      void qc.invalidateQueries({ queryKey: ["dso-panel"] });
      void qc.invalidateQueries({ queryKey: ["dso-overview"] });
    },
  });
  const aggiorna: Refresh = (e, body) => upd.mutate({ id: e.id, body });
  const envs = ordinati(c.environments);
  const busy = upd.isPending;
  const codice = (s: string) => <code className="font-mono text-[12px]">{s}</code>;
  return (
    <section
      className="flex flex-col gap-3"
      aria-label={titolo ? tr("environments.rami.titolo") : undefined}
      data-testid="ambienti-e-rami"
    >
      {titolo && <SectionTitle>{tr("environments.rami.titolo")}</SectionTitle>}
      <div className="flex flex-col gap-2">
        <span className="label">{tr("environments.rami.ambienti")}</span>
        <p className="m-0 max-w-3xl text-[12.5px] text-muted">{tr("environments.rami.intro")}</p>
        {ro && <p className="m-0 text-[12.5px] text-muted">{tr("environments.rami.read_only")}</p>}
        {envs.length === 0 && <p className="m-0 text-muted">{tr("environments.rami.no_environment")}</p>}
        {!ro && <Proposals envs={envs} busy={busy} aggiorna={aggiorna} />}
        {envs.length > 0 &&
          (narrow ? (
            <Schede envs={envs} ro={ro} busy={busy} aggiorna={aggiorna} />
          ) : (
            <Tabella envs={envs} ro={ro} busy={busy} aggiorna={aggiorna} />
          ))}
        <ErrorNote error={upd.error} />
        {envs.length > 0 && (
          <p className="m-0 max-w-3xl text-[12px] text-muted">
            {tr("environments.rami.alias_explains")} {tr("environments.rami.ignored_explain")}
          </p>
        )}
      </div>
      <RamiDuraturi ro={ro} />
      <p className="m-0 max-w-3xl text-[12.5px] text-muted">
        <Trans
          k="environments.rami.pipeline"
          slots={{ environment: codice("environment"), branch: codice("branch") }}
        />
      </p>
    </section>
  );
}
