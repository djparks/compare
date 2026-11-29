package textio

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/transform"
)

// windows1252 is Windows-1252 with the five undefined bytes (0x81, 0x8D,
// 0x8F, 0x90, 0x9D) mapped to the C1 control characters of the same value,
// as the WHATWG Encoding Standard (and so every browser) does.
//
// x/text's charmap.Windows1252 decodes those bytes to U+FFFD, which can't be
// encoded again, so saving a file that contains them would corrupt it. With
// this mapping every byte round-trips.
var windows1252 encoding.Encoding = cp1252{}

// cp1252High maps bytes 0x80-0x9F. Bytes 0x00-0x7F and 0xA0-0xFF equal their
// code point (as in ISO-8859-1).
var cp1252High = [32]rune{
	0x20AC, 0x0081, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021, // 80-87
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0x008D, 0x017D, 0x008F, // 88-8F
	0x0090, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014, // 90-97
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0x009D, 0x017E, 0x0178, // 98-9F
}

var cp1252Reverse = func() map[rune]byte {
	m := make(map[rune]byte, len(cp1252High))
	for i, r := range cp1252High {
		m[r] = byte(0x80 + i)
	}
	return m
}()

type cp1252 struct{}

func (cp1252) NewDecoder() *encoding.Decoder {
	return &encoding.Decoder{Transformer: cp1252Decoder{}}
}

func (cp1252) NewEncoder() *encoding.Encoder {
	return &encoding.Encoder{Transformer: cp1252Encoder{}}
}

// errNotWindows1252 is returned when saving text that contains a character
// Windows-1252 can't represent.
var errNotWindows1252 = errors.New("character not representable in Windows-1252")

type cp1252Decoder struct{ transform.NopResetter }

func (cp1252Decoder) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	for nSrc < len(src) {
		c := src[nSrc]
		r := rune(c)
		if c >= 0x80 && c < 0xA0 {
			r = cp1252High[c-0x80]
		}
		if nDst+utf8.RuneLen(r) > len(dst) {
			return nDst, nSrc, transform.ErrShortDst
		}
		nDst += utf8.EncodeRune(dst[nDst:], r)
		nSrc++
	}
	return nDst, nSrc, nil
}

type cp1252Encoder struct{ transform.NopResetter }

func (cp1252Encoder) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	for nSrc < len(src) {
		if !atEOF && !utf8.FullRune(src[nSrc:]) {
			return nDst, nSrc, transform.ErrShortSrc // wait for the rest of the rune
		}
		r, size := utf8.DecodeRune(src[nSrc:])
		var b byte
		switch {
		case r == utf8.RuneError && size <= 1:
			return nDst, nSrc, encoding.ErrInvalidUTF8
		case r < 0x80 || (r >= 0xA0 && r <= 0xFF):
			b = byte(r)
		default:
			var ok bool
			if b, ok = cp1252Reverse[r]; !ok {
				return nDst, nSrc, fmt.Errorf("%w: %U", errNotWindows1252, r)
			}
		}
		if nDst >= len(dst) {
			return nDst, nSrc, transform.ErrShortDst
		}
		dst[nDst] = b
		nDst++
		nSrc += size
	}
	return nDst, nSrc, nil
}
