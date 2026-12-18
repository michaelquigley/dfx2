package gotext

import (
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/segmenter"
)

// Graphemes returns the end of each user-perceived character in s, as byte
// offsets: the places a caret can stop after the start.
func Graphemes(s string) []int {
	if s == "" {
		return nil
	}
	var seg segmenter.Segmenter
	runes := []rune(s)
	seg.Init(runes)
	ends := make([]int, 0, len(runes))
	at := 0
	for it := seg.GraphemeIterator(); it.Next(); {
		for range it.Grapheme().Text {
			_, n := utf8.DecodeRuneInString(s[at:])
			at += n
		}
		ends = append(ends, at)
	}
	return ends
}

// Segment is a stretch of text that double-clicking selects and movement by word
// crosses: a word, a run of other visible characters, or a run of spaces.
type Segment struct {
	Start, End int // byte offsets
	Space      bool
}

// Segments splits s into consecutive segments. Words follow Unicode's word
// boundaries.
func Segments(s string) []Segment {
	if s == "" {
		return nil
	}
	const other, letter, space = 0, 1, 2
	class := func(r rune) int {
		switch {
		case unicode.IsSpace(r):
			return space
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_':
			return letter
		}
		return other
	}
	var out []Segment
	// The iterator reports words only, and can pass over one that starts where
	// the last ended, as ideographs do, so the rest is split by class.
	rest := func(from, to int) {
		for at := from; at < to; {
			r, n := utf8.DecodeRuneInString(s[at:])
			kind, end := class(r), at+n
			for end < to {
				r, n := utf8.DecodeRuneInString(s[end:])
				if class(r) != kind && !unicode.IsMark(r) {
					break
				}
				end += n
			}
			out = append(out, Segment{Start: at, End: end, Space: kind == space})
			at = end
		}
	}
	var seg segmenter.Segmenter
	seg.Init([]rune(s))
	at, index := 0, 0 // the byte and the rune reached
	for it := seg.WordIterator(); it.Next(); {
		word := it.Word()
		start := at
		for ; index < word.Offset; index++ {
			_, n := utf8.DecodeRuneInString(s[start:])
			start += n
		}
		end := start
		for range word.Text {
			_, n := utf8.DecodeRuneInString(s[end:])
			end, index = end+n, index+1
		}
		rest(at, start)
		out = append(out, Segment{Start: start, End: end})
		at = end
	}
	rest(at, len(s))
	return out
}
