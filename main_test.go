package main

import (
	"strings"
	"testing"
)

func TestRunCLIHelp(t *testing.T) {
	t.Chdir(t.TempDir()) // Help should work without a .env file.
	for _, command := range []string{"", "help", "-h", "--help"} {
		args := []string{"./plex_compare"}
		if command != "" {
			args = append(args, command)
		}
		var out strings.Builder
		if err := runCLI(args, &out); err != nil {
			t.Errorf("runCLI(%v) error = %v", args, err)
			continue
		}
		for _, want := range []string{
			"Usage: plex_compare", "dump", "compare <file1.csv> <file2.csv> <media-type>",
			"byteSum <file.csv> <media-type>", "server", "install", "help", "movie", "show", "song",
		} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("runCLI(%v) help is missing %q", args, want)
			}
		}
	}
}

func TestRunCLIInvalidCommand(t *testing.T) {
	for _, args := range [][]string{
		{"plex_compare", "unknown"},
		{"plex_compare", "compare"},
		{"plex_compare", "help", "extra"},
	} {
		var out strings.Builder
		if err := runCLI(args, &out); err == nil {
			t.Errorf("runCLI(%v) error = nil, want an error", args)
		}
		if out.Len() != 0 {
			t.Errorf("runCLI(%v) unexpected output = %q", args, out.String())
		}
	}
}
