package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"strings"
)

// parseOptionalPositional parses args into fs, accepting one positional
// argument either before or after the flags. It returns "" when there is none.
func parseOptionalPositional(fs *flag.FlagSet, args []string) (string, error) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		if err := fs.Parse(args[1:]); err != nil {
			return "", err
		}
		return args[0], nil
	}
	if err := fs.Parse(args); err != nil {
		return "", err
	}
	return fs.Arg(0), nil
}

// parseIDArgs parses args into fs and returns the id, which may come before
// or after the flags. It returns an error when there is no id.
func parseIDArgs(fs *flag.FlagSet, args []string) (string, error) {
	id, err := parseOptionalPositional(fs, args)
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", errors.New("missing id")
	}
	return id, nil
}

// printJSON writes v to stdout as indented JSON followed by a newline.
func printJSON(v any) error {
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(out))
	return nil
}
