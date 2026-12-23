// «Servizi esterni» (/external-services): che cosa usiamo che non è nostro, diviso per ciò che serve fare. I servizi a
// posto, quelli tolti e gli indirizzi nostri restano un titolo che si apre.
import { useDeferredValue, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { ErrorNote, Loading } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import type { External, Externals, ExternalState } from "../../api/externalsApi";
import { externalsByState, externalsFiltered, externalsWithin, WAYS, type ExternalsSearch } from "../../lib/externals";
import { GroupHead } from "../fleet/parts";
import { Labelled } from "../reach/parts";
import { useExternals } from "./data";
import { EditDialog } from "./EditDialog";
import { ExternalRow } from "./ExternalRow";
import { Frame } from "./Frame";

type Props = { search: ExternalsSearch; onSearch: (s: ExternalsSearch) => void };
const FIRST = 8;
const SHUT: readonly ExternalState[] = ["retired", "ours"];

export function ExternalServicesPage({ search, onSearch }: Props) {
  const t = useT();
  const q = useExternals();
  const go = useNavigate();
  const [adding, setAdding] = useState(false);
  const f = q.data;
  return (
    <Frame
      title={t("externals.title")}
      help={t("externals.help")}
      actions={
        f?.adds && (
          <button type="button" className="btn btn-primary" onClick={() => setAdding(true)}>
            {t("externals.add")}
          </button>
        )
      }
    >
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      {f && f.items.length === 0 && <p className="m-0 max-w-[75ch]">{t("externals.empty")}</p>}
      {f && f.items.length > 0 && <View f={f} search={search} onSearch={onSearch} />}
      {adding && f && (
        <EditDialog
          registry={f.registry}
          needsApplication={!f.manages}
          onClose={() => setAdding(false)}
          onDone={(x) => void go({ to: "/external-services/$id", params: { id: x.id } })}
        />
      )}
    </Frame>
  );
}

function View({ f, search, onSearch }: Props & { f: Externals }) {
  const t = useT();
  const late = useDeferredValue(search);
  const shown = externalsWithin(f.items, late);
  const count = (s: ExternalState) => shown.filter((x) => x.state === s).length;
  const used = shown.length - count("retired") - count("ours");
  const waiting = [
    count("new") > 0 && t("externals.sum.new", { count: count("new") }),
    count("fix") > 0 && t("externals.sum.fix", { count: count("fix") }),
  ].filter(Boolean);
  return (
    <>
      <Filters f={f} search={search} onSearch={onSearch} />
      {shown.length === 0 ? (
        <p className="m-0 text-muted">{t("externals.nothing")}</p>
      ) : (
        <p className="m-0 text-[17px] font-semibold" role="status">
          {t("externals.sum", { count: used })}{" "}
          {waiting.length > 0 ? `${waiting.join(", ")}.` : used > 0 && t("externals.sum.calm")}
        </p>
      )}
      {externalsByState(shown).map((g) => (
        <Group key={g.state} {...g} f={f} searching={!!late.q} />
      ))}
    </>
  );
}

function Group({
  state,
  items,
  f,
  searching,
}: {
  state: ExternalState;
  items: External[];
  f: Externals;
  searching: boolean;
}) {
  const t = useT();
  const closable = SHUT.includes(state) && !searching;
  const [shut, setShut] = useState(true);
  const [all, setAll] = useState(false);
  const hidden = closable && shut;
  const more = items.length - FIRST;
  return (
    <section aria-label={t(`externals.g.${state}`)} data-testid={`group-${state}`} className="flex min-w-0 flex-col">
      <GroupHead
        title={t(`externals.g.${state}`)}
        note={`${t("externals.count", { count: items.length })} · ${t(`externals.g.${state}Note`)}`}
        hot={state === "new"}
      >
        {closable && (
          <button type="button" className="btn btn-quiet" aria-expanded={!hidden} onClick={() => setShut(!shut)}>
            {t(hidden ? "fleet.n.show" : "fleet.n.hide")}
          </button>
        )}
      </GroupHead>
      {!hidden && (
        <ul className="m-0 list-none p-0">
          {(all ? items : items.slice(0, FIRST)).map((x) => (
            <ExternalRow key={x.id} x={x} manages={f.manages} registry={f.registry} />
          ))}
        </ul>
      )}
      {!hidden && more > 0 && !all && (
        <button type="button" className="btn btn-quiet mt-2 self-start" onClick={() => setAll(true)}>
          {t("fleet.n.more", { count: more })}
        </button>
      )}
    </section>
  );
}

function Filters({ f, search, onSearch }: Props & { f: Externals }) {
  const t = useT();
  const set = (next: ExternalsSearch) => onSearch({ ...search, ...next });
  return (
    <div
      role="group"
      aria-label={t("posture.f.region")}
      className="flex flex-wrap items-end gap-3 max-sm:[&>label]:basis-[calc(50%-6px)] [&>label]:!min-w-0 [&>label]:flex-none"
    >
      <Labelled label={t("fleet.f.find")}>
        <input
          type="search"
          className="field sm:w-72"
          placeholder={t("externals.f.findHint")}
          value={search.q ?? ""}
          onChange={(e) => set({ q: e.target.value || undefined })}
        />
      </Labelled>
      {(f.areas.length > 1 || search.area) && (
        <Labelled label={t("fleet.f.area")}>
          <Select
            className="field"
            value={search.area ?? ""}
            onChange={(e) => set({ area: e.target.value || undefined })}
          >
            <option value="">{t("fleet.f.all")}</option>
            {f.areas.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      <Labelled label={t("externals.edit.way")}>
        <Select
          className="field"
          value={search.way ?? ""}
          onChange={(e) => set({ way: WAYS.find((w) => w === e.target.value) })}
        >
          <option value="">{t("externals.f.wayAll")}</option>
          {WAYS.map((w) => (
            <option key={w} value={w}>
              {t(`externals.way.${w}`)}
            </option>
          ))}
        </Select>
      </Labelled>
      {(search.mine || f.items.some((x) => x.yours !== f.items[0].yours)) && (
        <Labelled label={t("externals.f.whose")}>
          <Select
            className="field"
            value={search.mine ? "mine" : ""}
            onChange={(e) => set({ mine: e.target.value === "mine" || undefined })}
          >
            <option value="">{t("externals.f.whoseAll")}</option>
            <option value="mine">{t("externals.f.whoseMine")}</option>
          </Select>
        </Labelled>
      )}
      {externalsFiltered(search) && (
        <button type="button" className="btn btn-quiet" onClick={() => onSearch({})}>
          {t("fleet.f.clear")}
        </button>
      )}
    </div>
  );
}
