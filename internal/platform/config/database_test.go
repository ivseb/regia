package config

import (
	"flag"
	"strings"
	"testing"
	"time"
)

func TestDatabaseSettings(t *testing.T) {
	defaults := DatabaseDefaults()
	if defaults != (Database{OwnerPoolSize: 4, StatementTimeout: 15 * time.Second, IdleTransactionTimeout: 30 * time.Second}) {
		t.Fatalf("valori predefiniti: %+v", defaults)
	}
	for name, value := range map[string]string{
		"REGIA_DB_POOL_SIZE": "9", "REGIA_DB_OWNER_POOL_SIZE": "2", "REGIA_DB_ACQUIRE_TIMEOUT": "100ms", "REGIA_DB_CONNECT_TIMEOUT": "2s",
		"REGIA_DB_LOCK_TIMEOUT": "3s", "REGIA_DB_STATEMENT_TIMEOUT": "0", "REGIA_DB_IDLE_TRANSACTION_TIMEOUT": "1m",
	} {
		t.Setenv(name, value)
	}
	read := func() (Config, error) { return Load(flag.NewFlagSet("database", flag.ContinueOnError), nil) }
	c, err := read()
	want := Database{PoolSize: 9, OwnerPoolSize: 2, AcquireTimeout: 100 * time.Millisecond, ConnectTimeout: 2 * time.Second, LockTimeout: 3 * time.Second, IdleTransactionTimeout: time.Minute}
	if err != nil || c.Database != want {
		t.Fatalf("opzioni: %+v, %v", c.Database, err)
	}
	invalid := map[string]string{
		"REGIA_DB_POOL_SIZE": "2147483648", "REGIA_DB_OWNER_POOL_SIZE": "0", "REGIA_DB_CONNECT_TIMEOUT": "-1s",
		"REGIA_DB_LOCK_TIMEOUT": "0.5ms", "REGIA_DB_STATEMENT_TIMEOUT": "invalid", "REGIA_DB_IDLE_TRANSACTION_TIMEOUT": "2147483648ms",
	}
	for k, v := range invalid {
		t.Setenv(k, v)
	}
	_, err = read()
	for k := range invalid {
		if err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("manca %s nell’errore %v", k, err)
		}
	}
}
