package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/ewurch/bragger/templates"
)

// cmdInit writes AGENTS.md into the current directory, never overwriting one.
func cmdInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	fs.Parse(args)
	noStrayArgs(fs)

	f, err := os.OpenFile("AGENTS.md", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if os.IsExist(err) {
		fmt.Println("AGENTS.md already exists; left it unchanged.")
		return
	}
	if err == nil {
		_, err = f.Write(templates.AgentsMD)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
	}
	if err != nil {
		log.Fatalf("Error writing AGENTS.md: %v", err)
	}
	fmt.Println("Created AGENTS.md.")
}
