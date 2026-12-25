package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Term is one word of a text, ready to match.
type Term struct {
	Text string
	// Dense reports a term of a script that is written without spaces, or of
	// Korean. Such a term is one or two characters long, and still a word, so
	// a minimum word length does not apply to it.
	Dense bool
}

// Terms splits s into words of any script. keep reports extra characters that
// belong to a word, such as '_'; nil keeps letters, digits and marks only.
//
// Words are compared without case, width and accents: "CAFÉ", "café" and
// "cafe" are one term, and so are the composed and the decomposed form of a
// character. A mark of a script where it makes another letter, such as a vowel
// sign of Hindi or the dots of が, stays.
//
// Chinese, Japanese, Thai, Lao, Khmer and Burmese put no space between words,
// and Korean joins particles to them. Their text becomes pairs of characters,
// so 返品 is found in 返品は無料です without a dictionary.
func Terms(s string, keep func(rune) bool) []Term {
	var out []Term
	start, ascii := -1, true
	flush := func(end int) {
		if start < 0 {
			return
		}
		word := s[start:end]
		if ascii {
			out = append(out, Term{Text: strings.ToLower(word)})
		} else {
			out = appendTerms(out, Fold(word))
		}
		start, ascii = -1, true
	}
	for i, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) &&
			(keep == nil || !keep(r)) {
			flush(i)
			continue
		}
		if start < 0 {
			start = i
		}
		ascii = ascii && r < utf8.RuneSelf
	}
	flush(len(s))
	return out
}

// Fold is s in the form in which words are compared: lower case, normal width,
// and without the accents of Latin, Greek, Cyrillic, Arabic and Hebrew.
func Fold(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	drop := false // the last letter is of a script whose marks do not count
	for _, r := range norm.NFKD.String(strings.ToLower(s)) {
		if unicode.IsMark(r) {
			if !drop {
				b.WriteRune(r)
			}
			continue
		}
		drop = unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic, unicode.Arabic, unicode.Hebrew)
		if plain := plainLetter(r); plain != "" {
			b.WriteString(plain)
			continue
		}
		b.WriteRune(unicode.ToLower(r)) // NFKD can bring capitals back
	}
	return norm.NFC.String(b.String())
}

// plainLetter is how people without the letter r on their keyboard write it,
// or "" when r is written as it is. These letters have no accent to remove.
func plainLetter(r rune) string {
	switch r {
	case 'ß':
		return "ss"
	case 'æ':
		return "ae"
	case 'œ':
		return "oe"
	case 'ø':
		return "o"
	case 'ł':
		return "l"
	case 'đ', 'ð':
		return "d"
	case 'þ':
		return "th"
	case 'ı':
		return "i"
	case 'ς':
		return "σ"
	}
	return ""
}

// script groups the characters that Terms cuts in one way.
type script int

const (
	spaced script = iota // words have spaces between them
	han
	hiragana
	katakana
	hangul
	dense // Thai, Lao, Khmer and Burmese
)

func scriptOf(r rune) script {
	switch {
	case r < utf8.RuneSelf:
		return spaced
	case unicode.Is(unicode.Han, r):
		return han
	case unicode.Is(unicode.Hiragana, r):
		return hiragana
	case unicode.Is(unicode.Katakana, r), r == 'ー':
		return katakana
	case unicode.Is(unicode.Hangul, r):
		return hangul
	case unicode.In(r, unicode.Thai, unicode.Lao, unicode.Khmer, unicode.Myanmar):
		return dense
	}
	return spaced
}

// appendTerms adds the terms of a folded word: one for each run of a script
// with spaces, and pairs of characters for the others.
func appendTerms(out []Term, word string) []Term {
	runes := []rune(word)
	before := spaced
	for i := 0; i < len(runes); {
		kind := scriptOf(runes[i])
		end := i + 1
		for end < len(runes) && (unicode.IsMark(runes[end]) || scriptOf(runes[end]) == kind) {
			end++
		}
		run := runes[i:end]
		if kind == spaced {
			out = append(out, Term{Text: string(run)})
		} else {
			out = appendPairs(out, run, kind, before)
		}
		before, i = kind, end
	}
	return out
}

// appendPairs adds each pair of characters that stand together in run, or the
// character when there is only one. A character includes its marks.
func appendPairs(out []Term, run []rune, kind, before script) []Term {
	var chars []string
	for _, r := range run {
		if n := len(chars); n > 0 && unicode.IsMark(r) {
			chars[n-1] += string(r)
			continue
		}
		chars = append(chars, string(r))
	}
	if kind == hiragana {
		// 返品は: the は after a word joins the sentence and is not part of the
		// next word. One hiragana character alone is never a word to look for.
		if (before == han || before == katakana) && strings.Contains("はがをにでとものへや", chars[0]) {
			chars = chars[1:]
		}
		if len(chars) < pair {
			return out
		}
	}
	if len(chars) == 1 {
		return append(out, Term{Text: chars[0], Dense: true})
	}
	for i := 0; i+pair <= len(chars); i++ {
		out = append(out, Term{Text: chars[i] + chars[i+1], Dense: true})
	}
	return out
}

// pair is how many characters of a script without spaces make one term.
const pair = 2
