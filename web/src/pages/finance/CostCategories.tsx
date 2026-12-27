import { useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { financeApi, type CostCategory } from "../../api";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { EditLink, NameEdit } from "./NameEdit";
import { Field, Table, Td, Th, useInvalidate } from "./finance-parts";

/** Per che cosa si spende: le voci che si scelgono scrivendo un budget o registrando una fattura. */
export function CostCategories({ items, canWrite }: { items: CostCategory[]; canWrite: boolean }) {
  const t = useT();
  const [adding, setAdding] = useState(false);
  return (
    <section className="flex flex-col gap-3" aria-label={t("financeSettings.categories")}>
      <SectionTitle>{t("financeSettings.categories")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("financeSettings.categoriesHelp")}</p>
      <Table
        head={
          <>
            <Th>{t("budget.fin.nome")}</Th>
            <Th>{t("financeSettings.nature")}</Th>
            <Th hide="hidden sm:table-cell">{t("financeSettings.sourcing")}</Th>
            {canWrite && <Th />}
          </>
        }
      >
        {items.map((c) => (
          <CategoryRow key={c.id} c={c} canWrite={canWrite} />
        ))}
      </Table>
      {canWrite && !adding && (
        <p className="m-0">
          <button type="button" className="btn" onClick={() => setAdding(true)}>
            {t("financeSettings.addCategory")}
          </button>
        </p>
      )}
      {adding && <NewCategory onClose={() => setAdding(false)} />}
    </section>
  );
}

function CategoryRow({ c, canWrite }: { c: CostCategory; canWrite: boolean }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [editing, setEditing] = useState(false);
  const save = useMutation({
    mutationFn: (p: { name?: string; code?: string; active?: boolean }) => financeApi.updateCategory(c.id, p),
    onSuccess: () => {
      setEditing(false);
      invalidate();
    },
  });
  const label = t("budget.fin.renameCategory", { name: c.name });
  if (editing)
    return (
      <tr className="border-b border-hair">
        <Td colSpan={4}>
          <NameEdit
            item={c}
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
    <tr className={`border-b border-hair ${c.active ? "" : "text-muted"}`}>
      <Td>
        {c.name}
        {!c.active && <span className="ml-2 text-[12px]">{t("budget.fin.spenta")}</span>}
      </Td>
      <Td>{t(c.nature === "capex" ? "budgetAreas.nature.capex" : "budgetAreas.nature.opex")}</Td>
      <Td hide="hidden sm:table-cell">{t(`financeSettings.sourcing.${c.sourcing}`)}</Td>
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

function NewCategory({ onClose }: { onClose: () => void }) {
  const t = useT();
  const invalidate = useInvalidate();
  const [c, setC] = useState({ name: "", nature: "opex", sourcing: "external" });
  const add = useSingleSubmission({
    mutationFn: () => financeApi.createCategory({ ...c, code: "" }),
    onSuccess: () => {
      invalidate();
      onClose();
    },
  });
  return (
    <form
      className="flex flex-wrap items-end gap-3"
      aria-label={t("financeSettings.addCategory")}
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate();
      }}
    >
      <Field label={t("budget.fin.nome")}>
        <input
          className="field w-64"
          required
          autoFocus
          value={c.name}
          onChange={(e) => setC({ ...c, name: e.target.value })}
        />
      </Field>
      <Field label={t("financeSettings.nature")}>
        <Select className="field" value={c.nature} onChange={(e) => setC({ ...c, nature: e.target.value })}>
          <option value="opex">{t("budgetAreas.nature.opex")}</option>
          <option value="capex">{t("budgetAreas.nature.capex")}</option>
        </Select>
      </Field>
      <Field label={t("financeSettings.sourcing")}>
        <Select className="field" value={c.sourcing} onChange={(e) => setC({ ...c, sourcing: e.target.value })}>
          <option value="external">{t("financeSettings.sourcing.external")}</option>
          <option value="internal">{t("financeSettings.sourcing.internal")}</option>
        </Select>
      </Field>
      <button className="btn btn-primary" disabled={add.isPending}>
        {t("budget.fin.add")}
      </button>
      <button type="button" className="btn" onClick={onClose}>
        {t("budget.fin.annulla")}
      </button>
      <ErrorNote error={add.error} />
    </form>
  );
}
