// «Una protezione lo ferma»: quale, e come lo si sa. Vale per tutto ciò che sta dietro la stessa protezione.
import { useState, type FormEvent } from "react";
import { useMutation } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { reachApi, type ReachApp } from "../../api/reachApi";
import { useProtections, useReload } from "./data";
import { Labelled } from "./parts";

type Props = { a: ReachApp; cve: string; onSaved: () => void; onDone: () => void };

export function StopForm({ a, cve, onSaved, onDone }: Props) {
  const t = useT();
  const reload = useReload();
  const list = useProtections().data?.items ?? [];
  const here = [...a.protections, ...a.idle];
  const items = list.filter((p) => here.includes(p.name));
  const [picked, setPicked] = useState("");
  const [note, setNote] = useState("");
  const chosen = items.find((p) => p.id === picked) ?? (items.length === 1 ? items[0] : undefined);
  const save = useMutation({
    mutationFn: () => reachApi.block(chosen!.id, cve, true, note.trim()),
    onSuccess: () => {
      reload();
      onSaved();
      onDone();
    },
  });
  if (here.length === 0)
    return (
      <p className="m-0 border-l-2 border-hair pl-3">
        {t("reach.s.none")}{" "}
        <Link to="/devsecops/reach" search={{ view: "protections" }}>
          {t("reach.s.add")}
        </Link>
      </p>
    );
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (chosen && note.trim()) save.mutate();
  };
  return (
    <form className="flex flex-col gap-3 border-l-2 border-hair pl-3" onSubmit={submit}>
      {items.length > 1 && (
        <Labelled label={t("reach.s.which")}>
          <Select className="field" value={picked} onChange={(e) => setPicked(e.target.value)}>
            <option value="">{t("reach.c.pick")}</option>
            {items.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      <Labelled label={t("reach.s.how")}>
        <input
          className="field"
          maxLength={2000}
          value={note}
          placeholder={t("reach.s.hint")}
          onChange={(e) => setNote(e.target.value)}
        />
      </Labelled>
      <p className="m-0 text-[13px] text-muted">{t("reach.s.note")}</p>
      {chosen && !chosen.works && <p className="m-0 text-[13px] text-flag">{t("reach.s.idle")}</p>}
      <ErrorNote error={save.error} />
      <div className="flex flex-wrap gap-2">
        <button type="submit" className="btn btn-primary" disabled={!chosen || !note.trim() || save.isPending}>
          {t("reach.s.go")}
        </button>
        <button type="button" className="btn btn-quiet" onClick={onDone}>
          {t("reach.pf.cancel")}
        </button>
      </div>
    </form>
  );
}
