import type { State } from "../../api";
import { fontName, themeName, type FontKey, type ThemeKey } from "../../appearance";
import { StageGate } from "../../components/ui";
import type { Key } from "../../i18n/core";
import { useT } from "../../i18n/react";

const SAMPLE_STATE_KEYS: Key[] = [
  "profile.sample.state.draft",
  "profile.sample.state.triage",
  "profile.sample.state.evaluation",
  "profile.sample.state.approval",
  "profile.sample.state.planned",
  "profile.sample.state.inProgress",
  "profile.sample.state.release",
  "profile.sample.state.closed",
];

// phase: indice in SAMPLE_STATE_KEYS.
const SAMPLE_ROWS: { id: string; title: Key; phase: number; amount: string; dora: boolean }[] = [
  { id: "DEM-142", title: "profile.sample.row1", phase: 3, amount: "180 k€", dora: false },
  { id: "DEM-139", title: "profile.sample.row2", phase: 2, amount: "64 k€", dora: true },
  { id: "DEM-131", title: "profile.sample.row3", phase: 5, amount: "1.240 k€", dora: false },
];

/** Campione di pagina con il tema e il font indicati, indipendente dal resto dell'interfaccia. */
export function AppearancePreview({ theme, font, mode }: { theme: ThemeKey; font: FontKey; mode: "light" | "dark" }) {
  const t = useT();
  const states: State[] = SAMPLE_STATE_KEYS.map((k, i) => ({
    id: String(i),
    name: t(k),
    category: i === 0 ? "todo" : i === 7 ? "done" : "in_progress",
  }));
  return (
    <div
      data-skin={theme}
      data-font={font}
      data-theme={mode}
      role="img"
      aria-label={t("profile.look.previewLabel", {
        theme: themeName(theme),
        mode: mode === "dark" ? t("profile.look.dark") : t("profile.look.light"),
        font: fontName(font),
      })}
      className="min-w-0 border border-hair bg-bg font-sans text-fg"
    >
      <div inert className="flex flex-col gap-3 p-4">
        <div className="flex items-center justify-between gap-2">
          <span className="font-mono text-[11px] text-muted">{t("profile.sample.section")}</span>
          <span className="label text-muted">{mode === "dark" ? t("profile.look.dark") : t("profile.look.light")}</span>
        </div>
        <h2 className="m-0 text-[24px] leading-[1.05] font-bold tracking-[-0.02em]">{t("profile.sample.heading")}</h2>
        <input
          className="field font-mono text-[12px]"
          readOnly
          value="fase:Valutazione,Approvazione costo>50k"
          tabIndex={-1}
        />
        <div className="flex flex-col">
          <div className="label grid grid-cols-[64px_minmax(0,1fr)_auto] gap-3 border-b-2 border-rule pb-1.5">
            <span>{t("profile.sample.id")}</span>
            <span>{t("profile.sample.titleAndPhase")}</span>
            <span className="text-right">{t("profile.sample.cost")}</span>
          </div>
          {SAMPLE_ROWS.map((r, i) => (
            <div
              key={r.id}
              className={`grid grid-cols-[64px_minmax(0,1fr)_auto] items-start gap-3 border-b border-hair py-2 ${i === 0 ? "bg-sel" : ""}`}
            >
              <span className="font-mono text-[12px] text-accent">{r.id}</span>
              <span className="flex min-w-0 flex-col gap-1">
                <span className="flex min-w-0 items-center gap-1.5">
                  <span className="min-w-0 [overflow-wrap:anywhere] font-medium">{t(r.title)}</span>
                  {r.dora && (
                    <span className="shrink-0 border border-flag px-1 text-[10.5px] font-semibold text-flag">DORA</span>
                  )}
                </span>
                <StageGate states={states} current={states[r.phase].name} />
              </span>
              <span className="font-mono text-[12px] tabular">{r.amount}</span>
            </div>
          ))}
        </div>
        <p className="m-0 flex flex-wrap gap-x-3 text-[12px]">
          <span className="text-ok">● {t("profile.sample.approved")}</span>
          <span className="text-flag">● {t("profile.sample.due")}</span>
          <span className="text-danger">● {t("profile.sample.rejected")}</span>
          <span className="text-muted">{t("profile.sample.updated")}</span>
        </p>
        <div className="flex flex-wrap gap-2">
          <button type="button" tabIndex={-1} className="btn btn-primary py-1.5">
            {t("profile.sample.approve")}
          </button>
          <button type="button" tabIndex={-1} className="btn py-1.5">
            {t("profile.sample.defer")}
          </button>
          <button type="button" tabIndex={-1} className="btn btn-danger py-1.5">
            {t("profile.sample.reject")}
          </button>
        </div>
      </div>
    </div>
  );
}
