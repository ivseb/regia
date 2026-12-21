package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"regia/internal/platform/config"
	"regia/internal/platform/i18n"
)

// Questi controlli funzionano anche senza una cartella dati o un server PostgreSQL.
func cmdConfig(args []string, w io.Writer) error {
	usage := errors.New(i18n.T("it", "config.usage"))
	if len(args) == 0 {
		return usage
	}
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	switch args[0] {
	case "check":
		if _, err := config.Load(fs, args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return usage
		}
		_, err := fmt.Fprintln(w, i18n.T("it", "config.check"))
		return err
	case "print":
		if err := config.Print(w, fs, args[1:]); err != nil {
			return err
		}
		if fs.NArg() != 0 {
			return usage
		}
		return nil
	default:
		return usage
	}
}
