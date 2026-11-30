package textio

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding/charmap"
)

func TestSplitLines(t *testing.T) {
	tests := []struct {
		in    string
		lines []string
		eols  []EOL
	}{
		{"", nil, nil},
		{"a", []string{"a"}, []EOL{EOLNone}},
		{"a\n", []string{"a"}, []EOL{LF}},
		{"a\r\nb\r\n", []string{"a", "b"}, []EOL{CRLF, CRLF}},
		{"a\rb\r", []string{"a", "b"}, []EOL{CR, CR}},
		{"a\n\n", []string{"a", ""}, []EOL{LF, LF}},
		{"\n", []string{""}, []EOL{LF}},
		{"a\r\nb\nc\rd", []string{"a", "b", "c", "d"}, []EOL{CRLF, LF, CR, EOLNone}},
		{"a\n\r\nb", []string{"a", "", "b"}, []EOL{LF, CRLF, EOLNone}},
		{"\r\r\n", []string{"", ""}, []EOL{CR, CRLF}},
	}
	for _, tt := range tests {
		lines, eols := SplitLines(tt.in)
		if !reflect.DeepEqual(lines, tt.lines) || !reflect.DeepEqual(eols, tt.eols) {
			t.Errorf("SplitLines(%q) = %q, %v; want %q, %v", tt.in, lines, eols, tt.lines, tt.eols)
		}
		if got := JoinLines(lines, eols); got != tt.in {
			t.Errorf("JoinLines(SplitLines(%q)) = %q", tt.in, got)
		}
	}
}

