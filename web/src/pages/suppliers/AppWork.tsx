// Story e difetti delle applicazioni affidate al fornitore (portale, internal/api/suppliers/supplier_work.go):
// l'elenco, la modifica di titolo e descrizione, il passaggio di stato secondo il processo e la
// segnalazione di un difetto. Dell'assegnatario si vede solo il nome.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { supplierWorkApi, type SupplierWorkItem, type SupplierWorkRow } from "../../api/supplierWorkApi";
import type { PortalApp } from "../../api/suppliersApi";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";

const REFRESH = 120_000;

export function AppWork({ apps }: { apps: PortalApp[] }) {
  const t = useT();
  const [open, setOpen] = useState("");
  const [creating, setCreating] = useState(false);
  const list = useQuery({ queryKey: ["supplier-work"], queryFn: supplierWorkApi.list, refetchInterval: REFRESH });
  const rows = list.data?.items ?? [];
  if (apps.length === 0) return null;
  return (
    <section
      className="flex flex-col gap-3 px-4 md:px-7"
      aria-labelledby="supplier-app-work"
      data-testid="supplier-app-work"
    >
      <SectionTitle>
        <span id="supplier-app-work">{t("suppliers.appWork.title")}</span>
      </SectionTitle>
      <p className="m-0 max-w-3xl text-sm text-muted">{t("suppliers.appWork.hint")}</p>
      <div>
        <button type="button" className="btn" aria-expanded={creating} onClick={() => setCreating((v) => !v)}>
          {t("suppliers.appWork.newDefect")}
        </button>
      </div>
      {creating && <NewDefect apps={apps} onDone={(key) => (setCreating(false), setOpen(key))} />}
      <ErrorNote error={list.error} />
      {list.isPending && <Loading />}
      <ul className="m-0 list-none p-0">
        {rows.map((r) => (
          <li key={r.id} className="border-b border-hair" data-testid="supplier-work-row">
            <Row row={r} open={open === r.key} onToggle={() => setOpen(open === r.key ? "" : r.key)} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function Row({ row, open, onToggle }: { row: SupplierWorkRow; open: boolean; onToggle: () => void }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-2 py-2.5">
      <button
        type="button"
        className="flex min-h-11 flex-wrap items-baseline gap-x-3 gap-y-0.5 text-left md:min-h-0"
        aria-expanded={open}
        onClick={onToggle}
      >
        <span className="font-mono text-[12px] text-muted">{row.key}</span>
        <span className="font-bold">{row.title}</span>
        <span className="text-[13px] text-muted">
          {row.type_name} · {row.state} · {row.application_title}
          {row.assignee ? ` · ${t("suppliers.appWork.assignedTo", { name: row.assignee })}` : ""}
        </span>
      </button>
      {open && <Detail itemKey={row.key} />}
    </div>
  );
}

function Detail({ itemKey }: { itemKey: string }) {
  const item = useQuery({ queryKey: ["supplier-work", itemKey], queryFn: () => supplierWorkApi.get(itemKey) });
  if (item.isPending) return <Loading />;
  if (!item.data) return <ErrorNote error={item.error} />;
  return <Editor item={item.data} />;
}

function Editor({ item }: { item: SupplierWorkItem }) {
  const t = useT();
  const qc = useQueryClient();
  const [title, setTitle] = useState(item.title);
  const [body, setBody] = useState(item.body_text);
  const [comment, setComment] = useState("");
  const [said, setSaid] = useState("");
  const done = (data: SupplierWorkItem, msg: string) => {
    qc.setQueryData(["supplier-work", item.key], data);
    void qc.invalidateQueries({ queryKey: ["supplier-work"], exact: true });
    setSaid(msg);
  };
  const save = useMutation({
    mutationFn: () => supplierWorkApi.update(item.key, { version: item.version, title, body_text: body }),
    onSuccess: (d) => done(d, t("suppliers.appWork.saved")),
  });
  const move = useMutation({
    mutationFn: (to: string) => supplierWorkApi.transition(item.key, { to, comment }),
    onSuccess: (d) => done(d, t("suppliers.appWork.moved", { state: d.state })),
  });
  return (
    <form
      className="flex max-w-3xl flex-col gap-3 border-l-2 border-hair pl-3"
      aria-label={item.key}
      onSubmit={(e) => {
        e.preventDefault();
        if (title.trim()) save.mutate();
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("suppliers.appWork.titleLabel")}</span>
        <input className="field" value={title} maxLength={300} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("suppliers.appWork.bodyLabel")}</span>
        <textarea className="field" rows={6} value={body} onChange={(e) => setBody(e.target.value)} />
      </label>
      <div className="flex flex-wrap items-center gap-2">
        <button type="submit" className="btn btn-primary" disabled={save.isPending || !title.trim()}>
          {t("suppliers.appWork.save")}
        </button>
        <span className="text-[13px] text-muted">{t("suppliers.appWork.stateIs", { state: item.state })}</span>
      </div>
      {item.transitions.length > 0 && (
        <div className="flex flex-col gap-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("suppliers.appWork.commentLabel")}</span>
            <input className="field" value={comment} maxLength={2000} onChange={(e) => setComment(e.target.value)} />
          </label>
          <div className="flex flex-wrap gap-2" role="group" aria-label={t("suppliers.appWork.moveGroup")}>
            {item.transitions.map((tr) => (
              <button
                key={tr.to}
                type="button"
                className="btn"
                disabled={move.isPending || (tr.comment_required && !comment.trim())}
                onClick={() => move.mutate(tr.to)}
              >
                {tr.label || tr.to}
              </button>
            ))}
          </div>
        </div>
      )}
      <div role="status" aria-live="polite">
        {said && <p className="m-0 border-l-2 border-accent bg-sel px-3 py-2 font-semibold">{said}</p>}
      </div>
      <ErrorNote error={save.error ?? move.error} />
    </form>
  );
}

function NewDefect({ apps, onDone }: { apps: PortalApp[]; onDone: (key: string) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [app, setApp] = useState(apps[0].key);
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const create = useMutation({
    mutationFn: () => supplierWorkApi.createDefect({ application: app, title, body_text: body }),
    onSuccess: (d) => {
      void qc.invalidateQueries({ queryKey: ["supplier-work"] });
      onDone(d.key);
    },
  });
  return (
    <form
      className="flex max-w-3xl flex-col gap-3 border-l-2 border-accent pl-3"
      aria-label={t("suppliers.appWork.newDefect")}
      onSubmit={(e) => {
        e.preventDefault();
        if (title.trim()) create.mutate();
      }}
    >
      {apps.length > 1 && (
        <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
          <legend className="label">{t("suppliers.appWork.application")}</legend>
          {apps.map((a) => (
            <label key={a.key} className="flex items-center gap-2">
              <input type="radio" name="defect-app" checked={app === a.key} onChange={() => setApp(a.key)} />
              {a.title}
            </label>
          ))}
        </fieldset>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("suppliers.appWork.defectTitle")}</span>
        <input className="field" value={title} maxLength={300} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("suppliers.appWork.bodyLabel")}</span>
        <textarea className="field" rows={4} value={body} onChange={(e) => setBody(e.target.value)} />
      </label>
      <div>
        <button type="submit" className="btn btn-primary" disabled={create.isPending || !title.trim()}>
          {t("suppliers.appWork.create")}
        </button>
      </div>
      <ErrorNote error={create.error} />
    </form>
  );
}
