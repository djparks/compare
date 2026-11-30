// Package convert runs external converters: commands that turn a file into
// text before it is compared (Plan.md 7.8), such as pdftotext for PDFs.
//
// Commands come from the user's settings. They run directly, not through a
// shell, so a file name can't inject anything: the command line is split
// into words (with "double" and 'single' quotes), and the word {file}
// becomes the file's path.
package convert

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path"
	"strings"
	"time"
)

// Converter turns matching files into text.
type Converter struct {
	Name string `json:"name"`
	// Patterns are globs matched against the file name, ignoring case.
	Patterns []string `json:"patterns"`
	// Command is the command line; {file} stands for the file's path (it's
	// appended when missing). The command's standard output is the text.
	Command string `json:"command"`
}

// Timeout bounds one conversion.
const Timeout = 30 * time.Second

// MaxOutput bounds a conversion's output (64 MB).
const MaxOutput = 64 << 20

// Match returns the first converter whose patterns match the file name of
// p, or nil.
func Match(list []Converter, p string) *Converter {
	name := strings.ToLower(path.Base(strings.ReplaceAll(p, `\`, "/")))
	for i := range list {
		if strings.TrimSpace(list[i].Command) == "" {
			continue
		}
		for _, pat := range list[i].Patterns {
			if ok, _ := path.Match(strings.ToLower(strings.TrimSpace(pat)), name); ok {
				return &list[i]
			}
		}
	}
	return nil
}

// Split splits a command line into words. Quotes group words; a backslash
// escapes the next character outside single quotes.
func Split(s string) ([]string, error) {
	var words []string
	var cur strings.Builder
	inWord := false
	var quote rune
	escape := false
	for _, r := range s {
		switch {
		case escape:
			cur.WriteRune(r)
			escape = false
		case r == '\\' && quote != '\'':
			escape, inWord = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, errors.New("unclosed quote in the command")
	}
	if escape {
		cur.WriteRune('\\')
	}
	if inWord {
		words = append(words, cur.String())
	}
	if len(words) == 0 {
		return nil, errors.New("the command is empty")
	}
	return words, nil
}

// Args returns the command's program and arguments for a file.
func (c Converter) Args(file string) ([]string, error) {
	words, err := Split(c.Command)
	if err != nil {
		return nil, err
	}
	found := false
	for i, w := range words {
		if strings.Contains(w, "{file}") {
			words[i] = strings.ReplaceAll(w, "{file}", file)
			found = true
		}
	}
	if !found {
		words = append(words, file)
	}
	return words, nil
}

// Run converts a file and returns the command's output.
func (c Converter) Run(ctx context.Context, file string) ([]byte, error) {
	args, err := c.Args(file)
	if err != nil {
		return nil, fmt.Errorf("converter %s: %w", c.Name, err)
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	var out limited
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	err = cmd.Run()
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		return nil, fmt.Errorf("converter %s took longer than %s", c.Name, Timeout)
	case out.over:
		return nil, fmt.Errorf("converter %s wrote more than %d MB", c.Name, MaxOutput>>20)
	case err != nil:
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		if msg != "" {
			return nil, fmt.Errorf("converter %s failed: %v: %s", c.Name, err, msg)
		}
		return nil, fmt.Errorf("converter %s failed: %w", c.Name, err)
	}
	return out.buf.Bytes(), nil
}

// limited is a buffer that stops growing at MaxOutput.
type limited struct {
	buf  bytes.Buffer
	over bool
}

func (l *limited) Write(p []byte) (int, error) {
	if l.buf.Len()+len(p) > MaxOutput {
		l.over = true
		return 0, errors.New("output too large")
	}
	return l.buf.Write(p)
}
