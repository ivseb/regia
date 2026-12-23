// La scheda di un servizio esterno: poche domande, tutte in parole. Solo il nome e come si usa sono obbligatori; il resto si
// completa dopo, ed è ciò che la pagina segnala come mancante.
import { useState, type FormEvent } from "react";
import { Dialog } from "../../components/work-ui";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import type { AgreementKind, DataLevel, External, ExternalInput, Region, Way } from "../../api/externalsApi";
import { WAYS } from "../../lib/externals";
import { FormActions, Labelled } from "../reach/parts";
import { useExternalActions } from "./data";

const LEVELS: DataLevel[] = ["", "none", "usage", "personal", "sensitive"];
const REGIONS: Region[] = ["", "eu", "outside"];
const DEALS: AgreementKind[] = ["", "contract", "terms", "none"];

type Props = {
  x?: External;
  /** Le applicazioni che lo usano, quando si aggiunge da una di loro. */
  applications?: string[];
  registry: boolean;
  /** Chi guida un team indica quale delle sue applicazioni lo usa: senza non può aggiungerlo. */
  needsApplication?: boolean;
  onClose: () => void;
  onDone?: (x: External) => void;
};

function start(x: External | undefined, applications: string[]): ExternalInput {
  return {
    name: x?.name ?? "",
    provider: x?.provider ?? "",
    way: x?.way ?? "",
    purpose: x?.purpose ?? "",
    people: x?.people ?? "",
    data_level: x?.data_level ?? "",
    data: x?.data ?? "",
    region: x?.region ?? "",
    owner_id: x?.owner_id ?? "",
    agreement: x?.agreement.from_registry ? "contract" : (x?.agreement.kind ?? ""),
    agreement_ref: x?.agreement.ref ?? "",
    agreement_until: x?.agreement.from_registry ? "" : (x?.agreement.until ?? ""),
    addresses: x?.addresses ?? [],
    provider_id: x?.agreement.provider_id ?? "",
    applications,
  };
}

