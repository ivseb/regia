// Salvare un grafico: il nome, chi lo vede e in quale vista della pagina iniziale metterlo.
import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { homeApi } from "../../api/homeApi";
import { ErrorNote } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { chartQuery, type ChartSpec } from "../../lib/charts";
import { addTile, chartTile, setTiles, tabsOf, tilesOf, type TabKey } from "../../lib/home";
import { useMe } from "../../shell";
import { viewsApi, type SavedView, type ViewScope } from "../../views/viewsApi";
import { CHARTS_PAGE } from "./data";

type Props = {
  spec: ChartSpec;
  /** Il grafico che si sta modificando; senza, se ne crea uno nuovo. */
  saved?: SavedView;
  name: string;
  /** La vista da cui si è partiti. */
  view?: string;
  onSaved: (place: TabKey | "") => void;
  onClose: () => void;
};

export function SaveChart({ spec, saved, name: proposed, view, onSaved, onClose }: Props) {
  const t = useT();
  const qc = useQueryClient();
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const isAdmin = perms.includes("*") || perms.includes("tenant.admin");
  const home = useQuery({ queryKey: ["home"], queryFn: homeApi.get });
  const groups = useQuery({ queryKey: ["views", "groups"], queryFn: viewsApi.groups, staleTime: 60_000 });
  const tabs = home.data ? tabsOf(home.data) : [];
  const [name, setName] = useState(saved?.name ?? proposed);
  const [who, setWho] = useState(saved?.group_id ? `group:${saved.group_id}` : (saved?.scope ?? "private"));
  const [chosen, setPlace] = useState<string | null>(null);
  const place = (chosen ?? tabs.find((k) => k === view) ?? tabs[0] ?? "") as TabKey | "";
  // Se la pagina iniziale non si salva, un nuovo tentativo aggiorna il grafico già creato invece di farne un altro.
  const created = useRef<string | null>(null);
  const save = useMutation({
    mutationFn: async () => {
      const group = who.startsWith("group:") ? who.slice(6) : null;
      const scope = (group ? "group" : who) as ViewScope;
      const what = {
        name: name.trim(),
        scope,
        group_id: group,
        query: chartQuery(spec),
        settings: { form: spec.form },
      };
      const id = saved?.id ?? created.current;
      const done = id
        ? await viewsApi.update(id, what)
        : await viewsApi.create({ page: CHARTS_PAGE, kind: "report", ...what });
      if (saved || !place) return;
      created.current = done.id;
      const h = await homeApi.get();
      await homeApi.save(setTiles(h, place, addTile(tilesOf(h, place), chartTile(done.id))));
    },
    onSuccess: async () => {
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["home"] }),
        qc.invalidateQueries({ queryKey: ["views", CHARTS_PAGE] }),
      ]);
      onSaved(saved ? "" : place);
    },
  });
  return (
    <form
      className="flex flex-col gap-2 border-y border-hair bg-sel px-4 py-4 md:px-7"
      aria-label={t("charts.saveChart")}
      onSubmit={(e) => {
        e.preventDefault();
        if (name.trim() && !save.isPending) save.mutate();
      }}
    >
      <div className="flex min-w-0 flex-wrap items-end gap-4">
        <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
          <span className="text-[14px] font-semibold">{t("charts.name")}</span>
          <input className="field" value={name} maxLength={80} autoFocus onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="flex min-w-0 flex-[0_1_220px] flex-col gap-1 max-sm:flex-[1_1_100%]">
          <span className="text-[14px] font-semibold">{t("charts.who")}</span>
          <Select className="field" aria-label={t("charts.who")} value={who} onChange={(e) => setWho(e.target.value)}>
            <option value="private">{t("views.onlyMe")}</option>
            {(groups.data?.items ?? []).map((g) => (
              <option key={g.id} value={`group:${g.id}`}>
                {g.name}
              </option>
            ))}
            {(isAdmin || saved?.scope === "tenant") && <option value="tenant">{t("views.wholeOrg")}</option>}
          </Select>
        </label>
        {!saved && tabs.length > 0 && (
          <label className="flex min-w-0 flex-[0_1_220px] flex-col gap-1 max-sm:flex-[1_1_100%]">
            <span className="text-[14px] font-semibold">{t("charts.where")}</span>
            <Select
              className="field"
              aria-label={t("charts.where")}
              value={place || "none"}
              onChange={(e) => setPlace(e.target.value === "none" ? "" : e.target.value)}
            >
              {tabs.map((k) => (
                <option key={k} value={k}>
                  {t(`home.tab.${k}`)}
                </option>
              ))}
              <option value="none">{t("charts.nowhere")}</option>
            </Select>
          </label>
        )}
        <span className="flex gap-2">
          <button type="submit" className="btn btn-primary" disabled={!name.trim() || save.isPending || home.isPending}>
            {t("charts.saveChart")}
          </button>
          <button type="button" className="btn" onClick={onClose}>
            {t("charts.cancel")}
          </button>
        </span>
      </div>
      <p className="m-0 text-[13px] text-muted">{t("charts.whoNote")}</p>
      <ErrorNote error={save.error} />
    </form>
  );
}
