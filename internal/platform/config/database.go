package config

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"time"
)

// Database raccoglie i limiti di entrambi i pool, anche con il server incluso.
type Database struct {
	PoolSize               int32         `env:"REGIA_DB_POOL_SIZE" default:"0" area:"Database" desc:"Massimo di connessioni applicative per replica. Zero conserva il valore di pgx o dell’URL."`
	OwnerPoolSize          int32         `env:"REGIA_DB_OWNER_POOL_SIZE" default:"4" area:"Database" desc:"Massimo di connessioni di piattaforma per replica."`
	AcquireTimeout         time.Duration `env:"REGIA_DB_ACQUIRE_TIMEOUT" default:"0s" area:"Database" desc:"Tempo massimo per ottenere una connessione dal pool. Zero usa la scadenza del chiamante."`
	ConnectTimeout         time.Duration `env:"REGIA_DB_CONNECT_TIMEOUT" default:"0s" area:"Database" desc:"Tempo massimo di connessione. Zero conserva il valore del driver o dell’URL."`
	LockTimeout            time.Duration `env:"REGIA_DB_LOCK_TIMEOUT" default:"0s" area:"Database" desc:"Attesa massima per ciascun blocco. Zero conserva il valore del server o dell’URL."`
	StatementTimeout       time.Duration `env:"REGIA_DB_STATEMENT_TIMEOUT" default:"15s" area:"Database" desc:"Tempo massimo per istruzione, escluso il corpo delle migrazioni. Zero disattiva il limite."`
	IdleTransactionTimeout time.Duration `env:"REGIA_DB_IDLE_TRANSACTION_TIMEOUT" default:"30s" area:"Database" desc:"Inattività massima in transazione. Zero disattiva il limite."`
}

// DatabaseDefaults serve a chi apre i pool senza leggere l'ambiente, per esempio nelle prove.
func DatabaseDefaults() Database {
	defaults, err := loadDatabase(func(_ string, def string) string { return def })
	if err != nil {
		panic(err)
	}
	return defaults
}

func loadDatabase(read func(string, string) string) (Database, error) {
	var d Database
	var errs []error
	v := reflect.ValueOf(&d).Elem()
	for i := range v.NumField() {
		field := v.Type().Field(i)
		key := field.Tag.Get("env")
		value := read(key, field.Tag.Get("default"))
		if field.Type.Kind() == reflect.Int32 {
			n, err := strconv.ParseInt(value, 10, 32)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s richiede un numero intero", key))
				continue
			}
			v.Field(i).SetInt(n)
			continue
		}
		duration, err := time.ParseDuration(value)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s richiede una durata", key))
			continue
		}
		v.Field(i).SetInt(int64(duration))
	}
	return d, errors.Join(append(errs, d.validate())...)
}

func (d Database) validate() error {
	var errs []error
	if d.PoolSize < 0 {
		errs = append(errs, errors.New("REGIA_DB_POOL_SIZE deve essere almeno 0"))
	}
	if d.OwnerPoolSize < 1 {
		errs = append(errs, errors.New("REGIA_DB_OWNER_POOL_SIZE deve essere almeno 1"))
	}
	// PostgreSQL riceve gli intervalli come interi in millisecondi: arrotondare a zero toglierebbe il limite.
	v := reflect.ValueOf(d)
	for i := range v.NumField() {
		if t, ok := v.Field(i).Interface().(time.Duration); ok && (t < 0 || t%time.Millisecond != 0 || t.Milliseconds() > math.MaxInt32) {
			errs = append(errs, fmt.Errorf("%s richiede millisecondi interi tra 0 e %d", v.Type().Field(i).Tag.Get("env"), math.MaxInt32))
		}
	}
	return errors.Join(errs...)
}
