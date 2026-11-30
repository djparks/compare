// Package textio loads text files for comparison and saves them back.
//
// Loading detects the encoding (BOM, UTF-8, UTF-16 with or without BOM, or a
// legacy fallback such as Windows-1252), records each line's ending, and
// flags binary files. File.Encode reverses this exactly, so loading and
// saving an unedited file reproduces it byte for byte.
package textio

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/unicode"
)

// sniffLen is how many leading bytes are inspected for binary and UTF-16
// detection.
const sniffLen = 8000

// Encoding identifies a text encoding.
type Encoding uint8

const (
	UTF8 Encoding = iota
	UTF16LE
	UTF16BE
	Windows1252
	Latin1 // ISO-8859-1
)

var encodingNames = [...]string{"UTF-8", "UTF-16LE", "UTF-16BE", "Windows-1252", "ISO-8859-1"}

func (e Encoding) String() string {
	if int(e) < len(encodingNames) {
		return encodingNames[e]
	}
	return fmt.Sprintf("Encoding(%d)", e)
}

// ParseEncoding returns the encoding with the given name (as printed by
// String, case-sensitive).
func ParseEncoding(name string) (Encoding, error) {
	for i, n := range encodingNames {
		if n == name {
			return Encoding(i), nil
		}
	}
	return 0, fmt.Errorf("textio: unknown encoding %q", name)
}

// codec returns the x/text implementation; nil for UTF-8.
func (e Encoding) codec() encoding.Encoding {
	switch e {
	case UTF16LE:
		return unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM)
	case UTF16BE:
		return unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM)
	case Windows1252:
		return windows1252
	case Latin1:
		return charmap.ISO8859_1
	}
	return nil
}

// CanBOM reports whether the encoding has a byte order mark.
func (e Encoding) CanBOM() bool { return e.bom() != nil }

func (e Encoding) bom() []byte {
	switch e {
	case UTF8:
		return []byte{0xEF, 0xBB, 0xBF}
	case UTF16LE:
		return []byte{0xFF, 0xFE}
	case UTF16BE:
		return []byte{0xFE, 0xFF}
	}
	return nil
}

// EOL is a line terminator.
type EOL uint8

const (
	EOLNone EOL = iota // the last line has no terminator
	LF
	CRLF
	CR
)

var eolNames = [...]string{"none", "LF", "CRLF", "CR"}

// String returns the terminator's name ("LF", "CRLF", "CR" or "none").
func (e EOL) String() string {
	if int(e) < len(eolNames) {
		return eolNames[e]
	}
	return fmt.Sprintf("EOL(%d)", e)
}

// Bytes returns the terminator itself.
func (e EOL) Bytes() string {
	switch e {
	case LF:
		return "\n"
	case CRLF:
		return "\r\n"
	case CR:
		return "\r"
	}
	return ""
}

// File is a loaded file.
type File struct {
	Path    string
	ModTime time.Time
	Data    []byte // raw bytes as read from disk

	// Binary is true when the content looks non-textual. The text fields
	// below are empty then.
	Binary bool

	Encoding Encoding
	BOM      bool

	// Lines holds the text without line terminators; EOLs[i] is the
	// terminator that followed Lines[i] (EOLNone only for a last line
	// without one).
	Lines []string
	EOLs  []EOL
}

// FinalNewline reports whether the last line ends with a terminator. It is
// true for an empty file.
func (f *File) FinalNewline() bool {
	return len(f.EOLs) == 0 || f.EOLs[len(f.EOLs)-1] != EOLNone
}

// LineEnding returns the most common terminator in the file (LF for a file
// without any) and whether more than one kind is used.
func (f *File) LineEnding() (eol EOL, mixed bool) {
	var counts [4]int
	for _, e := range f.EOLs {
		counts[e]++
	}
	eol, kinds := LF, 0
	for _, e := range []EOL{LF, CRLF, CR} {
		if counts[e] > 0 {
			kinds++
			if counts[e] > counts[eol] {
				eol = e
			}
		}
	}
	return eol, kinds > 1
}

// Options control loading.
type Options struct {
	// Fallback is used when a file has no BOM, isn't valid UTF-8 and doesn't
	// look like UTF-16. The zero value is UTF8, which means Windows-1252.
	Fallback Encoding

	// Force, when set, skips detection and decodes with Encoding (a BOM
	// for that encoding is still recognized and stripped). Binary
	// detection is skipped too: the caller asked for text. This is
	// "reopen with encoding" for a file that was detected wrongly.
	Force    bool
	Encoding Encoding
}

// Load reads and decodes the file at path with default options.
func Load(path string) (*File, error) {
	return LoadWith(path, Options{})
}

// LoadWith reads and decodes the file at path.
func LoadWith(path string, opts Options) (*File, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Decode(data, opts)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	f.Path, f.ModTime = path, info.ModTime()
	return f, nil
}

