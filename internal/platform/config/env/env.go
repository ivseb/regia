// Package env collega le variabili d'ambiente ai campi dichiarati dal server e dalla CLI di CI.
// Usa solo la libreria standard perché regia-ci si compila senza scaricare dipendenze.
package env

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
)

// Lookup legge anche i metadati dei fornitori di CI (ramo, esecuzione, repository).
func Lookup(name string) (string, bool) { return os.LookupEnv(name) }

// Field contiene i metadati per il manuale e il riferimento al campo da valorizzare.
type Field struct {
	Name, Area, Default, Required, Description, Flag string
	Secret                                           bool
	Value                                            reflect.Value
}

// Fields visita anche le sezioni annidate. Un campo nuovo senza dichiarazione deve
// emergere quando si genera e verifica il manuale.
func Fields(ptr any) []Field {
	v := reflect.ValueOf(ptr).Elem()
	var out []Field
	for i := 0; i < v.NumField(); i++ {
		f, t := v.Field(i), v.Type().Field(i)
		if !t.IsExported() {
			continue
		}
		if f.Kind() == reflect.Struct {
			out = append(out, Fields(f.Addr().Interface())...)
			continue
		}
		tag := t.Tag
		if tag.Get("env") == "" || tag.Get("area") == "" || tag.Get("desc") == "" {
			panic("config: " + t.Name)
		}
		out = append(out, Field{Name: tag.Get("env"), Area: tag.Get("area"), Default: tag.Get("default"),
			Required: tag.Get("required"), Description: tag.Get("desc"), Flag: tag.Get("flag"), Secret: tag.Get("secret") == "true", Value: f})
	}
	return out
}

// Read risolve le due sorgenti dei segreti senza esporre percorsi o contenuti negli errori.
func (f Field) Read(lookup func(string) (string, bool)) (value, source string, err error) {
	raw, set := lookup(f.Name)
	if f.Secret {
		file, present := lookup(f.Name + "_FILE")
		if present && set {
			return "", "", fmt.Errorf("%s e %s_FILE si escludono a vicenda", f.Name, f.Name)
		}
		if present {
			v, err := ReadSecret(file)
			if err != nil {
				return "", "", fmt.Errorf("%s_FILE: %w", f.Name, err)
			}
			return v, "file", nil
		}
	}
	if raw == "" {
		return f.Default, "default", nil
	}
	return raw, "env", nil
}

// ReadSecret rimuove solo le terminazioni di riga: gli spazi possono far parte del segreto.
func ReadSecret(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("file non leggibile")
	}
	value := strings.TrimRight(string(b), "\r\n")
	if value == "" {
		return "", errors.New("file vuoto")
	}
	return value, nil
}
