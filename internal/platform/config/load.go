package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"time"

	"regia/internal/platform/config/env"
	"regia/internal/platform/i18n"
)

// Load legge l'ambiente e i flag prima di aprire il database.
func Load(fs *flag.FlagSet, args []string) (Config, error) {
	c, _, err := load(fs, args, env.Lookup)
	return c, err
}

// Print produce una riga per variabile. I percorsi dei file dei segreti restano privati.
func Print(w io.Writer, fs *flag.FlagSet, args []string) error {
	c, sources, err := load(fs, args, env.Lookup)
	if err != nil {
		return err
	}
	for _, f := range env.Fields(&c) {
		value := "***"
		if !f.Secret || f.Value.IsZero() {
			value = fmt.Sprint(f.Value.Interface())
		}
		if _, err := fmt.Fprintf(w, "%s=%q (%s)\n", f.Name, value, i18n.T("it", "config.source."+sources[f.Name])); err != nil {
			return err
		}
	}
	return nil
}

func load(fs *flag.FlagSet, args []string, lookup func(string) (string, bool)) (Config, map[string]string, error) {
	var c Config
	for _, f := range env.Fields(&c) {
		if f.Flag == "" {
			continue
		}
		help := i18n.T("it", "config.flag."+f.Flag)
		switch ptr := f.Value.Addr().Interface().(type) {
		case *string:
			fs.StringVar(ptr, f.Flag, f.Default, help)
		case *bool:
			fs.BoolVar(ptr, f.Flag, f.Default == "true", help)
		}
	}
	if err := fs.Parse(args); err != nil {
		return c, nil, err
	}
	flags := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { flags[f.Name] = true })
	if !flags["config"] {
		c.File, _ = lookup("REGIA_CONFIG_FILE")
	}
	file, fileErr := readTOML(c.File, env.Fields(&c))
	sources, err := readFields(&c, lookup, flags, file)
	c.SourceURL = strings.TrimRight(c.SourceURL, "/")
	c.OIDC.Issuer = strings.TrimSpace(c.OIDC.Issuer)
	c.OIDC.ClientID = strings.TrimSpace(c.OIDC.ClientID)
	c.OIDC.RedirectURL = strings.TrimSpace(c.OIDC.RedirectURL)
	data, errData := filepath.Abs(c.DataDir)
	c.DataDir = data
	if sources["REGIA_BACKUP_DIR"] == "default" {
		c.Backup.Dir = strings.Replace(c.Backup.Dir, "<data>", data, 1)
	}
	backup, errBackup := filepath.Abs(c.Backup.Dir)
	c.Backup.Dir = backup
	return c, sources, errors.Join(fileErr, err, errData, errBackup, c.validate())
}

// readFields non legge una variabile ignorata per precedenza del flag.
func readFields(ptr any, lookup func(string) (string, bool), flags map[string]bool, file map[string]string) (map[string]string, error) {
	sources := map[string]string{}
	var errs []error
	for _, f := range env.Fields(ptr) {
		if f.Flag != "" && flags[f.Flag] {
			sources[f.Name] = "flag"
			continue
		}
		v, source, err := f.Read(lookup)
		if source == "default" && file != nil {
			v, source, err = f.Read(func(k string) (string, bool) { s, ok := file[k]; return s, ok })
			if source == "env" {
				source = "toml"
			}
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sources[f.Name] = source
		if err := setField(f, v); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", f.Name, err))
		}
	}
	return sources, errors.Join(errs...)
}

func setField(f env.Field, v string) error {
	switch ptr := f.Value.Addr().Interface().(type) {
	case *string:
		*ptr = v
	case *bool:
		v = normalizeBool(f.Name, v)
		b, err := strconv.ParseBool(v)
		if err != nil {
			return invalid("bool")
		}
		*ptr = b
	case *time.Duration:
		if v == "" {
			v = "0"
		}
		d, err := time.ParseDuration(v)
		if err != nil || d < 0 {
			return invalid("duration")
		}
		*ptr = d
	case *int, *int32:
		if v == "" {
			v = "0"
		}
		n, err := strconv.ParseInt(v, 10, f.Value.Type().Bits())
		if err != nil {
			return invalid("int")
		}
		f.Value.SetInt(n)
	case *[]string:
		if f.Name == "REGIA_BRIEF_LOCAL_TENANTS" {
			v = strings.ReplaceAll(v, ",", " ")
		}
		*ptr = strings.Fields(v)
	case *[]netip.Prefix:
		for _, s := range strings.Fields(strings.ReplaceAll(v, ",", " ")) {
			p, err := netip.ParsePrefix(s)
			if err != nil {
				ip, err := netip.ParseAddr(s)
				if err != nil {
					return invalid("network")
				}
				p = netip.PrefixFrom(ip, ip.BitLen())
			}
			*ptr = append(*ptr, p.Masked())
		}
	default:
		panic("config: " + reflect.TypeOf(ptr).String())
	}
	return nil
}

func invalid(key string) error { return errors.New(i18n.T("it", "config.invalid."+key)) }

// TestNoFsync è usata anche dalle prove che avviano PostgreSQL senza avviare Regia.
func TestNoFsync() bool {
	var pg PGTest
	_, err := readFields(&pg, env.Lookup, nil, nil)
	return err == nil && pg.NoFsync == "1"
}

// L’importazione accettava anche le forme yes e on prima della lettura centralizzata.
func normalizeBool(name, v string) string {
	if v == "" {
		return "false"
	}
	if name == "REGIA_IMPORT_ALLOW_PRIVATE" || name == "REGIA_WORKERS" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "yes", "on", "true", "1":
			return "true"
		case "no", "off", "false", "0":
			return "false"
		}
	}
	return v
}
