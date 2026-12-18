// Catalogo del portale → una voce → «Crea un campo nuovo»: crea il campo personalizzato e lo collega
// già al tipo della voce, senza passare da «Campi personalizzati» (verifica di usabilità K25).
// Serve il ruolo che configura i campi (fields.admin): senza, il server lo dice e il campo non si crea.
import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../api";
import { DATA_TYPE_LABELS, fieldsApi, type DataType } from "../fieldsApi";
import { useT } from "../i18n/react";
import { Select } from "../select";
import { ErrorNote } from "../ui";

/** I tipi di dato che bastano a una domanda del modulo; quelli con valori o riferimenti si creano in «Campi personalizzati». */
const TYPES: DataType[] = ["string", "text", "integer", "decimal", "boolean", "date", "url"];

/** «Data di go-live» → «data_di_go_live»: chiave tecnica valida (minuscole senza accenti, cifre e _). */
export function chiaveDa(name: string): string {
  const k = name
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .slice(0, 56);
  return /^[a-z]/.test(k) ? k : `campo_${k}`.replace(/_$/, "");
}

export function CampoNuovo({
  entryType,
  typeName,
  onCreated,
  onCancel,
}: {
  entryType: string;
  typeName: string;
  /** Il campo è creato e collegato al tipo: il modulo lo aggiunge al passo. */
  onCreated: (f: { key: string; name: string; required: boolean }) => void;
  onCancel: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const [name, setName] = useState("");
  const [dataType, setDataType] = useState<DataType>("string");
  const [required, setRequired] = useState(false);
  const create = useMutation({
    mutationFn: async () => {
      const base = chiaveDa(name);
      let field = null;
      for (let i = 1; i <= 8 && !field; i++) {
        try {
          field = await fieldsApi.create({
            key: i === 1 ? base : `${base}_${i}`,
            name: name.trim(),
            data_type: dataType,
          });
        } catch (e) {
          // Chiave già usata da un altro campo: si riprova con un numero in fondo.
          if (!(e instanceof ApiError && (e.status === 409 || e.field === "key")) || i === 8) throw e;
        }
      }
      // Il «obbligatorio» è del modulo, non del tipo: altrove (richieste dall'elenco, importazioni) non cambia nulla.
      await fieldsApi.associate(field!.key, entryType, {
        required: false,
        required_from: "",
        visible_when: "",
        section: "",
      });
      return field!;
    },
    onSuccess: (f) => {
      for (const k of ["portal-catalog", "fields-admin", "query-fields", "type-fields", "portal-preview"])
        qc.invalidateQueries({ queryKey: [k] });
      onCreated({ key: f.key, name: f.name, required });
    },
  });
  return (
    <form
      className="flex flex-col gap-3 border-l-2 border-rule pl-3"
      data-testid="campo-nuovo"
      onSubmit={(e) => {
        e.preventDefault();
        if (name.trim() && !create.isPending) create.mutate();
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">{t("configurazione.portale.newFieldHint", { type: typeName })}</p>
      <div className="flex flex-wrap items-end gap-3">
        <label className="flex min-w-0 flex-1 basis-56 flex-col gap-1.5">
          <span className="label">{t("configurazione.portale.newFieldName")}</span>
          <input
            className="field"
            required
            maxLength={200}
            value={name}
            onChange={(e) => setName(e.target.value)}
            data-testid="campo-nuovo-nome"
          />
        </label>
        <label className="flex flex-col gap-1.5">
          <span className="label">{t("configurazione.portale.newFieldType")}</span>
          <Select
            className="field"
            value={dataType}
            onChange={(e) => setDataType(e.target.value as DataType)}
            data-testid="campo-nuovo-tipo"
          >
            {TYPES.map((k) => (
              <option key={k} value={k}>
                {DATA_TYPE_LABELS[k]}
              </option>
            ))}
          </Select>
        </label>
      </div>
      <label className="flex items-center gap-2">
        <input type="checkbox" checked={required} onChange={(e) => setRequired(e.target.checked)} />
        <span>{t("configurazione.portale.newFieldRequired")}</span>
      </label>
      <ErrorNote error={create.error} />
      <span className="flex gap-2">
        <button
          type="submit"
          className="btn btn-primary touch-44"
          disabled={!name.trim() || create.isPending}
          data-testid="campo-nuovo-crea"
        >
          {t("configurazione.portale.newFieldCreate")}
        </button>
        <button type="button" className="btn touch-44" onClick={onCancel}>
          {t("configurazione.common.annulla")}
        </button>
      </span>
    </form>
  );
}
