// Rischi e incidenti → Entità del gruppo: le entità del registro delle informazioni DORA (chi lo
// tiene, entità finanziarie nel perimetro con LEI, paese, tipo, autorità competente, date ed entità
// madre) e i contratti che usano. Si modificano con risk.admin; l'export per entità usa lo stesso
// registro CSV dei fornitori (grain entity ed entity_contract).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { riskApi, type Entity, type EntityInput } from "../../api/riskApi";
import { ErrorNote, SectionTitle, date, Loading, useSingleSubmission } from "../../components/ui";
import { EmptyState } from "../../components/emptyState";
import { tr } from "../../i18n/core";
import { Markdown } from "../../components/markdown";

export default function EntitiesTab() {
  const view = useQuery({ queryKey: ["risk", "entities"], queryFn: riskApi.entities });
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<string | null>(null);
  const d = view.data;
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{tr("entities.intro")}</p>
      {d?.can_edit && !creating && (
        <button className="btn btn-primary self-start" onClick={() => setCreating(true)}>
          {tr("entities.new")}
        </button>
      )}
      {creating && d && <EntityForm types={d.entity_types} onDone={() => setCreating(false)} />}
      <ErrorNote error={view.error} />
      {!d && !view.error && <Loading className="m-0 text-muted" />}
      {d && d.items.length === 0 && !creating && <EmptyState title={tr("entities.tab")} text={tr("entities.none")} />}
      {d && d.items.length > 0 && (
        <ul
          className="m-0 flex list-none flex-col gap-0 p-0"
          aria-label={tr("entities.tab")}
          data-testid="entita-elenco"
        >
          {d.items.map((e) =>
            editing === e.id ? (
              <li key={e.id} className="border-b border-hair py-3">
                <EntityForm types={d.entity_types} entity={e} onDone={() => setEditing(null)} />
              </li>
            ) : (
              <EntityRow key={e.id} e={e} canEdit={d.can_edit} onEdit={() => setEditing(e.id)} />
            ),
          )}
        </ul>
      )}
      <section className="flex flex-col gap-2" aria-label={tr("entities.export.title")}>
        <SectionTitle>{tr("entities.export.title")}</SectionTitle>
        <p className="m-0 max-w-3xl text-[13px] text-muted">{tr("entities.export.hint")}</p>
        <div className="flex flex-wrap gap-2">
          <a
            className="btn no-underline"
            download
            href={riskApi.registerCSV(
              [
                "register.lei",
                "entity.lei",
                "entity.name",
                "entity.country",
                "entity.type",
                "entity.authority",
                "entity.included_on",
                "entity.excluded_on",
                "entity.parent_lei",
                "entity.parent_name",
              ],
              "entity",
            )}
          >
            {tr("entities.export.list")}
          </a>
          <a
            className="btn no-underline"
            download
            href={riskApi.registerCSV(
              [
                "entity.lei",
                "entity.name",
                "contract.reference",
                "contract.service_type",
                "provider.name",
                "provider.lei",
                "functions.critical",
              ],
              "entity_contract",
            )}
          >
            {tr("entities.export.uses")}
          </a>
        </div>
      </section>
    </>
  );
}

function EntityRow({ e, canEdit, onEdit }: { e: Entity; canEdit: boolean; onEdit: () => void }) {
  const qc = useQueryClient();
  const del = useMutation({
    mutationFn: () => riskApi.deleteEntity(e.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["risk"] }),
  });
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-3 text-[13px]" data-testid={`entita-${e.lei}`}>
      <p className="m-0 flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="font-semibold">{e.name}</span>
        <span className="font-mono text-[12px] text-muted">
          {tr("entities.col.lei")} {e.lei}
        </span>
        {e.is_register_holder && (
          <span className="border border-accent px-1 text-[11px] font-semibold text-accent">
            {tr("entities.holder")}
          </span>
        )}
        <span className={e.in_scope ? "text-ok" : "text-muted"}>
          {e.in_scope ? tr("entities.in_scope") : tr("entities.out_of_scope")}
        </span>
        {canEdit && (
          <span
            className="ml-auto flex gap-3 text-[12px]"
            role="group"
            aria-label={tr("entities.actions", { name: e.name })}
          >
            <button className="text-accent underline" onClick={onEdit}>
              {tr("entities.edit")}
            </button>
            <button
              className="text-muted underline hover:text-danger"
              disabled={del.isPending}
              onClick={() => {
                if (window.confirm(tr("entities.delete_confirm", { name: e.name }))) del.mutate();
              }}
            >
              {tr("entities.delete")}
            </button>
          </span>
        )}
      </p>
      <dl className="m-0 grid grid-cols-1 gap-x-6 gap-y-0.5 sm:grid-cols-[max-content_1fr]">
        {e.entity_type && <Pair k={tr("entities.form.type")} v={e.entity_type} />}
        {e.country && <Pair k={tr("entities.col.country")} v={e.country} />}
        {e.competent_authority && <Pair k={tr("entities.col.authority")} v={e.competent_authority} />}
        {(e.included_on || e.excluded_on) && (
          <Pair
            k={tr("entities.col.perimeter")}
            v={[
              e.included_on ? tr("entities.from", { date: date(e.included_on) }) : "",
              e.excluded_on ? tr("entities.until", { date: date(e.excluded_on) }) : "",
            ]
              .filter(Boolean)
              .join(" ")}
          />
        )}
        {(e.parent_lei || e.parent_name) && (
          <Pair
            k={tr("entities.col.parent")}
            v={[e.parent_name, e.parent_lei ? `(${e.parent_lei})` : ""].filter(Boolean).join(" ")}
          />
        )}
        {e.contracts.length > 0 && (
          <div className="contents">
            <dt className="text-muted">{tr("entities.col.contracts")}</dt>
            <dd className="m-0 flex flex-wrap gap-x-3">
              {e.contracts.map((c) => (
                <Link
                  key={c.id}
                  to="/e/$key"
                  params={{ key: c.provider_key }}
                  className="text-accent no-underline hover:underline"
                >
                  <span className="font-mono text-[12px]">{c.reference}</span> · {c.provider}
                </Link>
              ))}
            </dd>
          </div>
        )}
      </dl>
      {e.notes && (
        <div className="text-muted">
          <Markdown text={e.notes} />
        </div>
      )}
      <ErrorNote error={del.error} />
    </li>
  );
}

