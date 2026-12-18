// Elenco di partenza delle verifiche dopo il rilascio (server: GET/PUT /changes/settings, change/verifiche.go):
// ogni change che entra in «In osservazione» parte con queste voci. Lo legge chi legge gli elementi, lo cambia
// chi amministra l'organizzazione. Sta in Configurazione → Change.
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { changeApi } from "../../changeApi";
import { useMe } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";

export function ElencoVerifichePartenza() {
  const t = useT();
  const qc = useQueryClient();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canEdit = perms.includes("*") || perms.includes("tenant.admin");
  const q = useQuery({ queryKey: ["change-settings"], queryFn: changeApi.settings });
  const [items, setItems] = useState<string[]>([]);
  const [newItem, setNewItem] = useState("");
  const [saved, setSaved] = useState(false);
  useEffect(() => setItems(q.data?.verification_template ?? []), [q.data]);
  const save = useMutation({
    mutationFn: () => changeApi.saveSettings(items.map((x) => x.trim()).filter(Boolean)),
    onSuccess: (r) => {
      qc.setQueryData(["change-settings"], r);
      setSaved(true);
    },
  });
  const touch = (next: string[]) => {
    setItems(next);
    setSaved(false);
  };
  const addNew = () => {
    if (!newItem.trim()) return;
    touch([...items, newItem.trim()]);
    setNewItem("");
  };
  return (
    <section
      className="flex flex-col gap-2"
      aria-label={t("change.modello.titolo")}
      data-testid="verifiche-di-partenza"
    >
      <SectionTitle>{t("change.modello.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("change.modello.aiuto")}</p>
      {q.isPending && <Loading />}
      <ErrorNote error={q.error} />
      {q.data && !canEdit && (
        <>
          {items.length === 0 ? (
            <p className="m-0 text-[13px] text-muted">{t("change.modello.vuoto")}</p>
          ) : (
            <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[13px]">
              {items.map((x, i) => (
                <li key={i}>{x}</li>
              ))}
            </ul>
          )}
          <p className="m-0 text-[12.5px] text-muted">{t("change.modello.soloAdmin")}</p>
        </>
      )}
      {q.data && canEdit && (
        <form
          className="flex max-w-3xl flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          {items.length === 0 && <p className="m-0 text-[13px] text-muted">{t("change.modello.vuoto")}</p>}
          {items.map((x, i) => (
            <div key={i} className="flex items-end gap-2">
              <label className="flex min-w-0 flex-1 flex-col gap-1">
                <span className="label">{t("change.modello.voce", { n: i + 1 })}</span>
                <input
                  className="field"
                  maxLength={300}
                  value={x}
                  onChange={(e) => touch(items.map((y, j) => (j === i ? e.target.value : y)))}
                />
              </label>
              <button
                type="button"
                className="btn touch-44"
                aria-label={t("change.modello.togli", { n: i + 1 })}
                onClick={() => touch(items.filter((_, j) => j !== i))}
              >
                {t("change.checks.togli")}
              </button>
            </div>
          ))}
          <div className="flex items-end gap-2">
            <label className="flex min-w-0 flex-1 flex-col gap-1">
              <span className="label">{t("change.modello.nuova")}</span>
              <input
                className="field"
                maxLength={300}
                value={newItem}
                onChange={(e) => setNewItem(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    addNew();
                  }
                }}
                data-testid="verifica-partenza-nuova"
              />
            </label>
            <button type="button" className="btn touch-44" disabled={!newItem.trim()} onClick={addNew}>
              {t("change.modello.aggiungi")}
            </button>
          </div>
          <div className="flex flex-wrap items-center gap-3">
            <button
              className="btn btn-primary touch-44"
              disabled={save.isPending}
              data-testid="salva-verifiche-partenza"
            >
              {t("change.modello.salva")}
            </button>
            {saved && (
              <span role="status" className="text-[13px] text-ok">
                {t("change.modello.salvato")}
              </span>
            )}
          </div>
          <ErrorNote error={save.error} />
        </form>
      )}
    </section>
  );
}
