package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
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

// printJSON writes v to stdout as indented JSON followed by a newline,
// and exits if v cannot be encoded.
func printJSON(v any) {
	out, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Fatalf("Error encoding JSON: %v", err)
	}
	fmt.Println(string(out))
}
