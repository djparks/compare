package rules

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// FileType is a rule set for files whose names match its patterns (BC's
// "file formats"): how to find comments, whether comment changes matter,
// and optional overrides of the compare options, tab width and encoding.
type FileType struct {
	Name string `json:"name"`
	// Patterns are globs matched against the file name, ignoring case
	// ("*.go", "Makefile").
	Patterns []string `json:"patterns"`
	// Grammar is one of Grammars.
	Grammar string `json:"grammar"`
	// CommentsUnimportant makes differences inside comments (and lines
	// that are only comments) unimportant.
	CommentsUnimportant bool `json:"commentsUnimportant"`
	// TabWidth overrides the settings' tab width when not 0.
	TabWidth int `json:"tabWidth"`
	// Encoding overrides the fallback encoding when not "".
	Encoding string `json:"encoding"`
	// Compare, when not nil, replaces the default compare options.
	Compare *Options `json:"compare"`
}

// EverythingElse is the name of the rule set for files no type matches.
const EverythingElse = "Everything Else"

// BuiltinTypes is the default list of file types.
func BuiltinTypes() []FileType {
	return []FileType{
		{Name: "Go", Patterns: []string{"*.go"}, Grammar: "go", CommentsUnimportant: true},
		{Name: "JavaScript/TypeScript", Patterns: []string{"*.js", "*.mjs", "*.cjs", "*.jsx", "*.ts", "*.tsx", "*.svelte", "*.vue"}, Grammar: "c", CommentsUnimportant: true},
		{Name: "C/C++/Java/C#", Patterns: []string{"*.c", "*.h", "*.cc", "*.cpp", "*.hpp", "*.java", "*.cs", "*.kt", "*.swift", "*.rs"}, Grammar: "c", CommentsUnimportant: true},
		{Name: "Python", Patterns: []string{"*.py", "*.pyw", "*.pyi"}, Grammar: "python", CommentsUnimportant: true},
		{Name: "Shell/YAML/TOML", Patterns: []string{"*.sh", "*.bash", "*.zsh", "*.yaml", "*.yml", "*.toml", "*.rb", "*.pl", "*.r", "Makefile", "*.mk", "Dockerfile", ".gitignore"}, Grammar: "hash", CommentsUnimportant: true},
		{Name: "SQL", Patterns: []string{"*.sql"}, Grammar: "sql", CommentsUnimportant: true},
		{Name: "CSS", Patterns: []string{"*.css", "*.scss", "*.less"}, Grammar: "css", CommentsUnimportant: true},
		{Name: "XML/HTML", Patterns: []string{"*.xml", "*.html", "*.htm", "*.xhtml", "*.svg", "*.xsl", "*.xsd", "*.plist"}, Grammar: "xml", CommentsUnimportant: true},
		{Name: "JSON", Patterns: []string{"*.json", "*.jsonc", "*.geojson"}, Grammar: "json"},
		{Name: "CSV", Patterns: []string{"*.csv", "*.tsv"}, Grammar: ""},
	}
}

// MatchType returns the first type whose patterns match the file name of
// p, or nil.
func MatchType(types []FileType, p string) *FileType {
	name := strings.ToLower(path.Base(strings.ReplaceAll(p, `\`, "/")))
	for i := range types {
		for _, pat := range types[i].Patterns {
			if ok, _ := path.Match(strings.ToLower(pat), name); ok {
				return &types[i]
			}
		}
	}
	return nil
}

// FindType returns the type with the given name, or nil.
func FindType(types []FileType, name string) *FileType {
	for i := range types {
		if types[i].Name == name {
			return &types[i]
		}
	}
	return nil
}

// Replacement makes text matching Left on the left side equal to text
// matching Right on the right side (for example, a renamed identifier).
type Replacement struct {
	Left  string `json:"left"`
	Right string `json:"right"`
	// Regex treats Left and Right as regular expressions instead of plain
	// text.
	Regex bool `json:"regex"`
}

// RuleSet is everything that decides when two lines are equal.
type RuleSet struct {
	Options
	// Grammar and CommentsUnimportant come from the file type.
	Grammar             string
	CommentsUnimportant bool
	// Ignore are removed from lines before comparing (timestamps, IDs).
	Ignore []*regexp.Regexp
	// Replacements apply in order.
	Replacements []Replacement

	compiled [][2]*regexp.Regexp
}

// CompilePatterns compiles regular expressions, reporting the first bad
// one by number.
func CompilePatterns(list []string) ([]*regexp.Regexp, error) {
	var out []*regexp.Regexp
	for i, s := range list {
		if strings.TrimSpace(s) == "" {
			continue
		}
		re, err := regexp.Compile(s)
		if err != nil {
			return nil, fmt.Errorf("ignore pattern %d (%s): %w", i+1, s, err)
		}
		out = append(out, re)
	}
	return out, nil
}

// compile prepares the replacements; it reports a bad regular expression.
func (rs *RuleSet) compile() error {
	rs.compiled = rs.compiled[:0]
	for i, r := range rs.Replacements {
		var pair [2]*regexp.Regexp
		for k, s := range [2]string{r.Left, r.Right} {
			if s == "" {
				return fmt.Errorf("replacement %d: both sides need text", i+1)
			}
			if !r.Regex {
				s = regexp.QuoteMeta(s)
			}
			re, err := regexp.Compile(s)
			if err != nil {
				return fmt.Errorf("replacement %d: %w", i+1, err)
			}
			pair[k] = re
		}
		rs.compiled = append(rs.compiled, pair)
	}
	return nil
}

// ValidateReplacements checks replacements' regular expressions.
func ValidateReplacements(list []Replacement) error {
	rs := RuleSet{Replacements: list}
	return rs.compile()
}

// replaceToken stands in for a replaced match on both sides. NUL can't
// appear in decoded text lines, so it can't collide with real text.
func replaceToken(i int) string { return "\x00r" + strconv.Itoa(i) + "\x00" }
