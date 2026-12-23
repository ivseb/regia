// «Controlla da sola quali problemi sono usati in attacchi»: accende gli elenchi pubblici e dice a che punto sono.
import { useT } from "../../i18n/react";
import { fmtDateTime, fmtNumber } from "../../i18n/format";
import type { Config, Policy, PublicList } from "../../api/vulnApi";

type Props = { p: Policy; set: (f: (p: Policy) => Policy) => void; cfg: Config; ro: boolean };

export function PublicLists({ p, set, cfg, ro }: Props) {
  const t = useT();
  return (
    <div className="max-w-3xl" data-testid="public-lists">
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1 size-4"
          disabled={ro}
          checked={p.public_lists}
          onChange={(e) => set((q) => ({ ...q, public_lists: e.target.checked }))}
        />
        <span>
          <strong className="font-semibold">{t("settings.vuln.lists.label")}</strong>
          <span className="block text-[12px] text-muted">{t("settings.vuln.lists.hint")}</span>
        </span>
      </label>
      {p.public_lists && cfg.policy.public_lists && <State lists={cfg.public_lists} />}
    </div>
  );
}

function State({ lists }: { lists: PublicList[] }) {
  const t = useT();
  const list = lists.find((l) => l.name === "exploited");
  const problem = lists.find((l) => l.problem)?.problem;
  const read = list?.read_at
    ? t("settings.vuln.lists.read", { date: fmtDateTime(list.read_at), entries: fmtNumber(list.entries) })
    : "";
  return (
    <p className="m-0 mt-1 pl-6 text-[13px]" role="status">
      {problem ? (
        <>
          <strong className="text-danger">{t(`settings.vuln.lists.problem.${problem}`)}</strong>{" "}
          {t("settings.vuln.lists.retry")} {read}
        </>
      ) : (
        read || t("settings.vuln.lists.first")
      )}
    </p>
  );
}
