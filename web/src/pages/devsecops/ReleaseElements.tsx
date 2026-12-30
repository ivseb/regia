// Gli elementi del rilascio, dai commit o aggiunti a mano con il motivo da chi gestisce i rilasci.
import { ItemProof } from "../../components/Scope";
import { useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { grantorNames, releasesApi, type ReleaseDetail, type ReleaseItem } from "../../api/releasesApi";
import { NOTE_GROUPS } from "./releaseNotes";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { EntitySelect } from "../../components/select";
import { useT } from "../../i18n/react";

const GROUPS = NOTE_GROUPS;

export function Items({ d, id }: { d: ReleaseDetail; id: string }) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  const open = d.plan?.status !== "cancelled";
  if (d.items.length === 0 && d.hidden === 0 && !d.can_manage) return null;
  return (
    <section
      className="flex min-w-0 flex-col gap-3"
      aria-label={t("releases.elementi")}
      data-testid="elementi-rilascio"
    >
      <SectionTitle
        aside={
          <span className="flex flex-wrap items-center gap-3">
            <span className="font-mono text-[12px] text-muted tabular">
              {t("releases.count", { count: d.items.length, commit: d.commits })}
            </span>
            {d.can_manage && open && !adding && (
              <button
                type="button"
                className="btn py-1 text-[12.5px]"
                onClick={() => setAdding(true)}
                data-testid="aggiungi-elementi"
              >
                {t("releases.manage.elementi.add")}
              </button>
            )}
          </span>
        }
      >
        {t("releases.elementi")}
      </SectionTitle>
      {adding && <AddItem d={d} id={id} onClose={() => setAdding(false)} />}
      {!d.can_manage && open && (
        <p className="m-0 max-w-2xl text-[12.5px] text-muted">
          {t("releases.manage.elementi.no_role", {
            nomi: grantorNames(d.grantors, t("releases.manage.ruolo.amministratore")),
          })}
        </p>
      )}
      {d.items.length === 0 && (
        <p className="m-0 max-w-2xl text-muted">
          {t(d.plan?.status === "planned" ? "releases.scope.empty" : "releases.no_element")}
        </p>
      )}
      {GROUPS.map((g) => {
        const items = d.items.filter((i) => i.group === g);
        if (items.length === 0) return null;
        return (
          <div key={g} className="flex flex-col gap-1">
            <h3 className="label m-0">{t(`releases.gruppo.${g}`)}</h3>
            <ul className="m-0 flex list-none flex-col p-0">
              {items.map((i) => (
                <ItemRow key={i.id} d={d} i={i} id={id} canManage={!!d.can_manage} />
              ))}
            </ul>
          </div>
        );
      })}
      {d.hidden > 0 && <p className="m-0 text-[12.5px] text-muted">{t("releases.hidden", { n: d.hidden })}</p>}
    </section>
  );
}