// Decode detects the encoding of data and splits it into lines.
func Decode(data []byte, opts Options) (*File, error) {
	f := &File{Data: data}
	enc, bomLen, ok := detect(data, opts.Fallback)
	if opts.Force {
		enc, bomLen, ok = opts.Encoding, 0, true
		if bom := enc.bom(); bom != nil && bytes.HasPrefix(data, bom) {
			bomLen = len(bom)
		}
	}
	if !ok {
		f.Binary = true
		return f, nil
	}
	f.Encoding, f.BOM = enc, bomLen > 0

	body := data[bomLen:]
	var text string
	if c := enc.codec(); c != nil {
		b, err := c.NewDecoder().Bytes(body)
		if err != nil {
			return nil, fmt.Errorf("decoding %s: %w", enc, err)
		}
		text = string(b)
	} else {
		text = string(body)
		if opts.Force && !utf8.ValidString(text) {
			// Show and save what was decoded, not bytes the frontend
			// (JSON) would replace behind our back.
			text = strings.ToValidUTF8(text, "\uFFFD")
		}
	}
	f.Lines, f.EOLs = SplitLines(text)
	return f, nil
}

// detect returns the encoding and BOM length, or ok=false for binary data.
func detect(data []byte, fallback Encoding) (enc Encoding, bomLen int, ok bool) {
	for _, e := range []Encoding{UTF8, UTF16LE, UTF16BE} {
		if bom := e.bom(); bytes.HasPrefix(data, bom) {
			return e, len(bom), true
		}
	}
	sniff := data[:min(len(data), sniffLen)]
	if e, ok := sniffUTF16(sniff); ok {
		return e, 0, true
	}
	if IsBinary(sniff) {
		return 0, 0, false
	}
	if utf8.Valid(data) {
		return UTF8, 0, true
	}
	if fallback == UTF8 {
		fallback = Windows1252
	}
	return fallback, 0, true
}

// sniffUTF16 recognizes BOM-less UTF-16 by its zero bytes: text that is
// mostly ASCII has a zero in every other byte, on the odd side for little
// endian and the even side for big endian.
//
// To avoid mistaking binary data (say, an array of small integers) for text,
// it needs a reasonable sample, and the bytes paired with the zeros must be
// mostly printable ASCII or whitespace.
func sniffUTF16(b []byte) (Encoding, bool) {
	const minLen = 16
	if len(b) < minLen {
		return 0, false
	}
	pairs := len(b) / 2
	var zeroEven, zeroOdd, printEven, printOdd int
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 {
			zeroEven++
			if textByte(b[i+1]) {
				printOdd++
			}
		}
		if b[i+1] == 0 {
			zeroOdd++
			if textByte(b[i]) {
				printEven++
			}
		}
	}
	switch {
	case zeroOdd*10 >= pairs*4 && zeroEven*20 < pairs && printEven*10 >= zeroOdd*9:
		return UTF16LE, true
	case zeroEven*10 >= pairs*4 && zeroOdd*20 < pairs && printOdd*10 >= zeroEven*9:
		return UTF16BE, true
	}
	return 0, false
}

func textByte(c byte) bool {
	return (c >= 0x20 && c < 0x7f) || c == '\t' || c == '\n' || c == '\r'
}

// IsBinary reports whether data looks non-textual: it contains a NUL byte
// (the git and GNU diff heuristic) or more than 10% control characters
// other than whitespace and escape.
func IsBinary(data []byte) bool {
	data = data[:min(len(data), sniffLen)]
	if bytes.IndexByte(data, 0) >= 0 {
		return true
	}
	control := 0
	for _, c := range data {
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' && c != '\f' && c != '\v' && c != 0x1b {
			control++
		}
	}
	return control*10 > len(data)
}

// SplitLines splits s into lines at "\r\n", "\n" or "\r", returning each
// line's terminator. An empty string has no lines.
func SplitLines(s string) (lines []string, eols []EOL) {
	start := 0
	for i := 0; i < len(s); i++ {
		var eol EOL
		switch s[i] {
		case '\n':
			eol = LF
		case '\r':
			eol = CR
			if i+1 < len(s) && s[i+1] == '\n' {
				eol = CRLF
			}
		default:
			continue
		}
		lines = append(lines, s[start:i])
		eols = append(eols, eol)
		if eol == CRLF {
			i++
		}
		start = i + 1
	}
	if start < len(s) {
		lines = append(lines, s[start:])
		eols = append(eols, EOLNone)
	}
	return lines, eols
}

// JoinLines is the inverse of SplitLines.
func JoinLines(lines []string, eols []EOL) string {
	var b bytes.Buffer
	for i, l := range lines {
		b.WriteString(l)
		b.WriteString(eols[i].Bytes())
	}
	return b.String()
}

// Encode returns the file's lines in its encoding, with its BOM and line
// endings. For an unedited file it equals Data.
func (f *File) Encode() ([]byte, error) {
	if f.Binary {
		return f.Data, nil
	}
	text := JoinLines(f.Lines, f.EOLs)
	var out []byte
	if f.BOM {
		out = append(out, f.Encoding.bom()...)
	}
	if c := f.Encoding.codec(); c != nil {
		b, err := c.NewEncoder().Bytes([]byte(text))
		if err != nil {
			return nil, fmt.Errorf("textio: encoding as %s: %w", f.Encoding, err)
		}
		return append(out, b...), nil
	}
	return append(out, text...), nil
}
