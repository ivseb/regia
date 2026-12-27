import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { financeApi, type FundingSource } from "../../api";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { EditLink, NameEdit } from "./NameEdit";
import { Field, Table, Td, Th, useInvalidate } from "./finance-parts";

/** Chi mette i soldi, oltre al budget ordinario: serve solo a chi riceve fondi da più parti. */
export function FundingSources({ items, canWrite }: { items: FundingSource[]; canWrite: boolean }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [name, setName] = useState<string | null>(null);
  const add = useSingleSubmission({
    mutationFn: () => financeApi.createFundingSource(name ?? ""),
    onSuccess: () => {
      invalidate();
      setName(null);
    },
  });
  if (items.length === 0 && !canWrite) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("financeSettings.sources")}>
      <SectionTitle>{t("financeSettings.sources")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("financeSettings.sourcesHelp")}</p>
      {items.length > 0 && (
        <Table
          head={
            <>
              <Th>{t("budget.fin.nome")}</Th>
              {canWrite && <Th />}
            </>
          }
        >
          {items.map((f) => (
            <SourceRow key={f.id} f={f} canWrite={canWrite} />
          ))}
        </Table>
      )}
      {canWrite && name == null && (
        <p className="m-0">
          <button type="button" className="btn" onClick={() => setName("")}>
            {t("financeSettings.addSource")}
          </button>
        </p>
      )}
      {name != null && (
        <form
          className="flex flex-wrap items-end gap-2"
          aria-label={t("financeSettings.addSource")}
          onSubmit={(e) => {
            e.preventDefault();
            add.mutate();
          }}
        >
          <Field label={t("budget.fin.nome")}>
            <input className="field w-64" required autoFocus value={name} onChange={(e) => setName(e.target.value)} />
          </Field>
          <button className="btn btn-primary" disabled={add.isPending}>
            {t("budget.fin.add")}
          </button>
          <button type="button" className="btn" onClick={() => setName(null)}>
            {t("budget.fin.annulla")}
          </button>
          <ErrorNote error={add.error} />
        </form>
      )}
    </section>
  );
}

function SourceRow({ f, canWrite }: { f: FundingSource; canWrite: boolean }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [editing, setEditing] = useState(false);
  const save = useMutation({
    mutationFn: (p: { name?: string; code?: string; active?: boolean }) => financeApi.updateFundingSource(f.id, p),
    onSuccess: () => {
      setEditing(false);
      invalidate();
    },
  });
  const label = t("budget.fin.renameSource", { name: f.name });
  if (editing)
    return (
      <tr className="border-b border-hair">
        <Td colSpan={2}>
          <NameEdit
            item={f}
            label={label}
            pending={save.isPending}
            error={save.error}
            onSave={save.mutate}
            onCancel={() => setEditing(false)}
          />
        </Td>
      </tr>
    );
  return (
    <tr className={`border-b border-hair ${f.active ? "" : "text-muted"}`}>
      <Td>
        {f.name}
        {!f.active && <span className="ml-2 text-[12px]">{t("budget.fin.spenta")}</span>}
      </Td>
      {canWrite && (
        <Td right>
          <EditLink
            label={label}
            onClick={() => {
              save.reset();
              setEditing(true);
            }}
          />
        </Td>
      )}
    </tr>
  );
}
