// Package inject puts a project's rule files into a Claude Code session verbatim.
//
// Claude Code cuts a hook string over 10,000 characters down to a short preview, so the files are split into numbered
// parts, one for each hook entry that the project registers.
package inject

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	limit = 9500 // characters in one part, header and end line included
	room  = limit - 400
)

// Manifest names what a project wants in its context.
type Manifest struct {
	// Parts is the number of hook entries the project registers.
	Parts int `yaml:"parts"`
	// Files are injected whole, in this order.
	Files []string `yaml:"files"`
	// Newest adds the most recently changed file of each pattern.
	Newest []Newest `yaml:"newest"`
}

// Newest picks one file out of a dated series.
type Newest struct {
	Glob string `yaml:"glob"`
	// Follow is a pattern for file names; each one the picked file mentions, in the same folder, is added too.
	Follow string `yaml:"follow"`
}

// Load reads a manifest.
func Load(path string) (Manifest, error) {
	m := Manifest{Parts: 8}
	data, err := os.ReadFile(path) //nolint:gosec // G304: the project's own manifest
	if err != nil {
		return m, fmt.Errorf("read manifest: %w", err)
	}
	if err := yaml.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("parse manifest %s: %w", path, err)
	}
	if m.Parts < 1 || len(m.Files)+len(m.Newest) == 0 {
		return m, fmt.Errorf("manifest %s names no file or no part", path)
	}
	return m, nil
}

// sources lists the files of a manifest; a pattern that matches nothing stays in the list, so that it reads as missing.
func (m Manifest) sources() []string {
	paths := slices.Clone(m.Files)
	for _, n := range m.Newest {
		picked := newest(n.Glob)
		if picked == "" {
			paths = append(paths, n.Glob)
			continue
		}
		paths = append(paths, picked)
		if n.Follow == "" {
			continue
		}
		pattern, err := regexp.Compile(n.Follow)
		if err != nil {
			paths = append(paths, "bad follow pattern "+n.Follow)
			continue
		}
		for _, name := range pattern.FindAllString(read(picked), -1) {
			named := filepath.ToSlash(filepath.Join(filepath.Dir(picked), name))
			if _, err := os.Stat(named); err == nil && !slices.Contains(paths, named) {
				paths = append(paths, named)
			}
		}
	}
	return paths
}

func newest(glob string) string {
	found, err := filepath.Glob(glob)
	if err != nil {
		return ""
	}
	best, at := "", time.Time{}
	for _, path := range found {
		if info, err := os.Stat(path); err == nil && info.ModTime().After(at) {
			best, at = filepath.ToSlash(path), info.ModTime()
		}
	}
	return best
}

func read(path string) string {
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file the manifest names
	if err != nil {
		return "MISSING, tell the user: " + err.Error() + "\n"
	}
	return strings.ReplaceAll(string(data), "\r\n", "\n")
}

// pieces cuts the text of the files into pieces of at most room characters, at line ends where a line fits.
func pieces(paths []string) []string {
	var out []string
	var current []rune
	for _, path := range paths {
		for _, line := range strings.SplitAfter("\n===== "+path+" =====\n"+read(path), "\n") {
			rest := []rune(line)
			for len(rest) > 0 {
				n := min(len(rest), room)
				if len(current)+n > room {
					out = append(out, string(current))
					current = nil
				}
				current = append(current, rest[:n]...)
				rest = rest[n:]
			}
		}
	}
	if len(current) > 0 {
		out = append(out, string(current))
	}
	return out
}

// Part is the text of part number, counted from 1; it is empty when there is no such part.
func (m Manifest) Part(number int) string {
	paths := m.sources()
	all := pieces(paths)
	shown := min(len(all), m.Parts)
	if number < 1 || number > shown {
		return ""
	}
	body := all[number-1]
	if number == m.Parts && len(all) > m.Parts {
		body = fmt.Sprintf("\nOVERFLOW: the rules need %d parts and %d are registered. Before any other action read:\n%s\n",
			len(all), m.Parts, strings.Join(paths, "\n"))
		if r := []rune(body); len(r) > room {
			body = string(r[:room])
		}
	}
	return fmt.Sprintf("Starfix rules, part %d of %d, verbatim from the files. A compaction summary is a paraphrase; "+
		"these are the source.\n%s\n=== end of Starfix part %d of %d ===", number, shown, body, number, shown)
}

// Output is the SessionStart hook reply that adds text to the context, or nothing for empty text.
func Output(text string) string {
	if text == "" {
		return ""
	}
	out, err := json.Marshal(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": "SessionStart", "additionalContext": text}})
	if err != nil {
		return ""
	}
	return string(out)
}

// Hook is the reply for one hook entry. A manifest that cannot be read is said in the first part, never passed over.
func Hook(manifest string, number int) string {
	m, err := Load(manifest)
	if err != nil {
		if number == 1 {
			return Output("Starfix injected NOTHING, tell the user before any other action: " + err.Error())
		}
		return ""
	}
	return Output(m.Part(number))
}
