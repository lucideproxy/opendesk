package main

import (
	"errors"
	"flag"
	"io"
	"io/fs"
	"log"
	"os"
)

const usage = `usage:
  opendesk-release keygen -out FILE
  opendesk-release sign -key FILE -version 1.2.3 -dir DIRECTORY
  opendesk-release verify -public FILE -dir DIRECTORY`

var errUsage = errors.New(usage)

func main() { os.Exit(start(os.Args[1:], os.Stdout, log.New(os.Stderr, "", 0))) }

func start(arguments []string, output io.Writer, notes *log.Logger) int {
	err := run(arguments, output, notes)
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		notes.Println(usage)
		return 2
	default:
		notes.Println("opendesk-release:", err)
		return 1
	}
}

func run(arguments []string, output io.Writer, notes *log.Logger) error {
	if len(arguments) == 0 {
		return errUsage
	}
	flags := flag.NewFlagSet(arguments[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	switch arguments[0] {
	case "keygen":
		path := flags.String("out", "", "")
		if err := parse(flags, arguments[1:], path); err != nil {
			return err
		}
		return generate(*path, output)
	case "verify":
		public := flags.String("public", "", "")
		directory := flags.String("dir", "", "")
		if err := parse(flags, arguments[1:], public, directory); err != nil {
			return err
		}
		return verify(*public, *directory, notes)
	case "sign":
		key := flags.String("key", "", "")
		version := flags.String("version", "", "")
		directory := flags.String("dir", "", "")
		if err := parse(flags, arguments[1:], key, version, directory); err != nil {
			return err
		}
		return sign(*key, *version, *directory, output, notes)
	default:
		return errUsage
	}
}

func parse(flags *flag.FlagSet, arguments []string, required ...*string) error {
	if flags.Parse(arguments) != nil || flags.NArg() > 0 {
		return errUsage
	}
	for _, value := range required {
		if *value == "" {
			return errUsage
		}
	}
	return nil
}

func withoutPath(err error) error {
	var failure *fs.PathError
	if errors.As(err, &failure) {
		return failure.Err
	}
	return err
}