export function EditDialog({ x, applications = [], registry, needsApplication, onClose, onDone }: Props) {
  const t = useT();
  const { save } = useExternalActions(x?.id ?? "");
  const [f, setF] = useState(() => start(x, applications));
  const [addresses, setAddresses] = useState(f.addresses.join("\n"));
  const set = (next: Partial<ExternalInput>) => setF({ ...f, ...next });
  const personal = f.data_level === "personal" || f.data_level === "sensitive";
  const submit = (e: FormEvent) => {
    e.preventDefault();
    const { provider_id, ...rest } = f;
    save.mutate(
      { ...rest, addresses: addresses.split(/[\s,]+/).filter(Boolean), ...(registry ? { provider_id } : {}) },
      {
        onSuccess: (saved) => {
          onDone?.(saved);
          onClose();
        },
      },
    );
  };
  const ready = !!f.name.trim() && !!f.way && (!needsApplication || !!f.applications?.length);
  return (
    <Dialog title={x ? t("externals.edit.title", { name: x.name }) : t("externals.add")} onClose={onClose} wide>
      <form className="flex flex-col gap-4" onSubmit={submit}>
        <div className="flex flex-wrap gap-3">
          <Labelled label={t("externals.edit.name")}>
            <input
              className="field"
              required
              maxLength={200}
              value={f.name}
              onChange={(e) => set({ name: e.target.value })}
            />
          </Labelled>
          <Labelled label={t("externals.edit.provider")}>
            <input
              className="field"
              maxLength={200}
              value={f.provider}
              onChange={(e) => set({ provider: e.target.value })}
            />
          </Labelled>
        </div>
        <Labelled label={t("externals.edit.way")}>
          <Select className="field" value={f.way} onChange={(e) => set({ way: e.target.value as Way })}>
            <option value="">{t("externals.edit.choose")}</option>
            {WAYS.map((w) => (
              <option key={w} value={w}>
                {t(`externals.wayLong.${w}`)}
              </option>
            ))}
          </Select>
        </Labelled>
        <Labelled label={t("externals.edit.purpose")}>
          <input
            className="field"
            maxLength={500}
            placeholder={t("externals.edit.purposeHint")}
            value={f.purpose}
            onChange={(e) => set({ purpose: e.target.value })}
          />
        </Labelled>
        {!x && applications.length === 0 && (
          <Labelled label={t("externals.edit.applications")}>
            <EntitySelect
              kind="application"
              multiple
              value={f.applications ?? []}
              onChange={(v) => set({ applications: v })}
            />
          </Labelled>
        )}
        {f.way === "saas" && (
          <Labelled label={t("externals.edit.people")}>
            <input
              className="field"
              maxLength={200}
              placeholder={t("externals.edit.peopleHint")}
              value={f.people}
              onChange={(e) => set({ people: e.target.value })}
            />
          </Labelled>
        )}
        <div className="flex flex-wrap gap-3">
          <Labelled label={t("externals.edit.level")}>
            <Select
              className="field"
              value={f.data_level}
              onChange={(e) => set({ data_level: e.target.value as DataLevel })}
            >
              {LEVELS.map((l) => (
                <option key={l} value={l}>
                  {t(`externals.data.${l || "unknown"}`)}
                </option>
              ))}
            </Select>
          </Labelled>
          {f.data_level && f.data_level !== "none" && (
            <Labelled label={t("externals.edit.data")}>
              <input
                className="field"
                maxLength={500}
                placeholder={t("externals.edit.dataHint")}
                value={f.data}
                onChange={(e) => set({ data: e.target.value })}
              />
            </Labelled>
          )}
          {personal && (
            <Labelled label={t("externals.edit.region")}>
              <Select className="field" value={f.region} onChange={(e) => set({ region: e.target.value as Region })}>
                {REGIONS.map((r) => (
                  <option key={r} value={r}>
                    {t(`externals.edit.region.${r || "unknown"}`)}
                  </option>
                ))}
              </Select>
            </Labelled>
          )}
        </div>
        <Labelled label={t("externals.edit.owner")} hint={t("externals.edit.ownerHint")}>
          <EntitySelect
            kind="member"
            noneLabel={t("externals.edit.nobody")}
            value={f.owner_id}
            onChange={(v) => set({ owner_id: v })}
          />
        </Labelled>
        <Deal f={f} set={set} registry={registry} fromRegistry={!!x?.agreement.from_registry} />
        <details>
          <summary className="touch-44 cursor-pointer font-semibold text-accent">
            {t("externals.edit.addresses")}
          </summary>
          <label className="mt-2 flex flex-col gap-1">
            <span className="text-[13px] text-muted">{t("externals.edit.addressesHint")}</span>
            <textarea
              className="field font-mono text-[13px]"
              rows={3}
              aria-label={t("externals.edit.addresses")}
              value={addresses}
              onChange={(e) => setAddresses(e.target.value)}
            />
          </label>
        </details>
        <ErrorNote error={save.error} />
        <FormActions busy={save.isPending} ready={ready} onClose={onClose} />
      </form>
    </Dialog>
  );
}

type DealProps = {
  f: ExternalInput;
  set: (next: Partial<ExternalInput>) => void;
  registry: boolean;
  fromRegistry: boolean;
};

/** L'accordo. Se il fornitore è nel registro e lì c'è un contratto, si legge da lì e non si riscrive. */
function Deal({ f, set, registry, fromRegistry }: DealProps) {
  const t = useT();
  const linked = registry && fromRegistry && !!f.provider_id;
  return (
    <div className="flex flex-wrap gap-3">
      {registry && (
        <Labelled label={t("externals.edit.registry")} hint={t("externals.edit.registryHint")}>
          <EntitySelect
            kind="supplier"
            noneLabel={t("externals.edit.registryNone")}
            value={f.provider_id ?? ""}
            onChange={(v) => set({ provider_id: v })}
          />
        </Labelled>
      )}
      {!linked && (
        <Labelled label={t("externals.edit.deal")}>
          <Select
            className="field"
            value={f.agreement}
            onChange={(e) => set({ agreement: e.target.value as AgreementKind })}
          >
            {DEALS.map((d) => (
              <option key={d} value={d}>
                {t(`externals.deal.${d || "unknown"}`)}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      {!linked && (f.agreement === "contract" || f.agreement === "terms") && (
        <>
          <Labelled label={t("externals.edit.ref")}>
            <input
              className="field"
              maxLength={200}
              value={f.agreement_ref}
              onChange={(e) => set({ agreement_ref: e.target.value })}
            />
          </Labelled>
          <Labelled label={t("externals.edit.until")}>
            <input
              type="date"
              className="field"
              value={f.agreement_until}
              onChange={(e) => set({ agreement_until: e.target.value })}
            />
          </Labelled>
        </>
      )}
    </div>
  );
}
