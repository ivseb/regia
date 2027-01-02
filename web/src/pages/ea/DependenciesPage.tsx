import { Pages, usePages } from "../../components/Pages";
// Dipendenze tra applicazioni e tipi di relazione configurabili: elenco con attributi (protocollo, criticità, dati scambiati e classificazione),
// creazione con i soli tipi ammessi, configurazione dei tipi, import ed export.
import { Select } from "../../components/select";
import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMe } from "../../shell";
import { CRITICALITY, ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { canWriteEA, eaApi, type AttrField, type GraphNode, type Relation, type RelationType } from "../../api/eaApi";
import { ImportBlock } from "./ImportBlock";
import { EaPage } from "./tabs";
import { Starter } from "./Starter";
import { SettingsPointer } from "./SettingsPointer";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { useTypeNames } from "../../api/typesApi";
import { useDebounced } from "../../lib/useDebounced";
import { ConfirmStep } from "../../components/ConfirmStep";

// Etichette lette al momento dell'uso, nella lingua corrente.
const DIRECTIONS = {
  get forward() {
    return tr("ea.dependencies.dirForward");
  },
  get reverse() {
    return tr("ea.dependencies.dirReverse");
  },
  get none() {
    return tr("ea.dependencies.dirNone");
  },
} as Record<string, string>;
const CATEGORIES = {
  get dependency() {
    return tr("ea.dependencies.catDependency");
  },
  get capability() {
    return tr("ea.dependencies.catCapability");
  },
  get composition() {
    return tr("ea.dependencies.catComposition");
  },
} as Record<string, string>;

/** I valori di sistema della classificazione: si salvano in inglese, si leggono nella lingua di chi guarda. */
const CLASSES = ["public", "internal", "confidential", "personal", "special"] as const;
type Class = (typeof CLASSES)[number];

export function attrLabel(f: AttrField, v: unknown): string {
  if (v === undefined || v === null || v === "") return "";
  if (f.key === "criticality" && typeof v === "string") return CRITICALITY[v] ?? v;
  if (f.key === "classification" && CLASSES.includes(v as Class)) return tr(`ea.dependencies.class.${v as Class}`);
  if (typeof v === "boolean") return v ? tr("ea.dependencies.yes") : tr("ea.dependencies.no");
  return String(v);
}

export function DependenciesPage() {
  const t = useT();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canWrite = canWriteEA(perms);
  const types = useQuery({ queryKey: ["ea", "relation-types"], queryFn: eaApi.relationTypes });
  const [filter, setFilter] = useState("");
  const [adding, setAdding] = useState(false);
  const depTypes = (types.data?.items ?? []).filter((x) => x.category === "dependency");
  const schemaOf = useMemo(
    () => new Map((types.data?.items ?? []).map((x) => [x.key, x.attrs_schema?.fields ?? []])),
    [types.data],
  );
  const needle = useDebounced(filter.trim(), 220);
  // Le due tabelle si impaginano ognuna per conto suo: divise dopo, una pagina poteva avere vuota la prima.
  const arch = useDependencies("architecture", needle);
  const work = useDependencies("work", needle);
  const noneAtAll = !filter && !needle && arch.none && work.none;
  return (
    <EaPage active="dependencies" title={t("ea.dependencies.title")}>
      <p className="m-0 max-w-3xl text-muted">{t("ea.dependencies.intro")}</p>
      {canWrite && adding && <NewDependency types={depTypes} onDone={() => setAdding(false)} />}
      <ErrorNote error={arch.error ?? work.error ?? types.error} />
      {noneAtAll && !adding && (
        <Starter
          title={t("ea.order.deps.emptyStateTitle")}
          what={t("ea.order.deps.emptyStateWhat")}
          unlocks={t("ea.order.deps.emptyStateUnlock")}
          canWrite={canWrite}
          onAdd={() => setAdding(true)}
          importKind="dependencies"
        />
      )}
      {!noneAtAll && (
        <>
          <div className="flex flex-wrap items-end gap-3">
            {canWrite && !adding && (
              <button className="btn btn-primary" onClick={() => setAdding(true)}>
                {t("ea.dependencies.new")}
              </button>
            )}
            <label className="flex min-w-0 flex-[1_1_280px] flex-col gap-1">
              <span className="label">{t("ea.dependencies.filter")}</span>
              <input
                className="field"
                value={filter}
                onChange={(e) => setFilter(e.target.value)}
                placeholder={t("ea.dependencies.filterPlaceholder")}
              />
            </label>
          </div>
          {/* Le dipendenze fra applicazioni e asset prima; quelle fra oggetti di lavoro (work package,
          impatti) a parte, con tipo e oggetto padre: i titoli spesso ripetono il nome di un'applicazione. */}
          <section
            className="flex flex-col gap-2"
            aria-label={t("ea.dependencies.workItems.architettura")}
            data-testid="dipendenze-architettura"
          >
            <SectionTitle aside={arch.count}>{t("ea.dependencies.workItems.architettura")}</SectionTitle>
            {arch.controls}
            <DependencyTable
              rows={arch.rows}
              schemaOf={schemaOf}
              canWrite={canWrite}
              empty={
                arch.none ? (needle ? t("ea.dependencies.noneFiltered") : t("ea.dependencies.noneEmpty")) : undefined
              }
            />
          </section>
          {(work.rows.length > 0 || work.paged) && (
            <section
              className="flex flex-col gap-2"
              aria-label={t("ea.dependencies.workItems.lavoro")}
              data-testid="dipendenze-lavoro"
            >
              <SectionTitle aside={work.count}>{t("ea.dependencies.workItems.lavoro")}</SectionTitle>
              <p className="m-0 max-w-3xl text-[12.5px] text-muted">{t("ea.dependencies.workItems.workHelp")}</p>
              {work.controls}
              <DependencyTable rows={work.rows} schemaOf={schemaOf} canWrite={canWrite} />
            </section>
          )}
          <ImportBlock kind="dependencies" canWrite={canWrite} />
        </>
      )}
      {canWrite && <SettingsPointer k="ea.order.typesPointer" />}
    </EaPage>
  );
}

/** Un'estremità che appartiene all'architettura: applicazione, asset logico, capability (o con un codice). */
const ARCH_TYPES = ["application", "logical_asset", "capability"];
function isArchNode(type: string, code: string | null): boolean {
  return ARCH_TYPES.includes(type) || !!code;
}

/** Una delle due tabelle, con le sue pagine. Il numero si scrive solo quando le righe ci sono tutte. */
function useDependencies(scope: "architecture" | "work", needle: string) {
  const [at, setAt] = useState({ needle, page: 0 });
  const page = at.needle === needle ? at.page : 0;
  const list = useQuery({
    queryKey: ["ea", "relations", "dependency", scope, needle, page],
    queryFn: () => eaApi.dependencies(scope, needle, page),
    placeholderData: keepPreviousData,
  });
  const rows = list.data?.items ?? [];
  const more = !!list.data?.more;
  const paged = page > 0 || more;
  return {
    rows,
    error: list.error,
    paged,
    none: !!list.data && !list.isPlaceholderData && rows.length === 0 && !paged,
    count: list.data && !paged && <span className="font-mono text-[11.5px] text-muted tabular">{rows.length}</span>,
    controls: <Pages page={page} more={more} busy={list.isFetching} change={(p) => setAt({ needle, page: p })} />,
  };
}

function DependencyTable({
  rows,
  schemaOf,
  canWrite,
  empty,
}: {
  rows: Relation[];
  schemaOf: Map<string, AttrField[]>;
  canWrite: boolean;
  empty?: string;
}) {
  const t = useT();
  const slice = usePages(rows, rows[0]?.id + "-" + rows.length);
  return (
    <div className="overflow-x-auto">
      {slice.controls}
      <table className="w-full min-w-[820px] border-collapse">
        <thead>
          <tr className="label h-9 text-left">
            <th scope="col" className="border-b-2 border-rule pr-3">
              {t("ea.dependencies.source")}
            </th>
            <th scope="col" className="border-b-2 border-rule px-3">
              {t("ea.dependencies.relation")}
            </th>
            <th scope="col" className="border-b-2 border-rule px-3">
              {t("ea.dependencies.target")}
            </th>
            <th scope="col" className="border-b-2 border-rule px-3">
              {t("ea.dependencies.attributes")}
            </th>
            <th scope="col" className="border-b-2 border-rule pl-3" />
          </tr>
        </thead>
        <tbody>
          {slice.items.map((r) => (
            <DependencyRow key={r.id} rel={r} fields={schemaOf.get(r.type) ?? []} canWrite={canWrite} />
          ))}
          {empty && (
            <tr>
              <td colSpan={5} className="py-8 text-muted">
                {empty}
              </td>
            </tr>
          )}
        </tbody>
      </table>
    </div>
  );
}

function NodeLink({
  id,
  keyStr,
  name,
  code,
  type,
  parent,
}: {
  id: string;
  keyStr: string;
  name: string;
  code: string | null;
  type: string;
  parent?: string | null;
}) {
  const t = useT();
  const tn = useTypeNames();
  const arch = isArchNode(type, code);
  const typeName = tn.name(type, type);
  return (
    <span className="flex min-w-0 flex-col">
      <Link to="/e/$key" params={{ key: keyStr || id }} className="font-medium text-fg no-underline hover:underline">
        {name}
        {code && <span className="ml-1.5 font-mono text-[11px] text-muted">{code}</span>}
      </Link>
      {/* Un oggetto di lavoro dice cos'è e di chi è: «Work package di PRJ-1 · PRJ-3». */}
      {!arch && (
        <span className="text-[11.5px] text-muted" data-testid="dipendenza-tipo">
          {parent ? t("ea.dependencies.workItems.di", { type: typeName, parent }) : typeName}
          {keyStr && <span className="font-mono"> · {keyStr}</span>}
        </span>
      )}
    </span>
  );
}

function DependencyRow({ rel, fields, canWrite }: { rel: Relation; fields: AttrField[]; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [editing, setEditing] = useState(false);
  const [attrs, setAttrs] = useState<Record<string, unknown>>(rel.attrs);
  const done = () => qc.invalidateQueries({ queryKey: ["ea"] });
  const save = useMutation({
    mutationFn: () => eaApi.updateRelation(rel.id, attrs),
    onSuccess: () => {
      setEditing(false);
      done();
    },
  });
  const remove = useMutation({ mutationFn: () => eaApi.deleteRelation(rel.id), onSuccess: done });
  return (
    <>
      <tr className="border-b border-hair align-top">
        <td className="py-2 pr-3">
          <NodeLink
            id={rel.source_id}
            keyStr={rel.source_key}
            name={rel.source_name}
            code={rel.source_code}
            type={rel.source_type}
            parent={rel.source_parent_key}
          />
        </td>
        <td className="px-3 py-2 text-[12.5px] whitespace-nowrap text-muted">{rel.type_name}</td>
        <td className="px-3 py-2">
          <NodeLink
            id={rel.target_id}
            keyStr={rel.target_key}
            name={rel.target_name}
            code={rel.target_code}
            type={rel.target_type}
            parent={rel.target_parent_key}
          />
        </td>
        <td className="px-3 py-2 text-[12.5px]">
          {fields
            .map((f) => [f, attrLabel(f, rel.attrs[f.key])] as const)
            .filter(([, v]) => v)
            .map(([f, v]) => (
              <span key={f.key} className="mr-3 inline-block">
                <span className="text-muted">{f.name}:</span> {v}
              </span>
            ))}
        </td>
        <td className="py-2 pl-3 text-right whitespace-nowrap">
          {canWrite && (
            <div className="flex flex-wrap justify-end gap-3 text-[12px]">
              {fields.length > 0 && (
                <button className="text-accent underline" onClick={() => setEditing(!editing)}>
                  {editing ? t("ea.dependencies.close") : t("ea.dependencies.edit")}
                </button>
              )}
              <ConfirmStep
                link
                danger
                className="whitespace-normal text-left"
                label={t("ea.dependencies.delete")}
                question={t("ea.dependencies.deleteQuestion", {
                  source: rel.source_name,
                  type: rel.type_name,
                  target: rel.target_name,
                })}
                confirmLabel={t("ea.dependencies.deleteConfirm")}
                effects={[t("ea.dependencies.deleteMap")]}
                disabled={remove.isPending}
                onConfirm={() => remove.mutate()}
              />
            </div>
          )}
        </td>
      </tr>
      {editing && (
        <tr className="border-b border-hair">
          <td colSpan={5} className="py-2">
            <form
              className="flex flex-wrap items-end gap-3"
              onSubmit={(e) => {
                e.preventDefault();
                save.mutate();
              }}
            >
              <AttrInputs fields={fields} value={attrs} onChange={setAttrs} idPrefix={rel.id} />
              <button className="btn btn-primary" disabled={save.isPending}>
                {t("ea.dependencies.save")}
              </button>
              <div className="basis-full">
                <ErrorNote error={save.error} />
              </div>
            </form>
          </td>
        </tr>
      )}
      {remove.error && (
        <tr>
          <td colSpan={5}>
            <ErrorNote error={remove.error} />
          </td>
        </tr>
      )}
    </>
  );
}

export function AttrInputs({
  fields,
  value,
  onChange,
  idPrefix,
}: {
  fields: AttrField[];
  value: Record<string, unknown>;
  onChange: (v: Record<string, unknown>) => void;
  idPrefix: string;
}) {
  const t = useT();
  return (
    <>
      {fields.map((f) => {
        const v = value[f.key];
        const set = (x: unknown) => onChange({ ...value, [f.key]: x === "" ? undefined : x });
        return (
          <label key={f.key} className="flex w-44 flex-col gap-1">
            <span className="label">{f.name}</span>
            {f.kind === "enum" ? (
              <Select className="field" value={String(v ?? "")} onChange={(e) => set(e.target.value)}>
                <option value="">—</option>
                {f.values?.map((o) => (
                  <option key={o} value={o}>
                    {attrLabel(f, o)}
                  </option>
                ))}
              </Select>
            ) : f.kind === "bool" ? (
              <Select
                className="field"
                value={v === undefined ? "" : v ? "yes" : "no"}
                onChange={(e) => set(e.target.value === "" ? "" : e.target.value === "yes")}
              >
                <option value="">—</option>
                <option value="yes">{t("ea.dependencies.yes")}</option>
                <option value="no">{t("ea.dependencies.no")}</option>
              </Select>
            ) : (
              <>
                <input
                  className="field"
                  inputMode={f.kind === "number" ? "decimal" : undefined}
                  list={f.values?.length ? `${idPrefix}-${f.key}` : undefined}
                  value={String(v ?? "")}
                  onChange={(e) => set(e.target.value)}
                />
                {f.values?.length ? (
                  <datalist id={`${idPrefix}-${f.key}`}>
                    {f.values.map((o) => (
                      <option key={o} value={o} label={attrLabel(f, o)} />
                    ))}
                  </datalist>
                ) : null}
              </>
            )}
          </label>
        );
      })}
    </>
  );
}

/** Nodi del grafo ammessi da un tipo (null = tutti). */
function allowed(nodes: GraphNode[], keys: string[] | null): GraphNode[] {
  return keys ? nodes.filter((n) => keys.includes(n.type)) : nodes;
}

export function NewDependency({ types, from, onDone }: { types: RelationType[]; from?: string; onDone?: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000 });
  const active = types.filter((t) => !t.archived);
  const [type, setType] = useState("");
  const [source, setSource] = useState(from ?? "");
  const [target, setTarget] = useState("");
  const [attrs, setAttrs] = useState<Record<string, unknown>>({});
  const rt = active.find((x) => x.key === type) ?? active[0];
  const nodes = (graph.data?.nodes ?? []).filter((n) => n.state_category !== "done");
  const create = useSingleSubmission({
    mutationFn: () => eaApi.createRelation(rt!.key, source, target, attrs),
    onSuccess: () => {
      setTarget("");
      setAttrs({});
      qc.invalidateQueries({ queryKey: ["ea"] });
      onDone?.();
    },
  });
  if (!rt) return null;
  const opts = (list: GraphNode[]) =>
    list.map((n) => (
      <option key={n.id} value={n.id}>
        {n.name}
        {n.code ? ` (${n.code})` : ""} · {n.type_name}
      </option>
    ));
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <SectionTitle>{t("ea.dependencies.new")}</SectionTitle>
      <div className="flex flex-wrap items-end gap-3">
        {!from && (
          <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
            <span className="label">{t("ea.dependencies.source")}</span>
            <Select className="field" required value={source} onChange={(e) => setSource(e.target.value)}>
              <option value="">{t("ea.dependencies.choose")}</option>
              {opts(allowed(nodes, rt.source_types))}
            </Select>
          </label>
        )}
        <label className="flex w-52 flex-col gap-1">
          <span className="label">{t("ea.dependencies.relation")}</span>
          <Select
            className="field"
            value={rt.key}
            onChange={(e) => {
              setType(e.target.value);
              setAttrs({});
            }}
          >
            {active.map((x) => (
              <option key={x.key} value={x.key}>
                {x.outward_name}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{t("ea.dependencies.target")}</span>
          <Select className="field" required value={target} onChange={(e) => setTarget(e.target.value)}>
            <option value="">{t("ea.dependencies.choose")}</option>
            {opts(allowed(nodes, rt.target_types).filter((n) => n.id !== source))}
          </Select>
        </label>
      </div>
      {source && target && (
        <div className="rounded border border-hair p-3 text-[13px]">
          <strong>
            {nodes.find((n) => n.id === source)?.name} · {rt.outward_name} · {nodes.find((n) => n.id === target)?.name}
          </strong>
          <div>
            {DIRECTIONS[rt.impact_direction]} · {t("ea.dependencies.registerEffect")}
          </div>
        </div>
      )}
      {rt.attrs_schema && rt.attrs_schema.fields.length > 0 && (
        <div className="flex flex-wrap items-end gap-3">
          <AttrInputs fields={rt.attrs_schema.fields} value={attrs} onChange={setAttrs} idPrefix={`nuova-${rt.key}`} />
        </div>
      )}
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={create.isPending || !source || !target}>
          {t("ea.dependencies.add")}
        </button>
      </div>
      <ErrorNote error={create.error} />
    </form>
  );
}

export function RelationTypes({ types, canWrite }: { types: RelationType[]; canWrite: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const graph = useQuery({ queryKey: ["ea", "graph"], queryFn: eaApi.graph, staleTime: 30_000 });
  const nodeTypes = graph.data?.node_types ?? [];
  const typeName = (k: string) => nodeTypes.find((x) => x.key === k)?.name ?? k;
  const [open, setOpen] = useState(false);
  const [f, setF] = useState({
    key: "",
    outward_name: "",
    inward_name: "",
    impact_direction: "forward",
    source: "application",
    target: "application",
    attrs: true,
  });
  const create = useSingleSubmission({
    mutationFn: () => {
      const std = types.find((x) => x.key === "calls_api")?.attrs_schema ?? undefined;
      return eaApi.createRelationType({
        key: f.key,
        outward_name: f.outward_name,
        inward_name: f.inward_name,
        category: "dependency",
        impact_direction: f.impact_direction,
        source_types: f.source ? [f.source] : [],
        target_types: f.target ? [f.target] : [],
        attrs_schema: f.attrs ? std : undefined,
      });
    },
    onSuccess: () => {
      setOpen(false);
      qc.invalidateQueries({ queryKey: ["ea"] });
    },
  });
  const archive = useMutation({
    mutationFn: (x: RelationType) => eaApi.updateRelationType(x.key, { archived: !x.archived }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ea"] }),
  });
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle
        aside={
          canWrite &&
          !open && (
            <button className="text-[12px] text-accent underline" onClick={() => setOpen(true)}>
              {t("ea.dependencies.newType")}
            </button>
          )
        }
      >
        {t("ea.dependencies.types")}
      </SectionTitle>
      {open && (
        <form
          className="flex flex-wrap items-end gap-3 border-l-2 border-accent pl-4"
          onSubmit={(e) => {
            e.preventDefault();
            create.mutate();
          }}
        >
          <label className="flex w-40 flex-col gap-1">
            <span className="label">{t("ea.dependencies.key")}</span>
            <input
              className="field font-mono"
              required
              pattern="[a-z][a-z0-9_]*"
              value={f.key}
              onChange={(e) => setF({ ...f, key: e.target.value })}
              placeholder={t("ea.dependencies.keyPlaceholder")}
            />
          </label>
          <label className="flex w-48 flex-col gap-1">
            <span className="label">{t("ea.dependencies.outwardName")}</span>
            <input
              className="field"
              required
              value={f.outward_name}
              onChange={(e) => setF({ ...f, outward_name: e.target.value })}
              placeholder={t("ea.dependencies.outwardPlaceholder")}
            />
          </label>
          <label className="flex w-48 flex-col gap-1">
            <span className="label">{t("ea.dependencies.inwardName")}</span>
            <input
              className="field"
              required
              value={f.inward_name}
              onChange={(e) => setF({ ...f, inward_name: e.target.value })}
              placeholder={t("ea.dependencies.inwardPlaceholder")}
            />
          </label>
          <label className="flex w-64 flex-col gap-1">
            <span className="label">{t("ea.dependencies.whoDepends")}</span>
            <Select
              className="field"
              value={f.impact_direction}
              onChange={(e) => setF({ ...f, impact_direction: e.target.value })}
            >
              {Object.entries(DIRECTIONS).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </Select>
          </label>
          {(["source", "target"] as const).map((end) => (
            <label key={end} className="flex w-44 flex-col gap-1">
              <span className="label">
                {end === "source" ? t("ea.dependencies.allowedSource") : t("ea.dependencies.allowedTarget")}
              </span>
              <Select className="field" value={f[end]} onChange={(e) => setF({ ...f, [end]: e.target.value })}>
                <option value="">{t("ea.dependencies.anyType")}</option>
                {nodeTypes.map((nt) => (
                  <option key={nt.key} value={nt.key}>
                    {nt.name}
                  </option>
                ))}
              </Select>
            </label>
          ))}
          <label className="flex items-center gap-2 pb-2">
            <input type="checkbox" checked={f.attrs} onChange={(e) => setF({ ...f, attrs: e.target.checked })} />
            {t("ea.dependencies.standardAttrs")}
          </label>
          <button className="btn btn-primary" disabled={create.isPending}>
            {t("ea.dependencies.create")}
          </button>
          <button type="button" className="btn" onClick={() => setOpen(false)}>
            {t("ea.dependencies.cancel")}
          </button>
          <div className="basis-full">
            <ErrorNote error={create.error} />
          </div>
        </form>
      )}
      <div className="overflow-x-auto">
        <table className="w-full min-w-[760px] border-collapse text-[12.5px]">
          <thead>
            <tr className="label h-9 text-left">
              <th scope="col" className="border-b-2 border-rule pr-3">
                {t("ea.dependencies.relation")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.dependencies.category")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.dependencies.allowedTypes")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.dependencies.impact")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3">
                {t("ea.dependencies.attributes")}
              </th>
              <th scope="col" className="border-b-2 border-rule px-3 text-right">
                {t("ea.dependencies.uses")}
              </th>
              <th scope="col" className="border-b-2 border-rule pl-3" />
            </tr>
          </thead>
          <tbody>
            {types.map((rt) => (
              <tr key={rt.key} className={`border-b border-hair ${rt.archived ? "text-muted" : ""}`}>
                <td className="py-1.5 pr-3">
                  <span className="font-medium">{rt.outward_name}</span>{" "}
                  <span className="text-muted">/ {rt.inward_name}</span>
                  <span className="ml-2 font-mono text-[11px] text-muted">{rt.key}</span>
                </td>
                <td className="px-3 py-1.5">{CATEGORIES[rt.category] ?? rt.category}</td>
                <td className="px-3 py-1.5">
                  {(rt.source_types ?? []).map(typeName).join(", ") || t("ea.dependencies.any")} →{" "}
                  {(rt.target_types ?? []).map(typeName).join(", ") || t("ea.dependencies.any")}
                </td>
                <td className="px-3 py-1.5">{DIRECTIONS[rt.impact_direction]}</td>
                <td className="px-3 py-1.5">{rt.attrs_schema?.fields.map((x) => x.name).join(", ") || "—"}</td>
                <td className="px-3 py-1.5 text-right font-mono">{rt.relations}</td>
                <td className="py-1.5 pl-3 text-right">
                  {canWrite && (
                    <button
                      className="touch-44 whitespace-nowrap text-[12px] text-muted underline hover:text-fg"
                      disabled={archive.isPending}
                      onClick={() => archive.mutate(rt)}
                    >
                      {rt.archived ? t("ea.dependencies.reactivate") : t("ea.dependencies.archive")}
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <ErrorNote error={archive.error} />
    </section>
  );
}
