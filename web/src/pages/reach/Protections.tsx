// «Protezioni»: che cosa sta davanti alle applicazioni, se oggi ci si può contare e che cosa ferma. Una protezione vale
// solo se blocca e se la prova non è scaduta.
import { useCallback, useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { giorno } from "../devsecops/parts";
import { reachApi, type Protection } from "../../api/reachApi";
import { useProtections, useReload } from "./data";
import { ProtectionDialog } from "./ProtectionDialog";
import { Intro, Labelled } from "./parts";

export function Protections() {
  const t = useT();
  const q = useProtections();
  const [open, setOpen] = useState<Protection | "new" | null>(null);
  const close = useCallback(() => setOpen(null), []);
  const d = q.data;
  return (
    <div className="flex min-w-0 flex-col gap-4" data-testid="reach-protections">
      <Intro
        text={t("reach.pr.intro")}
        action={
          d?.can_manage && (
            <button type="button" className="btn btn-primary" onClick={() => setOpen("new")}>
              {t("reach.pr.add")}
            </button>
          )
        }
      />
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={3} />}
      {d && d.items.length === 0 && <p className="m-0 text-[16px]">{t("reach.pr.none")}</p>}
      <ul className="m-0 list-none p-0">
        {d?.items.map((p) => (
          <ProtectionRow key={p.id} p={p} canManage={d.can_manage} onEdit={() => setOpen(p)} />
        ))}
      </ul>
      {open && <ProtectionDialog p={open === "new" ? undefined : open} onClose={close} />}
    </div>
  );
}

function ProtectionRow({ p, canManage, onEdit }: { p: Protection; canManage: boolean; onEdit: () => void }) {
  const t = useT();
  const [verifying, setVerifying] = useState(false);
  const [removing, setRemoving] = useState(false);
  const state = p.works
    ? t(p.soon ? "reach.pr.soon" : "reach.pr.works", { date: giorno(p.valid_until) })
    : t(`reach.pr.state.${p.state || "never"}`, { date: giorno(p.valid_until) });
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-3" data-testid="reach-protection">
      <div className="flex flex-col gap-2 md:flex-row md:items-start md:gap-6">
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="font-semibold">{p.name}</span>
          <span className={p.works && !p.soon ? "text-ok" : "text-flag"}>{state}</span>
          <span>{p.applications ? t("reach.pr.covers", { count: p.applications }) : t("reach.pr.coversNone")}</span>
          {p.verified_at && (
            <span className="text-[13px] [overflow-wrap:anywhere] text-muted">
              {t("reach.pr.last", { date: giorno(p.verified_at), by: p.verified_by || "—", note: p.verified_note })}
            </span>
          )}
          <span className="text-[12.5px] text-muted">
            {[t(`reach.pr.kind.${p.kind}`), p.team, p.note].filter(Boolean).join(" · ")}
          </span>
        </div>
        {canManage && (
          <div className="flex shrink-0 flex-wrap gap-2">
            {p.mode === "block" && !verifying && (
              <button
                type="button"
                className={`btn ${p.works && !p.soon ? "" : "btn-primary"}`}
                onClick={() => setVerifying(true)}
              >
                {t("reach.pr.verify")}
              </button>
            )}
            <button
              type="button"
              className="btn btn-quiet"
              aria-label={t("reach.pf.edit", { name: p.name })}
              onClick={onEdit}
            >
              {t("reach.pf.change")}
            </button>
            {!removing && (
              <button type="button" className="btn btn-quiet" onClick={() => setRemoving(true)}>
                {t("reach.pr.archive")}
              </button>
            )}
          </div>
        )}
      </div>
      {verifying && <VerifyForm id={p.id} onDone={() => setVerifying(false)} />}
      {removing && <Remove p={p} onDone={() => setRemoving(false)} />}
      {p.blocks.length > 0 && <Blocks p={p} canManage={canManage} />}
    </li>
  );
}

function VerifyForm({ id, onDone }: { id: string; onDone: () => void }) {
  const t = useT();
  const reload = useReload();
  const [today] = useState(() => new Date().toISOString().slice(0, 10));
  const [at, setAt] = useState(today);
  const [note, setNote] = useState("");
  const save = useMutation({
    mutationFn: () => reachApi.verify(id, note.trim(), at),
    onSuccess: () => {
      reload();
      onDone();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (note.trim() && at) save.mutate();
  };
  return (
    <form className="flex flex-wrap items-end gap-3 border-l-2 border-hair pl-3" onSubmit={submit}>
      <Labelled label={t("reach.pr.verifyHow")}>
        <input
          className="field"
          autoFocus
          maxLength={2000}
          value={note}
          placeholder={t("reach.pr.verifyHint")}
          onChange={(e) => setNote(e.target.value)}
        />
      </Labelled>
      <label className="flex flex-col gap-1">
        <span className="label">{t("reach.pr.verifyWhen")}</span>
        <input type="date" className="field" max={today} value={at} onChange={(e) => setAt(e.target.value)} />
      </label>
      <button type="submit" className="btn btn-primary" disabled={!note.trim() || !at || save.isPending}>
        {t("reach.s.go")}
      </button>
      <button type="button" className="btn btn-quiet" onClick={onDone}>
        {t("reach.pf.cancel")}
      </button>
      <ErrorNote error={save.error} />
    </form>
  );
}

function Remove({ p, onDone }: { p: Protection; onDone: () => void }) {
  const t = useT();
  const reload = useReload();
  const run = useMutation({ mutationFn: () => reachApi.archiveProtection(p.id), onSuccess: reload });
  return (
    <div className="flex flex-wrap items-center gap-3 border-l-2 border-danger pl-3">
      <span className="min-w-0 flex-1 basis-60">{t("reach.pr.archiveSure", { name: p.name })}</span>
      <button type="button" className="btn btn-danger" disabled={run.isPending} onClick={() => run.mutate()}>
        {t("reach.pr.archiveGo")}
      </button>
      <button type="button" className="btn btn-quiet" onClick={onDone}>
        {t("reach.pf.cancel")}
      </button>
      <ErrorNote error={run.error} />
    </div>
  );
}

function Blocks({ p, canManage }: { p: Protection; canManage: boolean }) {
  const t = useT();
  const reload = useReload();
  const run = useMutation({ mutationFn: (cve: string) => reachApi.block(p.id, cve, false, ""), onSuccess: reload });
  return (
    <details>
      <summary className="cursor-pointer text-accent">{t("reach.pr.blocks", { count: p.blocks.length })}</summary>
      <ul className="m-0 list-none p-0 pt-1">
        {p.blocks.map((b) => (
          <li key={b.cve} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-1.5">
            <span className="min-w-0 flex-1 basis-60 [overflow-wrap:anywhere]">
              {b.cve} <span className="text-muted">«{b.note}»</span>{" "}
              <span className="text-[12.5px] text-muted">{[b.by, giorno(b.at)].filter(Boolean).join(", ")}</span>
            </span>
            {canManage && (
              <button
                type="button"
                className="btn btn-quiet"
                disabled={run.isPending}
                onClick={() => run.mutate(b.cve)}
              >
                {t("reach.pr.unblock")}
              </button>
            )}
          </li>
        ))}
      </ul>
      <ErrorNote error={run.error} />
    </details>
  );
}
