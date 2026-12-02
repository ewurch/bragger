package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"strings"
)

// parseOptionalPositional parses args into fs, accepting one positional
// argument either before or after the flags, and exits on any other. It
// returns "" when there is none.
func parseOptionalPositional(fs *flag.FlagSet, args []string) string {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		fs.Parse(args[1:])
		noStrayArgs(fs)
		return args[0]
	}
	fs.Parse(args)
	if fs.NArg() == 0 {
		return ""
	}
	return parseOptionalPositional(fs, fs.Args())
}

// idArg splits the id that leads the arguments of update and remove. Without
// one it parses args with fs, so -h prints the flags and exits 0, then exits
// with usage.
func idArg(fs *flag.FlagSet, usage string, args []string) (string, []string) {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		return args[0], args[1:]
	}
	fs.Parse(args)
	log.Fatal(usage)
	return "", nil
}

// noStrayArgs exits when parsing stopped at a positional argument, which
// would silently drop every flag after it (an unquoted value with spaces).
func noStrayArgs(fs *flag.FlagSet) {
	if fs.NArg() > 0 {
		log.Fatalf("Error: unexpected argument %q (quote values that contain spaces)", fs.Arg(0))
	}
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
