import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { budgetApi, portfolioApi, type BudgetSettings } from "../../api";
import { MoneyInput } from "../../components/MoneyInput";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { amountText, parseAmount } from "../../lib/money";
import { Field, mny } from "./budget-ui";

type Decider = BudgetSettings["transfer_body_kind"];
const BODIES: Exclude<Decider, "finance">[] = [
  "investment_committee",
  "steering",
  "architecture_board",
  "cab",
  "other",
];

/** Chi decide sopra la soglia, con il nome che l'organo ha nell'organizzazione. */
export function useDecider(): string {
  const t = useT();
  const settings = useQuery({ queryKey: ["budget", "settings"], queryFn: budgetApi.settings });
  const bodies = useQuery({ queryKey: ["bodies"], queryFn: portfolioApi.bodies, retry: false });
  const kind = settings.data?.transfer_body_kind ?? "investment_committee";
  if (kind === "finance") return t("budgetAreas.rules.finance");
  const own = (bodies.data?.items ?? []).filter((b) => !b.archived && b.kind === kind);
  return own.length === 1 ? own[0].name : t(`budget.settings.bodyKind.${kind}`);
}

/** «Regole»: fino a quanto Finanza sposta senza chiedere e chi decide sopra. Si cambiano dove si leggono. */
export function TransferRules({ cur }: { cur: string }) {
  const t = useT();
  const settings = useQuery({ queryKey: ["budget", "settings"], queryFn: budgetApi.settings });
  const who = useDecider();
  const [edit, setEdit] = useState(false);
  const s = settings.data;
  if (!s) return <ErrorNote error={settings.error} />;
  return (
    <section className="flex max-w-3xl flex-col gap-2" data-testid="regole-spostamenti">
      <SectionTitle
        aside={
          !edit && (
            <button type="button" className="text-accent underline max-md:min-h-11" onClick={() => setEdit(true)}>
              {t("budgetAreas.rules.change")}
            </button>
          )
        }
      >
        {t("budgetAreas.rules.title")}
      </SectionTitle>
      {edit ? (
        <EditRules s={s} onClose={() => setEdit(false)} />
      ) : (
        <p className="m-0">
          {s.transfer_threshold_cents == null
            ? t("budgetAreas.rules.free")
            : t("budgetAreas.rules.limit", { threshold: mny(s.transfer_threshold_cents, cur), who })}
        </p>
      )}
    </section>
  );
}

function EditRules({ s, onClose }: { s: BudgetSettings; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [who, setWho] = useState<Decider | "">(s.transfer_threshold_cents == null ? "" : s.transfer_body_kind);
  const [threshold, setThreshold] = useState(amountText(s.transfer_threshold_cents));
  const bodies = useQuery({ queryKey: ["bodies"], queryFn: portfolioApi.bodies });
  const present = (bodies.data?.items ?? []).filter((b) => !b.archived);
  // Si sceglie tra gli organi che ci sono; quello già indicato resta in elenco anche se non c'è più.
  const options = BODIES.flatMap((kind) => {
    const own = present.filter((b) => b.kind === kind);
    const name = own.length === 1 ? own[0].name : t(`budget.settings.bodyKind.${kind}`);
    if (own.length) return [{ kind, name }];
    return bodies.data && who === kind ? [{ kind, name: t("budgetAreas.rules.missing", { name }) }] : [];
  });
  const save = useMutation({
    mutationFn: () =>
      budgetApi.saveSettings(
        who === ""
          ? { clear_threshold: true }
          : { transfer_threshold_cents: parseAmount(threshold) ?? 0, transfer_body_kind: who },
      ),
    onSuccess: (r) => {
      qc.setQueryData(["budget", "settings"], r);
      onClose();
    },
  });
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      aria-label={t("budgetAreas.rules.title")}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <Field label={t("budgetAreas.rules.who")}>
        <Select className="field w-auto" value={who} onChange={(e) => setWho(e.target.value as Decider | "")}>
          <option value="">{t("budgetAreas.rules.nobody")}</option>
          <option value="finance">{t("budgetAreas.rules.finance")}</option>
          {options.map((o) => (
            <option key={o.kind} value={o.kind}>
              {o.name}
            </option>
          ))}
        </Select>
      </Field>
      {who !== "" && (
        <Field label={t("budgetAreas.rules.threshold")}>
          <MoneyInput className="w-36" required value={threshold} onValue={setThreshold} />
        </Field>
      )}
      <button className="btn btn-primary" disabled={save.isPending || (who !== "" && !parseAmount(threshold))}>
        {t("budgetAreas.rules.save")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {t("common.cancel")}
      </button>
      <ErrorNote error={save.error} />
    </form>
  );
}
