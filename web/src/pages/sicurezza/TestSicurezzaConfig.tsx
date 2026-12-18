// Configurazione dei test di sicurezza (/configurazione/sicurezza-test): ogni quanti mesi si rifà un test per tipo e criticità
// dell'applicazione, quanto prima avvisare, e la lista di preparazione di partenza per ogni tipo.
import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";
import { PageHeader } from "../../shell";
import { sectestApi, TEST_KINDS, type CadenceRow, type SectestConfig } from "../../sectestApi";

export function TestSicurezzaConfig() {
  const t = useT();
  const qc = useQueryClient();
  const cfg = useQuery({ queryKey: ["sectest", "config"], queryFn: sectestApi.config });
  const save = useMutation({
    mutationFn: (b: Parameters<typeof sectestApi.saveConfig>[0]) => sectestApi.saveConfig(b),
    onSuccess: (r) => {
      qc.setQueryData(["sectest", "config"], r);
      void qc.invalidateQueries({ queryKey: ["sectest", "due"] });
    },
  });
  return (
    <div>
      <PageHeader
        path={t("sicurezza.config.path")}
        title={t("sicurezza.config.title")}
        aiuto={t("sicurezza.config.intro")}
      />
      <div className="flex max-w-[860px] flex-col gap-6 px-4 pb-8 md:px-7">
        {cfg.isPending && <Loading />}
        <ErrorNote error={cfg.error ?? save.error} />
        {cfg.data && <Form c={cfg.data} busy={save.isPending} onSave={(b) => save.mutate(b)} />}
      </div>
    </div>
  );
}

function Form({
  c,
  busy,
  onSave,
}: {
  c: SectestConfig;
  busy: boolean;
  onSave: (b: Parameters<typeof sectestApi.saveConfig>[0]) => void;
}) {
  const t = useT();
  const months = (kind: string, crit: string) =>
    c.cadence.find((r) => r.kind === kind && r.criticality === crit)?.months ?? 0;
  const [grid, setGrid] = useState<Record<string, number>>({});
  const [due, setDue] = useState(c.due_days_before);
  const [notice, setNotice] = useState(c.notice_days);
  const [tpl, setTpl] = useState<Record<string, string>>({});
  useEffect(() => {
    const g: Record<string, number> = {};
    for (const k of c.kinds) for (const cr of c.criticalities) g[`${k}|${cr}`] = months(k, cr);
    setGrid(g);
    setDue(c.due_days_before);
    setNotice(c.notice_days);
    setTpl(Object.fromEntries(c.kinds.map((k) => [k, (c.checklist_template[k] ?? []).join("\n")])));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [c]);
  const cadence = (): CadenceRow[] =>
    Object.entries(grid)
      .filter(([, m]) => m > 0)
      .map(([k, m]) => {
        const [kind, criticality] = k.split("|");
        return { kind: kind as CadenceRow["kind"], criticality, months: m };
      });
  return (
    <>
      <section className="flex flex-col gap-2" aria-label={t("sicurezza.config.cadence")}>
        <SectionTitle>{t("sicurezza.config.cadence")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("sicurezza.config.cadenceIntro")}</p>
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left">
            <thead>
              <tr>
                <th className="label p-2">{t("sicurezza.f.kind")}</th>
                {c.criticalities.map((cr) => (
                  <th key={cr} className="label p-2">
                    {cr}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {TEST_KINDS.filter((k) => c.kinds.includes(k)).map((k) => (
                <tr key={k} className="border-t border-hair">
                  <th className="p-2 font-normal">{t(`sicurezza.kind.${k}`)}</th>
                  {c.criticalities.map((cr) => (
                    <td key={cr} className="p-2">
                      <input
                        className="field w-20"
                        type="number"
                        min={0}
                        max={120}
                        aria-label={`${t(`sicurezza.kind.${k}`)} ${cr}`}
                        value={grid[`${k}|${cr}`] ?? 0}
                        onChange={(e) => setGrid({ ...grid, [`${k}|${cr}`]: Number(e.target.value) })}
                      />
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="m-0 text-[12.5px] text-muted">{t("sicurezza.config.monthsHint")}</p>
        <div className="flex flex-wrap gap-4">
          <label className="flex flex-col gap-1">
            <span className="label">{t("sicurezza.config.notice")}</span>
            <input
              className="field w-28"
              type="number"
              min={1}
              max={365}
              value={notice}
              onChange={(e) => setNotice(Number(e.target.value))}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("sicurezza.config.dueBefore")}</span>
            <input
              className="field w-28"
              type="number"
              min={0}
              max={90}
              value={due}
              onChange={(e) => setDue(Number(e.target.value))}
            />
          </label>
        </div>
        <div>
          <button
            className="btn btn-primary"
            disabled={busy}
            onClick={() => onSave({ cadence: cadence(), notice_days: notice, due_days_before: due })}
          >
            {t("sicurezza.save")}
          </button>
        </div>
      </section>
      <section className="flex flex-col gap-2" aria-label={t("sicurezza.config.template")}>
        <SectionTitle>{t("sicurezza.config.template")}</SectionTitle>
        <p className="m-0 text-[12.5px] text-muted">{t("sicurezza.config.templateIntro")}</p>
        {c.kinds.map((k) => (
          <label key={k} className="flex flex-col gap-1">
            <span className="label">{t(`sicurezza.kind.${k}`)}</span>
            <textarea
              className="field"
              rows={4}
              value={tpl[k] ?? ""}
              onChange={(e) => setTpl({ ...tpl, [k]: e.target.value })}
            />
          </label>
        ))}
        <div>
          <button
            className="btn"
            disabled={busy}
            onClick={() =>
              onSave({
                checklist_template: Object.fromEntries(
                  Object.entries(tpl).map(([k, v]) => [
                    k,
                    v
                      .split("\n")
                      .map((x) => x.trim())
                      .filter(Boolean),
                  ]),
                ),
              })
            }
          >
            {t("sicurezza.save")}
          </button>
        </div>
      </section>
    </>
  );
}
