package main

import (
	"fmt"
	"log"
	"os"

	"github.com/ewurch/bragger/templates"
)

// cmdInit writes AGENTS.md into the current directory, never overwriting one.
func cmdInit() {
	if _, err := os.Stat("AGENTS.md"); err == nil {
		fmt.Println("AGENTS.md already exists; left it unchanged.")
		return
	}
	content, err := templates.Files.ReadFile("AGENTS.md")
	if err == nil {
		err = os.WriteFile("AGENTS.md", content, 0644)
	}
	if err != nil {
		log.Fatalf("Error writing AGENTS.md: %v", err)
	}
	fmt.Println("Created AGENTS.md.")
}
