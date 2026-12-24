// Impostazioni della conformità: da quanti giorni avvisare prima che un'evidenza scada e quanto dura, di norma,
// un'evidenza nuova. Si vedono solo a chi può cambiarle (stesso permesso del server: GET/PUT /grc/settings).
import { useEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { grcApi } from "../../api/grcApi";
import { useT } from "../../i18n/react";

export function ComplianceSettings() {
  const t = useT();
  const qc = useQueryClient();
  const lib = useQuery({ queryKey: ["grc", "library"], queryFn: grcApi.library });
  const s = lib.data?.settings;
  const [notice, setNotice] = useState("");
  const [validity, setValidity] = useState("");
  useEffect(() => {
    if (!s) return;
    setNotice(String(s.expiry_notice_days));
    setValidity(String(s.default_validity_days));
  }, [s]);
  const save = useSingleSubmission({
    // I tipi di processo restano quelli di prima: qui non si cambiano.
    mutationFn: () =>
      grcApi.settings({
        expiry_notice_days: Number(notice),
        default_validity_days: Number(validity),
        process_types: s?.process_types ?? [],
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["grc"] }),
  });
  if (!lib.data || !lib.data.can_edit || !s) return null;
  const n = Number(notice);
  const v = Number(validity);
  const okNotice = notice.trim() !== "" && Number.isInteger(n) && n >= 0 && n <= 365;
  const okValidity = validity.trim() !== "" && Number.isInteger(v) && v >= 1 && v <= 1825;
  const changed = okNotice && okValidity && (n !== s.expiry_notice_days || v !== s.default_validity_days);
  return (
    <section
      className="flex max-w-3xl flex-col gap-2"
      aria-label={t("risks.norme.conf.titolo")}
      data-testid="conformita-impostazioni"
    >
      <SectionTitle>{t("risks.norme.conf.titolo")}</SectionTitle>
      <form
        className="flex flex-wrap items-start gap-4"
        onSubmit={(e) => {
          e.preventDefault();
          if (changed) save.mutate();
        }}
      >
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{t("risks.norme.conf.notice")}</span>
          <input
            className="field tabular"
            inputMode="numeric"
            value={notice}
            aria-invalid={!okNotice || undefined}
            onChange={(e) => setNotice(e.target.value)}
          />
          <span className="text-[12px] text-muted">{t("risks.norme.conf.noticeHelp")}</span>
        </label>
        <label className="flex w-44 flex-col gap-1">
          <span className="label">{t("risks.norme.conf.durata")}</span>
          <input
            className="field tabular"
            inputMode="numeric"
            value={validity}
            aria-invalid={!okValidity || undefined}
            onChange={(e) => setValidity(e.target.value)}
          />
          <span className="text-[12px] text-muted">{t("risks.norme.conf.durationHelp")}</span>
        </label>
        <div className="flex basis-full items-center gap-3">
          <button className="btn btn-primary touch-44" disabled={!changed || save.isPending}>
            {t("risks.norme.salva")}
          </button>
          {save.isSuccess && !changed && (
            <span role="status" className="text-[13px] text-muted">
              {t("risks.norme.salvata")}
            </span>
          )}
        </div>
      </form>
      <ErrorNote error={save.error} />
    </section>
  );
}
