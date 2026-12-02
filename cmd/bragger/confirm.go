package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// confirm asks a y/N question on stderr and reads one line from stdin.
// Only "y" or "yes" (any case) counts as yes; EOF counts as no.
func confirm(prompt string) bool {
	fmt.Fprintf(os.Stderr, "%s [y/N]: ", prompt)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer := strings.ToLower(strings.TrimSpace(line))
	return answer == "y" || answer == "yes"
}
