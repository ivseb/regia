// Configurazione → Etichette: l'elenco delle etichette dell'organizzazione con quante volte sono usate; chi amministra
// ne corregge il nome o le elimina (la si toglie da tutti gli elementi). Sta sotto i campi personalizzati.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle } from "../ui";
import { useT } from "../i18n/react";
import { useMe } from "../shell";
import { gestibileApi, type LabelUse } from "../gestibileApi";

export function EtichetteConfig() {
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  if (!admin) return null;
  return <Elenco />;
}

function Elenco() {
  const t = useT();
  const q = useQuery({ queryKey: ["labels-admin"], queryFn: gestibileApi.labelList });
  const items = q.data?.items ?? [];
  // Senza etichette non c'è niente da gestire: la sezione non compare.
  if (items.length === 0 && !q.error) return null;
  return (
    <section
      className="flex max-w-3xl flex-col gap-2 py-6"
      aria-label={t("configurazione.elencoEtichette.title")}
      data-testid="config-etichette"
    >
      <SectionTitle>{t("configurazione.elencoEtichette.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("configurazione.elencoEtichette.intro")}</p>
      <ErrorNote error={q.error} />
      <ul className="m-0 flex list-none flex-col p-0">
        {items.map((l) => (
          <Riga key={l.id} l={l} />
        ))}
      </ul>
    </section>
  );
}

function Riga({ l }: { l: LabelUse }) {
  const t = useT();
  const qc = useQueryClient();
  const [mode, setMode] = useState<"" | "rename" | "delete">("");
  const [name, setName] = useState(l.name);
  const done = () => {
    setMode("");
    void qc.invalidateQueries({ queryKey: ["labels-admin"] });
    for (const k of ["labels", "work", "search", "element"]) void qc.invalidateQueries({ queryKey: [k] });
  };
  const rename = useMutation({ mutationFn: () => gestibileApi.renameLabel(l.id, name), onSuccess: done });
  const remove = useMutation({ mutationFn: () => gestibileApi.deleteLabel(l.id), onSuccess: done });
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-2">
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="min-w-0 break-words font-semibold">{l.name}</span>
        <span className="text-[12.5px] text-muted tabular">
          {t("configurazione.elencoEtichette.uses", { count: l.uses })}
        </span>
        {mode === "" && (
          <span className="ml-auto flex gap-1">
            <button
              type="button"
              className="btn touch-44 py-1 text-[12.5px]"
              onClick={() => {
                setName(l.name);
                setMode("rename");
              }}
            >
              {t("configurazione.elencoEtichette.rename")}
            </button>
            <button
              type="button"
              className="btn touch-44 py-1 text-[12.5px] text-danger"
              onClick={() => setMode("delete")}
            >
              {t("configurazione.elencoEtichette.delete")}
            </button>
          </span>
        )}
      </div>
      {mode === "rename" && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (name.trim() && name.trim() !== l.name) rename.mutate();
          }}
        >
          <label className="flex min-w-0 flex-1 basis-48 flex-col gap-1">
            <span className="label">{t("configurazione.elencoEtichette.newName")}</span>
            <input className="field" autoFocus maxLength={50} value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <button
            className="btn btn-primary touch-44"
            disabled={rename.isPending || !name.trim() || name.trim() === l.name}
          >
            {t("configurazione.elencoEtichette.save")}
          </button>
          <button type="button" className="btn touch-44" onClick={() => setMode("")}>
            {t("configurazione.elencoEtichette.cancel")}
          </button>
        </form>
      )}
      {mode === "delete" && (
        <div
          role="alertdialog"
          aria-label={t("configurazione.elencoEtichette.deleteTitle", { name: l.name })}
          className="flex flex-col gap-2 border-l-[3px] border-flag pl-3 text-[13px]"
        >
          <p className="m-0 font-semibold">{t("configurazione.elencoEtichette.deleteTitle", { name: l.name })}</p>
          <p className="m-0">{t("configurazione.elencoEtichette.deleteBody", { count: l.uses })}</p>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary touch-44 text-danger"
              disabled={remove.isPending}
              onClick={() => remove.mutate()}
            >
              {t("configurazione.elencoEtichette.deleteGo")}
            </button>
            <button type="button" className="btn touch-44" onClick={() => setMode("")}>
              {t("configurazione.elencoEtichette.cancel")}
            </button>
          </div>
        </div>
      )}
      <ErrorNote error={rename.error ?? remove.error} />
    </li>
  );
}