/** «Aggiungi elementi»: selettore per nome e motivo; resta aperto per aggiungerne altri. */
function AddItem({ d, id, onClose }: { d: ReleaseDetail; id: string; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [element, setElement] = useState("");
  const [reason, setReason] = useState("");
  const [done, setDone] = useState("");
  const optional = d.plan?.status === "planned" && !d.plan.frozen_at;
  const add = useMutation({
    mutationFn: () =>
      releasesApi.addItem(
        d.plan && d.plan.status === "planned" ? d.plan.id : d.release.id,
        element,
        reason.trim() || (optional ? t("releases.scope.plan") : ""),
      ),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["scope"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void qc.invalidateQueries({ queryKey: ["certification"] });
      const added = res.items.find((i) => i.id === element);
      setDone(added ? `${added.key} ${added.title}` : "");
      setElement("");
    },
  });
  return (
    <form
      className="flex max-w-3xl flex-col gap-2 border border-hair p-3"
      data-testid="form-aggiungi-elemento"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        add.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">
        {t(optional ? "releases.scope.empty" : "releases.manage.elementi.aiuto")}
      </p>
      <div className="flex flex-wrap items-end gap-2">
        <label className="flex min-w-[260px] flex-[2_1_260px] flex-col gap-1">
          <span className="label">{t("releases.manage.elementi.elemento")}</span>
          <EntitySelect
            kind="element"
            memory="rilascio-elemento"
            value={element}
            onChange={setElement}
            placeholder={t("releases.manage.elementi.cerca")}
          />
        </label>
        <label className="flex min-w-[220px] flex-[2_1_220px] flex-col gap-1">
          <span className="label">{t("releases.manage.elementi.motivo")}</span>
          <input
            className="field"
            maxLength={1000}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={t(optional ? "releases.scope.optional" : "releases.manage.elementi.reason_example")}
          />
        </label>
        <button
          className="btn btn-primary"
          disabled={!element || (!optional && !reason.trim()) || add.isPending}
          data-testid="conferma-aggiungi"
        >
          {t("releases.manage.elementi.conferma")}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          {t("releases.manage.elementi.close")}
        </button>
      </div>
      {done && !add.isPending && (
        <p role="status" className="m-0 text-[12.5px] text-ok">
          {t("releases.manage.elementi.added_m", { elemento: done })}
        </p>
      )}
      <ErrorNote error={add.error} />
    </form>
  );
}

function ItemRow({ i, id, canManage, d }: { d: ReleaseDetail; i: ReleaseItem; id: string; canManage: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [removing, setRemoving] = useState(false);
  const [reason, setReason] = useState("");
  const remove = useMutation({
    mutationFn: () => releasesApi.removeItem(i.manual!.id, reason.trim()),
    onSuccess: (res) => {
      qc.setQueryData(["release", id], res);
      void qc.invalidateQueries({ queryKey: ["scope"] });
      void qc.invalidateQueries({ queryKey: ["releases"] });
      void qc.invalidateQueries({ queryKey: ["certification"] });
    },
  });
  return (
    <li
      className="grid grid-cols-[minmax(0,1fr)_auto] items-baseline gap-x-3 gap-y-0.5 border-b border-hair py-2 sm:grid-cols-[90px_minmax(0,1fr)_auto]"
      data-testid="voce-rilascio"
    >
      <Link to="/e/$key" params={{ key: i.key }} className="font-mono text-[12.5px]">
        {i.key}
      </Link>
      <span className="col-span-2 min-w-0 break-words text-[13.5px] sm:col-span-1 sm:row-start-1 sm:col-start-2">
        {i.title}
        {i.continues && <span className="ml-2 text-[12px] text-muted">{t("releases.continua")}</span>}
        {i.manual && (
          <span className="block text-[12px] text-muted" data-testid="aggiunto-a-mano">
            {t("releases.manage.elementi.a_mano", {
              nome: i.manual.by ?? "—",
              data: date(i.manual.at),
              motivo: i.manual.reason,
            })}
            {canManage && !removing && (
              <>
                {" "}
                <button
                  type="button"
                  className="text-accent underline"
                  onClick={() => setRemoving(true)}
                  data-testid="togli-elemento"
                >
                  {t("releases.manage.elementi.drop")}
                </button>
              </>
            )}
          </span>
        )}
        {removing && (
          <form
            className="mt-1 flex flex-wrap items-end gap-2"
            onSubmit={(e: FormEvent) => {
              e.preventDefault();
              remove.mutate();
            }}
          >
            <label className="flex min-w-[220px] flex-1 flex-col gap-1">
              <span className="label">{t("releases.manage.elementi.drop_reason")}</span>
              <input
                className="field"
                required
                maxLength={1000}
                value={reason}
                onChange={(e) => setReason(e.target.value)}
              />
            </label>
            <button className="btn" disabled={!reason.trim() || remove.isPending}>
              {t("releases.manage.elementi.drop_confirm")}
            </button>
            <button type="button" className="btn" onClick={() => setRemoving(false)}>
              {t("selectors.annulla")}
            </button>
            <span className="basis-full">
              <ErrorNote error={remove.error} />
            </span>
          </form>
        )}
      </span>
      <span className="text-right text-[12px] text-muted sm:row-start-1 sm:col-start-3">
        {i.type_name}
        {i.state ? ` · ${i.state}` : ""}
      </span>
      <ItemProof i={i} d={d} />
    </li>
  );
}
