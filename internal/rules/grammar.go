package rules

import (
	"slices"
	"strings"
)

// A grammar says where comments and strings are in a language, so comments
// can be told apart from code (Plan.md 7.3). It is a small line-oriented
// lexer, not a parser: enough to find comments correctly around strings,
// including multi-line strings and block comments.
type grammar struct {
	line   []string    // line-comment starts, e.g. "//", "#"
	block  [][2]string // block comments, e.g. {"/*", "*/"}
	quotes []quote     // strings, longest delimiters first
}

// starts returns the first bytes of every delimiter: a line without any of
// them, outside a comment or string, has nothing to strip.
func (g grammar) starts() string {
	var b strings.Builder
	for _, l := range g.line {
		b.WriteByte(l[0])
	}
	for _, bl := range g.block {
		b.WriteByte(bl[0][0])
	}
	for _, q := range g.quotes {
		b.WriteByte(q.delim[0])
	}
	return b.String()
}

type quote struct {
	delim     string
	escapes   bool // backslash escapes the next character
	multiline bool
}

// Grammars are the known grammar names, in the order a UI lists them.
var Grammars = []string{"", "c", "go", "python", "hash", "sql", "css", "xml", "json"}

// GrammarLabels describe each grammar for people.
var GrammarLabels = map[string]string{
	"":       "None (plain text)",
	"c":      "C-like: // and /* */ comments (C, C++, Java, C#, JavaScript, TypeScript, Rust, Swift, Kotlin)",
	"go":     "Go",
	"python": "Python",
	"hash":   "# comments (shell, YAML, TOML, Ruby, Perl, R, Makefile)",
	"sql":    "SQL: -- and /* */ comments",
	"css":    "CSS: /* */ comments",
	"xml":    "XML/HTML: <!-- --> comments",
	"json":   "JSON (strings, no comments)",
}

var grammars = map[string]grammar{
	"c": {
		line:   []string{"//"},
		block:  [][2]string{{"/*", "*/"}},
		quotes: []quote{{"`", true, true}, {`"`, true, false}, {"'", true, false}},
	},
	"go": {
		line:   []string{"//"},
		block:  [][2]string{{"/*", "*/"}},
		quotes: []quote{{"`", false, true}, {`"`, true, false}, {"'", true, false}},
	},
	"python": {
		line:   []string{"#"},
		quotes: []quote{{`"""`, true, true}, {"'''", true, true}, {`"`, true, false}, {"'", true, false}},
	},
	"hash": {
		line:   []string{"#"},
		quotes: []quote{{`"`, true, false}, {"'", false, false}},
	},
	"sql": {
		line:   []string{"--"},
		block:  [][2]string{{"/*", "*/"}},
		quotes: []quote{{"'", false, false}, {`"`, false, false}},
	},
	"css": {
		block:  [][2]string{{"/*", "*/"}},
		quotes: []quote{{`"`, true, false}, {"'", true, false}},
	},
	"xml": {
		block: [][2]string{{"<!--", "-->"}},
	},
	"json": {
		quotes: []quote{{`"`, true, false}},
	},
}

// ValidGrammar reports whether name is a known grammar ("" is plain text).
func ValidGrammar(name string) bool {
	_, ok := grammars[name]
	return ok || name == ""
}

// lexState carries an open block comment or multi-line string from one
// line to the next.
type lexState struct {
	blockEnd string // inside a block comment ending with this
	q        *quote // inside a multi-line string
}

// StripComments returns each line with its comments removed (strings and
// code kept, so "a // x" becomes "a "), and which lines held a comment.
// Plain text (grammar "") and unknown grammars are returned unchanged.
func StripComments(lines []string, name string) (code []string, hadComment []bool) {
	g, ok := grammars[name]
	if !ok || (len(g.line) == 0 && len(g.block) == 0) {
		return lines, nil
	}
	code = make([]string, len(lines))
	hadComment = make([]bool, len(lines))
	var st lexState
	starts := g.starts()
	for i, line := range lines {
		if st.blockEnd == "" && st.q == nil && !strings.ContainsAny(line, starts) {
			code[i] = line // the common case: plain code
			continue
		}
		code[i], hadComment[i] = g.strip(line, &st)
		if hadComment[i] {
			code[i] = trimComment(code[i])
		}
	}
	return code, hadComment
}

// strip removes the comments from one line, continuing from st.
func (g grammar) strip(line string, st *lexState) (string, bool) {
	var b strings.Builder
	comment := false
	i := 0
	for i < len(line) {
		switch {
		case st.blockEnd != "":
			comment = true
			end := strings.Index(line[i:], st.blockEnd)
			if end < 0 {
				return b.String(), comment
			}
			i += end + len(st.blockEnd)
			st.blockEnd = ""
			// A comment between two words still separates them ("a/**/b"
			// is "a b"), and doesn't leave a double space ("a /**/ b").
			if b.Len() > 0 && i < len(line) {
				last := b.String()[b.Len()-1]
				switch {
				case isSpaceByte(last):
					for i < len(line) && isSpaceByte(line[i]) {
						i++
					}
				case isWordByte(last) && isWordByte(line[i]):
					b.WriteByte(' ')
				}
			}
		case st.q != nil:
			j := g.endOfString(line, i, *st.q)
			if j < 0 {
				b.WriteString(line[i:])
				return b.String(), comment
			}
			b.WriteString(line[i:j])
			i = j
			st.q = nil
		default:
			if g.startsLine(line[i:]) {
				return b.String(), true
			}
			if end, ok := g.startsBlock(line[i:]); ok {
				st.blockEnd = end
				i += len(g.blockStart(line[i:]))
				comment = true
				continue
			}
			if q := g.startsQuote(line[i:]); q != nil {
				b.WriteString(q.delim)
				i += len(q.delim)
				j := g.endOfString(line, i, *q)
				if j < 0 {
					b.WriteString(line[i:])
					if q.multiline {
						st.q = q
					}
					return b.String(), comment
				}
				b.WriteString(line[i:j])
				i = j
				continue
			}
			b.WriteByte(line[i])
			i++
		}
	}
	return b.String(), comment
}

func isSpaceByte(c byte) bool { return c == ' ' || c == '\t' }

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// trimComment removes the space a comment leaves at the end of a line, so
// "x := 1 // note" equals "x := 1".
func trimComment(code string) string { return strings.TrimRight(code, " \t") }

func (g grammar) startsLine(s string) bool {
	return slices.ContainsFunc(g.line, func(p string) bool { return strings.HasPrefix(s, p) })
}

func (g grammar) startsBlock(s string) (end string, ok bool) {
	for _, bl := range g.block {
		if strings.HasPrefix(s, bl[0]) {
			return bl[1], true
		}
	}
	return "", false
}

func (g grammar) blockStart(s string) string {
	for _, bl := range g.block {
		if strings.HasPrefix(s, bl[0]) {
			return bl[0]
		}
	}
	return ""
}

func (g grammar) startsQuote(s string) *quote {
	for i := range g.quotes {
		if strings.HasPrefix(s, g.quotes[i].delim) {
			return &g.quotes[i]
		}
	}
	return nil
}

// endOfString returns the index just past the closing delimiter of a string
// that started before i, or -1 if it doesn't close on this line.
func (g grammar) endOfString(line string, i int, q quote) int {
	for i < len(line) {
		if q.escapes && line[i] == '\\' {
			i += 2
			continue
		}
		if strings.HasPrefix(line[i:], q.delim) {
			return i + len(q.delim)
		}
		i++
	}
	return -1
}
