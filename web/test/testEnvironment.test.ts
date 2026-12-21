import { test } from "node:test";
import assert from "node:assert/strict";
import { testEnvironment } from "../e2e/testEnvironment.ts";

test("il server temporaneo ignora la configurazione dell'istanza", () => {
  const source = {
    PATH: "/bin",
    REGIA_PG_BIN: "/pg",
    REGIA_CONFIG_FILE: "unused",
    DATABASE_URL: "unused",
    DATABASE_URL_FILE: "unused",
    REGIA_APP_DATABASE_URL: "unused",
    REGIA_APP_DATABASE_URL_FILE: "unused",
    REGIA_ADMIN_PASSWORD_FILE: "unused",
    REGIA_BACKUP_DIR: "unused",
    REGIA_DATA_DIR: "unused",
  };
  assert.deepEqual(testEnvironment(source), { PATH: "/bin", REGIA_PG_BIN: "/pg", REGIA_PG_TEST_NOFSYNC: "1" });
  assert.equal(source.REGIA_CONFIG_FILE, "unused");
});