function Pair({ k, v }: { k: string; v: string }) {
  return (
    <div className="contents">
      <dt className="text-muted">{k}</dt>
      <dd className="m-0">{v}</dd>
    </div>
  );
}

function EntityForm({ types, entity, onDone }: { types: string[]; entity?: Entity; onDone: () => void }) {
  const qc = useQueryClient();
  const [f, setF] = useState({
    lei: entity?.lei ?? "",
    name: entity?.name ?? "",
    country: entity?.country ?? "IT",
    entity_type: entity?.entity_type ?? "",
    competent_authority: entity?.competent_authority ?? "",
    is_register_holder: entity?.is_register_holder ?? false,
    parent_lei: entity?.parent_lei ?? "",
    parent_name: entity?.parent_name ?? "",
    included_on: entity?.included_on ?? "",
    excluded_on: entity?.excluded_on ?? "",
    notes: entity?.notes ?? "",
  });
  const set = (k: keyof typeof f) => (e: { target: { value: string } }) => setF((x) => ({ ...x, [k]: e.target.value }));
  const save = useSingleSubmission({
    mutationFn: () => {
      const body: EntityInput = {
        ...f,
        lei: f.lei.trim().toUpperCase(),
        parent_lei: f.parent_lei.trim().toUpperCase(),
      };
      return entity ? riskApi.updateEntity(entity.id, body) : riskApi.createEntity(body);
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["risk"] });
      onDone();
    },
  });
  const title = entity ? tr("entities.form.title_edit", { name: entity.name }) : tr("entities.form.title_new");
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent pl-4"
      aria-label={title}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <div className="flex flex-wrap gap-3">
        <label className="flex w-full flex-col gap-1 sm:w-60">
          <span className="label">{tr("entities.form.lei")}</span>
          <input
            className="field font-mono uppercase"
            required
            value={f.lei}
            onChange={set("lei")}
            maxLength={20}
            aria-describedby="entita-lei-aiuto"
          />
        </label>
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{tr("entities.form.name")}</span>
          <input className="field" required value={f.name} onChange={set("name")} />
        </label>
        <label className="flex w-20 flex-col gap-1">
          <span className="label">{tr("entities.form.country")}</span>
          <input className="field font-mono uppercase" value={f.country} onChange={set("country")} maxLength={2} />
        </label>
      </div>
      <p id="entita-lei-aiuto" className="m-0 -mt-2 text-[12px] text-muted">
        {tr("entities.form.lei_hint")}
      </p>
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
          <span className="label">{tr("entities.form.type")}</span>
          <input className="field" list="entita-tipi" value={f.entity_type} onChange={set("entity_type")} />
          <datalist id="entita-tipi">
            {types.map((t) => (
              <option key={t} value={t} />
            ))}
          </datalist>
        </label>
        <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
          <span className="label">{tr("entities.form.authority")}</span>
          <input className="field" value={f.competent_authority} onChange={set("competent_authority")} />
        </label>
      </div>
      <label className="flex items-center gap-2 text-[13px]">
        <input
          type="checkbox"
          checked={f.is_register_holder}
          onChange={(e) => setF((x) => ({ ...x, is_register_holder: e.target.checked }))}
        />
        {tr("entities.form.holder")}
      </label>
      <div className="flex flex-wrap gap-3">
        <label className="flex w-full flex-col gap-1 sm:w-60">
          <span className="label">{tr("entities.form.parent_lei")}</span>
          <input
            className="field font-mono uppercase"
            value={f.parent_lei}
            onChange={set("parent_lei")}
            maxLength={20}
          />
        </label>
        <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
          <span className="label">{tr("entities.form.parent_name")}</span>
          <input
            className="field"
            value={f.parent_name}
            onChange={set("parent_name")}
            aria-describedby="entita-madre-aiuto"
          />
        </label>
      </div>
      <p id="entita-madre-aiuto" className="m-0 -mt-2 text-[12px] text-muted">
        {tr("entities.form.parent_hint")}
      </p>
      <div className="flex flex-wrap gap-3">
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{tr("entities.form.included")}</span>
          <input className="field" type="date" value={f.included_on} onChange={set("included_on")} />
        </label>
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{tr("entities.form.excluded")}</span>
          <input className="field" type="date" value={f.excluded_on} onChange={set("excluded_on")} />
        </label>
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{tr("entities.form.notes")}</span>
        <textarea className="field min-h-12" value={f.notes} onChange={set("notes")} />
      </label>
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {entity ? tr("entities.form.save") : tr("entities.form.create")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {tr("entities.form.cancel")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}
