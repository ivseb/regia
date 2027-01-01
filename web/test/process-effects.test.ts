import assert from "node:assert/strict";
import { test } from "node:test";
import type { PublishPreview } from "../src/api";
import { loadApplicationLanguage, setLang } from "../src/i18n/core.ts";
import { archiveEffects, publishEffects } from "../src/pages/processes/processEffects.ts";

await setLang("it", false);
await loadApplicationLanguage("it");

const proc = (key: string, priority: number, applies_when = "", elements = 0, over = {}) => ({
  key,
  name: key.toUpperCase(),
  type: "request",
  type_name: "Richiesta",
  priority,
  applies_when,
  archived: false,
  versions: [{ status: "published", elements }],
  ...over,
});

test("archiving the only process says that new items start without approvals", () => {
  const only = proc("a", 1, "", 3);
  const out = archiveEffects(only, [
    only,
    proc("z", 1, "", 0, { type: "risk" }),
    proc("old", 2, "", 0, { archived: true }),
  ]);
  assert.match(out[0], /senza fasi guidate e senza approvazioni/);
  assert.match(out[1], /I 3 elementi/);
});

test("archiving names the process that takes the new items", () => {
  const a = proc("a", 1);
  assert.match(archiveEffects(a, [a, proc("b", 2)])[0], /seguiranno «B»\./);
  assert.match(archiveEffects(a, [a, proc("c", 3), proc("b", 2, "driver: x")])[0], /seguiranno «B» .*altrimenti «C»/);
});

test("when only conditional processes are left, the other items can't be created", () => {
  const a = proc("a", 5);
  assert.match(archiveEffects(a, [proc("b", 2, "driver: x"), a])[0], /«B» .*non si potranno creare/);
});

test("a process that never wins, or has nothing in force, changes nothing for new items", () => {
  const late = proc("late", 9);
  assert.match(archiveEffects(late, [proc("b", 2), late])[0], /non cambia niente/);
  assert.deepEqual(archiveEffects({ ...late, versions: [{ status: "draft" }] }, []), []);
});

test("publishing says what happens to the items already started, stage by stage", () => {
  const preview = {
    version: 4,
    in_force: 3,
    withdrawn: 0,
    plan: {
      groups: [
        { from_version: 3, phase: "Bozza", count: 2, mode: "auto", target_phase: "Bozza" },
        { from_version: 2, phase: "Stima", count: 1, mode: "auto", target_phase: "Analisi" },
        { from_version: 3, phase: "Attesa", count: 5, mode: "manual", missing: true },
        { from_version: 3, phase: "Lavori", count: 7, mode: "stay" },
      ],
      stay: 7,
    },
  } as unknown as PublishPreview;
  const out = publishEffects(preview);
  assert.equal(out.length, 5);
  assert.match(out[0], /v4 prende subito il posto della v3/);
  assert.match(out[1], /^2 elementi in «Bozza» passano dalla v3 alla v4\.$/);
  assert.match(out[2], /^1 elemento in «Stima» passa dalla v2 alla v4, in «Analisi»\.$/);
  assert.match(out[3], /^5 elementi in «Attesa» .*a mano/);
  assert.match(out[4], /^7 altri elementi/);
});