func utf16Bytes(s string, bigEndian, bom bool) []byte {
	var out []byte
	units := utf16.Encode([]rune(s))
	if bom {
		units = append([]uint16{0xFEFF}, units...)
	}
	for _, u := range units {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

func TestDecode(t *testing.T) {
	text := "héllo\r\nwörld €\r\n"
	tests := []struct {
		name  string
		data  []byte
		enc   Encoding
		bom   bool
		lines []string
	}{
		{"utf8", []byte(text), UTF8, false, []string{"héllo", "wörld €"}},
		{"utf8 bom", append([]byte{0xEF, 0xBB, 0xBF}, text...), UTF8, true, []string{"héllo", "wörld €"}},
		{"utf16le bom", utf16Bytes(text, false, true), UTF16LE, true, []string{"héllo", "wörld €"}},
		{"utf16be bom", utf16Bytes(text, true, true), UTF16BE, true, []string{"héllo", "wörld €"}},
		{"utf16le no bom", utf16Bytes("plain ascii text\nline two\n", false, false), UTF16LE, false, []string{"plain ascii text", "line two"}},
		{"utf16be no bom", utf16Bytes("plain ascii text\nline two\n", true, false), UTF16BE, false, []string{"plain ascii text", "line two"}},
		// "café €" in Windows-1252: é=0xE9, €=0x80. Not valid UTF-8.
		{"windows-1252 fallback", []byte("caf\xe9 \x80\n"), Windows1252, false, []string{"café €"}},
		{"empty", nil, UTF8, false, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := Decode(tt.data, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if f.Binary || f.Encoding != tt.enc || f.BOM != tt.bom || !reflect.DeepEqual(f.Lines, tt.lines) {
				t.Errorf("got binary=%v enc=%v bom=%v lines=%q", f.Binary, f.Encoding, f.BOM, f.Lines)
			}
			// Saving an unedited file must reproduce it exactly.
			out, err := f.Encode()
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(out, tt.data) {
				t.Errorf("Encode() = %q, want %q", out, tt.data)
			}
		})
	}
}

func TestFallbackOption(t *testing.T) {
	f, err := Decode([]byte("caf\xe9\n"), Options{Fallback: Latin1})
	if err != nil {
		t.Fatal(err)
	}
	if f.Encoding != Latin1 || f.Lines[0] != "café" {
		t.Errorf("got %v %q", f.Encoding, f.Lines)
	}
}

// Every byte value must survive a Windows-1252 and Latin-1 round trip, so
// saving never corrupts a legacy file.
func TestLegacyRoundTripAllBytes(t *testing.T) {
	var all []byte
	for b := 0x20; b < 0x100; b++ {
		all = append(all, byte(b))
	}
	all = append(all, '\n')
	for _, enc := range []Encoding{Windows1252, Latin1} {
		f, err := Decode(all, Options{Fallback: enc})
		if err != nil {
			t.Fatal(err)
		}
		out, err := f.Encode()
		if err != nil {
			t.Fatalf("%v: %v", enc, err)
		}
		if !bytes.Equal(out, all) {
			for i := range all {
				if i >= len(out) || out[i] != all[i] {
					t.Fatalf("%v: byte 0x%02X does not round-trip", enc, all[i])
				}
			}
		}
	}
}

// Our Windows-1252 table must agree with x/text's for every defined byte; it
// only differs for the 5 undefined ones.
func TestWindows1252MatchesCharmap(t *testing.T) {
	undefined := map[byte]bool{0x81: true, 0x8D: true, 0x8F: true, 0x90: true, 0x9D: true}
	for b := 0; b < 256; b++ {
		ours, err := windows1252.NewDecoder().Bytes([]byte{byte(b)})
		if err != nil {
			t.Fatal(err)
		}
		theirs, _ := charmap.Windows1252.NewDecoder().Bytes([]byte{byte(b)})
		if undefined[byte(b)] {
			if want := string(rune(b)); string(ours) != want {
				t.Errorf("byte 0x%02X: got %q, want C1 control %q", b, ours, want)
			}
			continue
		}
		if !bytes.Equal(ours, theirs) {
			t.Errorf("byte 0x%02X: got %q, x/text has %q", b, ours, theirs)
		}
	}
}

func TestEncodeUnrepresentable(t *testing.T) {
	f := &File{Encoding: Windows1252, Lines: []string{"日本"}, EOLs: []EOL{LF}}
	if _, err := f.Encode(); err == nil || !strings.Contains(err.Error(), "U+65E5") {
		t.Errorf("Encode() error = %v, want one naming U+65E5", err)
	}
}

func TestBinary(t *testing.T) {
	for name, data := range map[string][]byte{
		"nul":      []byte("ab\x00cd"),
		"controls": bytes.Repeat([]byte{0x01, 0x02, 'a'}, 100),
	} {
		f, err := Decode(data, Options{})
		if err != nil {
			t.Fatal(err)
		}
		if !f.Binary {
			t.Errorf("%s: not detected as binary", name)
		}
	}
	// A few escape sequences don't make a file binary.
	if IsBinary([]byte("\x1b[1mbold\x1b[0m text\n")) {
		t.Error("ANSI-colored text detected as binary")
	}
}

func TestLineEnding(t *testing.T) {
	tests := []struct {
		in    string
		eol   EOL
		mixed bool
		final bool
	}{
		{"", LF, false, true},
		{"a\nb\n", LF, false, true},
		{"a\r\nb\r\nc\n", CRLF, true, true},
		{"a\rb", CR, false, false},
	}
	for _, tt := range tests {
		f, _ := Decode([]byte(tt.in), Options{})
		eol, mixed := f.LineEnding()
		if eol != tt.eol || mixed != tt.mixed || f.FinalNewline() != tt.final {
			t.Errorf("%q: LineEnding() = %v, %v; FinalNewline() = %v", tt.in, eol, mixed, f.FinalNewline())
		}
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.txt")
	if err := os.WriteFile(p, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if f.Path != p || f.ModTime.IsZero() || len(f.Lines) != 2 {
		t.Errorf("Load: %+v", f)
	}
	if _, err := Load(filepath.Join(dir, "missing")); err == nil {
		t.Error("Load(missing) succeeded")
	}
}

func TestParseEncoding(t *testing.T) {
	for e := UTF8; e <= Latin1; e++ {
		if got, err := ParseEncoding(e.String()); err != nil || got != e {
			t.Errorf("ParseEncoding(%q) = %v, %v", e, got, err)
		}
	}
	if _, err := ParseEncoding("EBCDIC"); err == nil {
		t.Error("ParseEncoding(EBCDIC) succeeded")
	}
}

func TestForceEncoding(t *testing.T) {
	// "café" in Windows-1252 is valid Latin text but not UTF-8.
	data := []byte("caf\xe9\n")
	tests := []struct {
		enc  Encoding
		want string
	}{
		{Windows1252, "café"},
		{Latin1, "café"},
		{UTF8, "caf�"}, // invalid bytes become U+FFFD, so saving is honest
	}
	for _, tt := range tests {
		f, err := Decode(data, Options{Force: true, Encoding: tt.enc})
		if err != nil {
			t.Fatal(err)
		}
		if f.Encoding != tt.enc || f.Binary || len(f.Lines) != 1 || f.Lines[0] != tt.want {
			t.Errorf("force %v: %+v", tt.enc, f)
		}
	}
	// A matching BOM is stripped and remembered.
	f, err := Decode([]byte("\xff\xfeh\x00i\x00"), Options{Force: true, Encoding: UTF16LE})
	if err != nil || !f.BOM || f.Lines[0] != "hi" {
		t.Errorf("UTF-16LE with BOM: %+v, %v", f, err)
	}
	// Forcing text on binary-looking data decodes it anyway.
	f, err = Decode([]byte("a\x00b"), Options{Force: true, Encoding: UTF8})
	if err != nil || f.Binary || f.Lines[0] != "a\x00b" {
		t.Errorf("forced binary: %+v, %v", f, err)
	}
}
