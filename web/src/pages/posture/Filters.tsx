// I filtri della sintesi, con le viste salvate: stanno nell'indirizzo e valgono anche per il report.
import { useState, type FormEvent, type ReactNode } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { viewsApi } from "../../views/viewsApi";
import { filterQuery, fromQuery, isFiltered, PERIODS, type Posture, type PostureSearch } from "./model";

const PAGE = "security-posture";

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <label className="flex min-w-0 flex-col gap-1 max-sm:basis-[calc(50%-6px)]">
      <span className="text-[12.5px] text-muted">{label}</span>
      {children}
    </label>
  );
}

export function Filters({
  o,
  search,
  onSearch,
}: {
  o?: Posture;
  search: PostureSearch;
  onSearch: (s: PostureSearch) => void;
}) {
  const t = useT();
  const set = (next: PostureSearch) => onSearch({ ...search, ...next });
  return (
    <div className="flex flex-wrap items-end gap-3" role="group" aria-label={t("posture.f.region")}>
      {(o?.area_options.length ?? 0) > 1 && (
        <Field label={t("posture.f.area")}>
          <Select
            className="field"
            value={search.area ?? ""}
            onChange={(e) => set({ area: e.target.value || undefined })}
          >
            <option value="">{t("posture.f.areaAll")}</option>
            {o?.area_options.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        </Field>
      )}
      <Field label={t("posture.f.apps")}>
        <Select
          className="field"
          value={search.all ? "all" : ""}
          onChange={(e) => set({ all: e.target.value === "all" || undefined })}
        >
          <option value="">{t("posture.f.appsImportant")}</option>
          <option value="all">{t("posture.f.appsAll")}</option>
        </Select>
      </Field>
      {(o?.supplier_options.length ?? 0) > 0 && (
        <Field label={t("posture.f.supplier")}>
          <Select
            className="field"
            value={search.supplier ?? ""}
            onChange={(e) => set({ supplier: e.target.value || undefined })}
          >
            <option value="">{t("posture.f.supplierAll")}</option>
            <option value="-">{t("posture.f.inHouse")}</option>
            {o?.supplier_options.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </Select>
        </Field>
      )}
      <Field label={t("posture.f.period")}>
        <Select
          className="field"
          value={String(search.days ?? 30)}
          onChange={(e) => set({ days: PERIODS.find((p) => p === Number(e.target.value) && p !== 30) })}
        >
          {PERIODS.map((p) => (
            <option key={p} value={p}>
              {t(`posture.f.d${p}`)}
            </option>
          ))}
        </Select>
      </Field>
      <Views search={search} onSearch={onSearch} />
    </div>
  );
}

function Views({ search, onSearch }: { search: PostureSearch; onSearch: (s: PostureSearch) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [naming, setNaming] = useState(false);
  const [name, setName] = useState("");
  const views = useQuery({ queryKey: ["views", PAGE], queryFn: () => viewsApi.list(PAGE) });
  const items = views.data?.items ?? [];
  const now = filterQuery(search);
  const active = items.find((v) => v.query === now);
  const refresh = () => qc.invalidateQueries({ queryKey: ["views", PAGE] });
  const save = useMutation({
    mutationFn: () =>
      viewsApi.create({ page: PAGE, name: name.trim(), kind: "list", query: now, settings: {}, scope: "private" }),
    onSuccess: () => {
      setNaming(false);
      setName("");
      void refresh();
    },
  });
  const remove = useMutation({ mutationFn: (id: string) => viewsApi.remove(id), onSuccess: refresh });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (name.trim()) save.mutate();
  };
  const keep = { open: search.open, report: search.report };
  return (
    <>
      {items.length > 0 && (
        <Field label={t("posture.f.views")}>
          <Select
            className="field"
            value={active?.id ?? ""}
            onChange={(e) => {
              const v = items.find((x) => x.id === e.target.value);
              if (v) onSearch({ ...fromQuery(v.query), ...keep });
            }}
          >
            <option value="">{t("posture.f.choose")}</option>
            {items.map((v) => (
              <option key={v.id} value={v.id}>
                {v.name}
              </option>
            ))}
          </Select>
        </Field>
      )}
      {naming ? (
        <form className="flex flex-wrap items-end gap-2" onSubmit={submit}>
          <Field label={t("posture.f.name")}>
            <input className="field" autoFocus maxLength={60} value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <button type="submit" className="btn" disabled={!name.trim() || save.isPending}>
            {t("posture.f.saveGo")}
          </button>
        </form>
      ) : (
        isFiltered(search) &&
        !active && (
          <button type="button" className="btn btn-quiet" onClick={() => setNaming(true)}>
            {t("posture.f.save")}
          </button>
        )
      )}
      {active?.can_edit && (
        <button
          type="button"
          className="btn btn-quiet"
          disabled={remove.isPending}
          onClick={() => remove.mutate(active.id)}
        >
          {t("posture.f.remove")}
        </button>
      )}
      {isFiltered(search) && (
        <button type="button" className="btn btn-quiet" onClick={() => onSearch(keep)}>
          {t("posture.f.clear")}
        </button>
      )}
      <ErrorNote error={save.error ?? remove.error} />
    </>
  );
}
