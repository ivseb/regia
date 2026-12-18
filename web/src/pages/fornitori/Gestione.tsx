// Configurazione → Fornitori e affidamenti (internal/api/suppliers.go): chi amministra
// l'organizzazione o DevSecOps aggiunge i fornitori, ne invita le persone e affida loro le
// applicazioni del catalogo, sempre con una data di fine (al massimo un anno). Le persone del
// fornitore entrano con il secondo fattore e vedono solo le vulnerabilità delle applicazioni
// affidate, finché l'affidamento è in corso (portale in Portale.tsx).
import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { ApiError, api } from "../../api";
import { absoluteLink, type OneTimeLink } from "../../adminApi";
import { fornitoriApi, type Assignment, type Supplier, type SupplierDetail } from "../../fornitoriApi";
import { fineProposta } from "../../fornitoriModel";
import { PageHeader } from "../../shell";
import { EntitySelect } from "../../select";
import { ErrorNote, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";
import { ConfirmButton, CopyBox, KV, SidePanel, Tag, dateTime } from "../adminUi";
import { StatoAffidamento, giornoTesto } from "./parti";

const NEW = "nuovo";

function invalidate(qc: ReturnType<typeof useQueryClient>) {
  for (const k of ["suppliers", "supplier", "supplier-assignments"]) void qc.invalidateQueries({ queryKey: [k] });
}

export function FornitoriPage({ selected }: { selected?: string }) {
  const t = useT();
  const navigate = useNavigate();
  const select = (sel?: string) => navigate({ to: "/configurazione/fornitori", search: { sel }, replace: true });
  const list = useQuery({ queryKey: ["suppliers"], queryFn: fornitoriApi.list });
  const [archived, setArchived] = useState(false);
  const header = <PageHeader path={t("fornitori.gestione.path")} title={t("fornitori.gestione.title")} />;
  if (list.error instanceof ApiError && list.error.status === 403) {
    return (
      <>
        {header}
        <p className="px-4 text-muted md:px-7">{t("fornitori.gestione.forbidden")}</p>
      </>
    );
  }
  const all = list.data?.items ?? [];
  const items = all.filter((s) => archived || !s.archived_at);
  const hidden = all.length - items.length;
  return (
    <>
      {header}
      <p className="m-0 max-w-3xl px-4 pb-4 text-muted md:px-7">{t("fornitori.gestione.intro")}</p>
      <div className="flex flex-wrap items-center gap-3 border-y border-hair px-4 py-3 md:px-7">
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={archived} onChange={(e) => setArchived(e.target.checked)} />
          <span>{t("fornitori.gestione.showArchived")}</span>
          {hidden > 0 && <span className="font-mono text-[11.5px] text-muted tabular">({hidden})</span>}
        </label>
        <button className="btn btn-primary ml-auto" onClick={() => select(NEW)}>
          {t("fornitori.gestione.add")}
        </button>
      </div>
      <div className="flex flex-wrap">
        <div className="min-w-0 flex-[999_1_560px] px-4 pb-10 md:px-7">
          <ErrorNote error={list.error} />
          <table className="w-full border-collapse tabular">
            <thead>
              <tr className="label h-9 text-left">
                <th scope="col" className="border-b-2 border-rule pr-3">
                  {t("fornitori.gestione.col.supplier")}
                </th>
                <th scope="col" className="hidden border-b-2 border-rule px-3 sm:table-cell">
                  {t("fornitori.gestione.col.people")}
                </th>
                <th scope="col" className="border-b-2 border-rule px-3">
                  {t("fornitori.gestione.col.apps")}
                </th>
                <th scope="col" className="hidden border-b-2 border-rule pl-3 md:table-cell">
                  {t("fornitori.gestione.col.nextEnd")}
                </th>
              </tr>
            </thead>
            <tbody>
              {items.map((s) => (
                <SupplierRow key={s.id} s={s} on={selected === s.id} onSelect={() => select(s.id)} />
              ))}
              {!list.isPending && items.length === 0 && (
                <tr>
                  <td colSpan={4} className="py-8 text-muted">
                    {t("fornitori.gestione.empty")}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        {selected && (
          <div
            className="flex min-w-0 flex-[1_1_420px] md:sticky md:top-0 md:max-h-screen md:self-start md:overflow-y-auto"
            data-testid="pannello-fornitore"
          >
            <SidePanel label={t("fornitori.gestione.panel")} onClose={() => select(undefined)}>
              {selected === NEW ? (
                <NewSupplier onDone={(id) => select(id)} />
              ) : (
                <SupplierPanel key={selected} id={selected} />
              )}
            </SidePanel>
          </div>
        )}
      </div>
    </>
  );
}

function SupplierRow({ s, on, onSelect }: { s: Supplier; on: boolean; onSelect: () => void }) {
  const t = useT();
  return (
    <tr className={`border-b border-hair align-top ${on ? "bg-sel" : "hover:bg-sel/50"}`}>
      <td className="py-2.5 pr-3">
        <button
          className="min-h-11 text-left font-medium text-fg hover:underline md:min-h-0"
          aria-current={on ? "true" : undefined}
          onClick={onSelect}
        >
          {s.name}
        </button>
        {s.archived_at && (
          <span className="ml-2">
            <Tag>{t("fornitori.gestione.archived")}</Tag>
          </span>
        )}
        {s.note && <span className="block text-[12px] break-words text-muted">{s.note}</span>}
      </td>
      <td className="hidden px-3 py-2.5 sm:table-cell">{s.people}</td>
      <td className="px-3 py-2.5">{s.active_applications}</td>
      <td className="hidden py-2.5 pl-3 text-[12.5px] md:table-cell">
        {s.next_end ? giornoTesto(s.next_end) : <span className="text-muted">—</span>}
      </td>
    </tr>
  );
}

function NewSupplier({ onDone }: { onDone: (id?: string) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [note, setNote] = useState("");
  const create = useMutation({
    mutationFn: () => fornitoriApi.create({ name, note }),
    onSuccess: (s) => {
      invalidate(qc);
      onDone(s.id);
    },
  });
  function submit(e: FormEvent) {
    e.preventDefault();
    create.mutate();
  }
  return (
    <form onSubmit={submit} className="flex flex-col gap-4">
      <SectionTitle>{t("fornitori.gestione.new.title")}</SectionTitle>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.name")}</span>
        <input className="field" required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.note")}</span>
        <textarea className="field min-h-20" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
        <span className="text-[12px] text-muted">{t("fornitori.gestione.noteHelp")}</span>
      </label>
      <ErrorNote error={create.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={create.isPending || !name.trim()}>
          {t("fornitori.gestione.new.save")}
        </button>
        <button type="button" className="btn" onClick={() => onDone(undefined)}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}

function SupplierPanel({ id }: { id: string }) {
  const t = useT();
  const qc = useQueryClient();
  const d = useQuery({ queryKey: ["supplier", id], queryFn: () => fornitoriApi.get(id) });
  const [editing, setEditing] = useState(false);
  const archive = useMutation({
    mutationFn: (on: boolean) => fornitoriApi.update(id, { archived: on }),
    onSuccess: () => invalidate(qc),
  });
  if (d.error) return <ErrorNote error={d.error} />;
  if (!d.data) return null;
  const { supplier: s } = d.data;
  return (
    <div className="flex flex-col gap-6">
      {editing ? (
        <EditSupplier s={s} onDone={() => setEditing(false)} />
      ) : (
        <div className="flex flex-col gap-1">
          <h2 className="m-0 flex flex-wrap items-baseline gap-2 text-[22px] font-bold">
            {s.name}
            <button
              type="button"
              className="text-[12px] font-normal text-muted underline"
              onClick={() => setEditing(true)}
            >
              {t("fornitori.gestione.edit")}
            </button>
          </h2>
          {s.note && <p className="m-0 break-words text-muted">{s.note}</p>}
          {s.archived_at && (
            <p className="m-0 border-l-2 border-flag pl-3 text-[12.5px]">
              {t("fornitori.gestione.archivedNote", { date: dateTime(s.archived_at) })}
            </p>
          )}
        </div>
      )}
      <Assignments detail={d.data} />
      <People detail={d.data} />
      <section className="flex flex-col gap-2">
        <SectionTitle>
          {s.archived_at ? t("fornitori.gestione.reactivate.title") : t("fornitori.gestione.archive.title")}
        </SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">
          {s.archived_at ? t("fornitori.gestione.reactivate.help") : t("fornitori.gestione.archive.help")}
        </p>
        <div>
          {s.archived_at ? (
            <button className="btn py-1.5" disabled={archive.isPending} onClick={() => archive.mutate(false)}>
              {t("fornitori.gestione.reactivate.button")}
            </button>
          ) : (
            <ConfirmButton
              danger
              label={t("fornitori.gestione.archive.button")}
              confirm={t("fornitori.gestione.archive.confirm")}
              pending={archive.isPending}
              onConfirm={() => archive.mutate(true)}
            />
          )}
        </div>
        <ErrorNote error={archive.error} />
      </section>
    </div>
  );
}

function EditSupplier({ s, onDone }: { s: Supplier; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [name, setName] = useState(s.name);
  const [note, setNote] = useState(s.note);
  const save = useMutation({
    mutationFn: () => fornitoriApi.update(s.id, { name, note }),
    onSuccess: () => {
      invalidate(qc);
      onDone();
    },
  });
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.name")}</span>
        <input className="field" required maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.note")}</span>
        <textarea className="field min-h-20" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      <ErrorNote error={save.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary py-1.5" disabled={save.isPending || !name.trim()}>
          {t("fornitori.gestione.save")}
        </button>
        <button type="button" className="btn py-1.5" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------------
// Applicazioni affidate

function Assignments({ detail }: { detail: SupplierDetail }) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const archived = !!detail.supplier.archived_at;
  const open = detail.assignments.filter((a) => a.state === "active" || a.state === "scheduled");
  const past = detail.assignments.filter((a) => a.state === "expired" || a.state === "revoked");
  return (
    <section className="flex flex-col gap-2" aria-labelledby="affidamenti">
      <SectionTitle
        aside={
          !archived &&
          !adding && (
            <button type="button" className="text-[12px] text-accent underline" onClick={() => setAdding(true)}>
              {t("fornitori.gestione.assign.open")}
            </button>
          )
        }
      >
        <span id="affidamenti">{t("fornitori.gestione.assignments")}</span>
      </SectionTitle>
      {adding && <AssignForm supplierId={detail.supplier.id} onDone={() => setAdding(false)} />}
      {open.length === 0 && !adding && <p className="m-0 text-muted">{t("fornitori.gestione.assignments.none")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {open.map((a) => (
          <AssignmentRow key={a.id} a={a} />
        ))}
      </ul>
      {past.length > 0 && (
        <details>
          <summary className="cursor-pointer text-[12.5px] text-muted">
            {t("fornitori.gestione.assignments.past", { count: past.length })}
          </summary>
          <ul className="m-0 flex list-none flex-col p-0">
            {past.map((a) => (
              <AssignmentRow key={a.id} a={a} />
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}

function AssignmentRow({ a }: { a: Assignment }) {
  const t = useT();
  const qc = useQueryClient();
  const [revoking, setRevoking] = useState(false);
  const [note, setNote] = useState("");
  const revoke = useMutation({
    mutationFn: () => fornitoriApi.revoke(a.id, note),
    onSuccess: () => {
      setRevoking(false);
      invalidate(qc);
    },
  });
  const live = a.state === "active" || a.state === "scheduled";
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-2.5" data-testid="affidamento">
      <div className="flex flex-wrap items-baseline gap-x-2">
        <Link to="/e/$key" params={{ key: a.application_key }} className="font-semibold">
          {a.application}
        </Link>
        <span className="font-mono text-[11.5px] text-muted">{a.application_key}</span>
      </div>
      <StatoAffidamento a={a} />
      {a.note && <span className="text-[12.5px] break-words text-muted">{a.note}</span>}
      {a.state === "revoked" && a.revoke_note && (
        <span className="text-[12.5px] break-words text-muted">
          {t("fornitori.gestione.revokeNoteShown", { note: a.revoke_note })}
        </span>
      )}
      {live && !revoking && (
        <div>
          <button
            type="button"
            className="text-[12px] text-muted underline hover:text-fg"
            onClick={() => setRevoking(true)}
          >
            {t("fornitori.gestione.revoke.open")}
          </button>
        </div>
      )}
      {revoking && (
        <form
          className="flex flex-col gap-2 border-l-2 border-danger pl-3"
          onSubmit={(e) => {
            e.preventDefault();
            revoke.mutate();
          }}
        >
          <p className="m-0 text-[12.5px]">
            {t("fornitori.gestione.revoke.help", { supplier: a.supplier, application: a.application })}
          </p>
          <label className="flex flex-col gap-1">
            <span className="label">{t("fornitori.gestione.revoke.note")}</span>
            <input className="field" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
          </label>
          <ErrorNote error={revoke.error} />
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-danger py-1.5" disabled={revoke.isPending}>
              {t("fornitori.gestione.revoke.confirm")}
            </button>
            <button type="button" className="btn py-1.5" onClick={() => setRevoking(false)}>
              {t("common.cancel")}
            </button>
          </div>
        </form>
      )}
    </li>
  );
}

function AssignForm({ supplierId, onDone }: { supplierId: string; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const limits = fineProposta();
  const [app, setApp] = useState("");
  const [ends, setEnds] = useState(limits.proposta);
  const [note, setNote] = useState("");
  const assign = useMutation({
    // Il selettore restituisce l'identificativo dell'applicazione; l'API vuole la chiave (APP-3).
    mutationFn: async () => {
      const d = await api.element(app);
      return fornitoriApi.assign(supplierId, { application: d.element.key, ends_on: ends, note });
    },
    onSuccess: () => {
      invalidate(qc);
      onDone();
    },
  });
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent bg-sel px-4 py-3"
      onSubmit={(e) => {
        e.preventDefault();
        assign.mutate();
      }}
    >
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.assign.application")}</span>
        <EntitySelect
          kind="application"
          className="field min-w-0"
          required
          value={app}
          onChange={setApp}
          aria-label={t("fornitori.gestione.assign.application")}
        />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.assign.endsOn")}</span>
        <input
          className="field max-w-xs"
          type="date"
          required
          min={limits.minima}
          max={limits.massima}
          value={ends}
          onChange={(e) => setEnds(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("fornitori.gestione.assign.endsHelp")}</span>
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.assign.note")}</span>
        <input className="field" maxLength={2000} value={note} onChange={(e) => setNote(e.target.value)} />
      </label>
      <ErrorNote error={assign.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary py-1.5" disabled={assign.isPending || !app || !ends}>
          {t("fornitori.gestione.assign.save")}
        </button>
        <button type="button" className="btn py-1.5" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}

// ---------------------------------------------------------------------------
// Persone del fornitore

const PERSON_STATUS: Record<string, "ok" | "flag" | "danger" | "muted"> = {
  active: "ok",
  invited: "flag",
  suspended: "danger",
};

function People({ detail }: { detail: SupplierDetail }) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const archived = !!detail.supplier.archived_at;
  const status = (s: string) =>
    s === "active"
      ? t("fornitori.gestione.person.active")
      : s === "invited"
        ? t("fornitori.gestione.person.invited")
        : s === "suspended"
          ? t("fornitori.gestione.person.suspended")
          : s;
  return (
    <section className="flex flex-col gap-2" aria-labelledby="persone-fornitore">
      <SectionTitle
        aside={
          !archived &&
          !adding && (
            <button type="button" className="text-[12px] text-accent underline" onClick={() => setAdding(true)}>
              {t("fornitori.gestione.invite.open")}
            </button>
          )
        }
      >
        <span id="persone-fornitore">{t("fornitori.gestione.people")}</span>
      </SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("fornitori.gestione.people.help")}</p>
      {adding && <InviteForm supplierId={detail.supplier.id} onDone={() => setAdding(false)} />}
      {detail.people.length === 0 && !adding && <p className="m-0 text-muted">{t("fornitori.gestione.people.none")}</p>}
      <dl className="m-0">
        {detail.people.map((p) => (
          <KV key={p.id} label={p.display_name}>
            <span className="break-all">{p.email}</span>{" "}
            <Tag tone={PERSON_STATUS[p.status] ?? "muted"}>{status(p.status)}</Tag>
          </KV>
        ))}
      </dl>
    </section>
  );
}

function InviteForm({ supplierId, onDone }: { supplierId: string; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [email, setEmail] = useState("");
  const [name, setName] = useState("");
  const [mode, setMode] = useState<"invite" | "create">("invite");
  const add = useMutation({
    mutationFn: () => fornitoriApi.addMember(supplierId, { email: email.trim(), display_name: name, mode }),
    onSuccess: () => invalidate(qc),
  });
  if (add.data) {
    return add.data.link ? (
      <LinkResult link={add.data.link} emailed={add.data.emailed} onDone={onDone} />
    ) : (
      <div role="status" className="flex flex-col gap-2 border-l-2 border-accent bg-sel px-4 py-3">
        <span>
          {add.data.new_account
            ? t("fornitori.gestione.invite.createdNoLink")
            : t("fornitori.gestione.invite.existingAccount")}
        </span>
        <div>
          <button type="button" className="btn py-1.5" onClick={onDone}>
            {t("common.done")}
          </button>
        </div>
      </div>
    );
  }
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-accent bg-sel px-4 py-3"
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate();
      }}
    >
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.invite.email")}</span>
        <input
          className="field"
          type="email"
          required
          autoComplete="off"
          value={email}
          onChange={(e) => setEmail(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1.5">
        <span className="label">{t("fornitori.gestione.invite.name")}</span>
        <input className="field" maxLength={120} value={name} onChange={(e) => setName(e.target.value)} />
      </label>
      <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
        <legend className="label mb-1.5 p-0">{t("fornitori.gestione.invite.how")}</legend>
        <label className="flex items-start gap-2">
          <input
            type="radio"
            name="modo-fornitore"
            className="mt-0.5"
            checked={mode === "invite"}
            onChange={() => setMode("invite")}
          />
          <span>{t("fornitori.gestione.invite.modeInvite")}</span>
        </label>
        <label className="flex items-start gap-2">
          <input
            type="radio"
            name="modo-fornitore"
            className="mt-0.5"
            checked={mode === "create"}
            onChange={() => setMode("create")}
          />
          <span>{t("fornitori.gestione.invite.modeCreate")}</span>
        </label>
      </fieldset>
      <p className="m-0 text-[12.5px] text-muted">{t("fornitori.gestione.invite.mfa")}</p>
      <ErrorNote error={add.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary py-1.5" disabled={add.isPending || !email.trim()}>
          {mode === "invite" ? t("fornitori.gestione.invite.send") : t("fornitori.gestione.invite.create")}
        </button>
        <button type="button" className="btn py-1.5" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}

/** Link monouso da consegnare alla persona, come in Persone e accessi (Admin.tsx). */
function LinkResult({ link, emailed, onDone }: { link: OneTimeLink; emailed: boolean; onDone: () => void }) {
  const t = useT();
  const what = link.kind === "invite" ? t("configurazione.admin.inviteLink") : t("configurazione.admin.passwordLink");
  return (
    <CopyBox
      title={t("configurazione.admin.linkTitle", { what })}
      value={absoluteLink(link)}
      note={t("configurazione.admin.linkNote", {
        date: dateTime(link.expires_at),
        sent: emailed ? t("configurazione.admin.ePartitoAnchePer") : t("configurazione.admin.nonEPartitoPer"),
      })}
      onDone={onDone}
    />
  );
}
