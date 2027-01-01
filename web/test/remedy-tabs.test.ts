// Il pulsante che porta a rimediare dice il nome della scheda, non la sua chiave: «Apri il piano», mai «Apri plan».
import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import it from "../src/i18n/it/remedy.ts";
import en from "../src/i18n/en/remedy.ts";

const root = new URL("../../", import.meta.url);
const files = execFileSync("git", ["grep", "-l", 'Kind: *"tab"', "--", "internal/**/*.go"], {
  cwd: root,
  encoding: "utf8",
});

test("ogni scheda a cui rimanda un controllo del server ha un nome nelle due lingue", () => {
  const tabs = new Set<string>();
  for (const f of files.trim().split("\n"))
    for (const m of readFileSync(new URL(f, root), "utf8").matchAll(/Kind: *"tab", *Target: *"(\w+)"/g)) tabs.add(m[1]);
  assert.ok(tabs.has("plan") && tabs.has("analysis"), [...tabs].join());
  for (const tab of tabs)
    for (const source of [it, en] as Record<string, unknown>[])
      assert.ok(source[`remedy.tabName.${tab}`], `remedy.tabName.${tab}`);
});
