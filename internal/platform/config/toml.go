package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"regia/internal/platform/config/env"
)

// Stessi nomi dell'ambiente anche nel TOML, senza un secondo elenco di alias.
// Non si riporta l'errore del decodificatore perché può contenere righe con segreti.
func readTOML(path string, fields []env.Field) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	var entries map[string]any
	if err != nil || toml.Unmarshal(data, &entries) != nil {
		return nil, fmt.Errorf("REGIA_CONFIG_FILE: %w", invalid("toml"))
	}
	allowed := map[string]reflect.Kind{}
	for _, f := range fields {
		switch f.Name {
		case "REGIA_CONFIG_FILE", "GOMEMLIMIT", "REGIA_PG_TEST_NOFSYNC":
			continue
		}
		allowed[f.Name] = f.Value.Kind()
		if f.Secret {
			allowed[f.Name+"_FILE"] = reflect.String
		}
	}
	values := map[string]string{}
	var errs []error
	for _, k := range slices.Sorted(maps.Keys(entries)) {
		kind, ok := allowed[k]
		if !ok {
			errs = append(errs, fmt.Errorf("%q: %w", k, invalid("key")))
			continue
		}
		v, ok := tomlString(entries[k], kind)
		if !ok {
			errs = append(errs, fmt.Errorf("%s: %w", k, invalid("value")))
			continue
		}
		values[k] = v
	}
	return values, errors.Join(errs...)
}

func tomlString(value any, kind reflect.Kind) (string, bool) {
	switch x := value.(type) {
	case string:
		return x, true
	case bool:
		return fmt.Sprint(x), kind == reflect.Bool
	case int64:
		return fmt.Sprint(x), kind == reflect.Int || kind == reflect.Int32
	case []any:
		var items []string
		for _, item := range x {
			s, ok := item.(string)
			if !ok {
				return "", false
			}
			items = append(items, s)
		}
		return strings.Join(items, " "), kind == reflect.Slice
	default:
		return "", false
	}
}
