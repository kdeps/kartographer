package search

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/kdeps/kartographer/text"
)

// TokenizerOptions are the word rules of a tokenizer. The caller owns them.
type TokenizerOptions struct {
	MinWordLength int      // words with fewer letters are dropped
	Stopwords     []string // words dropped; case and accents do not matter
	StemSuffixes  []string // tried in order; the first that fits is removed
	StemKeep      int      // a suffix is removed only when more than this many characters remain
}

// Token is a term with its position among the kept terms.
type Token struct {
	Text     string
	Position int
}

// Tokenizer splits text into lowercase, stemmed terms without stopwords.
type Tokenizer struct {
	o         TokenizerOptions
	stopWords map[string]bool
}

// NewTokenizer returns a tokenizer that follows o.
func NewTokenizer(o TokenizerOptions) *Tokenizer {
	stop := make(map[string]bool, len(o.Stopwords))
	for _, w := range o.Stopwords {
		stop[text.Fold(w)] = true
	}
	return &Tokenizer{o: o, stopWords: stop}
}

// Tokenize splits text into tokens with positions. text.Terms says how each
// script is split; an underscore is part of a word.
func (t *Tokenizer) Tokenize(s string) []Token {
	var tokens []Token
	position := 0
	for _, term := range text.Terms(s, func(r rune) bool { return r == '_' }) {
		if !term.Dense && utf8.RuneCountInString(term.Text) < t.o.MinWordLength {
			continue
		}
		word := t.stem(term.Text)
		if !t.stopWords[word] && !t.stopWords[term.Text] {
			tokens = append(tokens, Token{Text: word, Position: position})
			position++
		}
	}
	return tokens
}

// Rules identifies how t splits text. An index holds the terms of one set of
// rules; with other rules its files must be read again.
func (t *Tokenizer) Rules() string {
	return fmt.Sprintf("%d %d %d %q %q", termsVersion, t.o.MinWordLength, t.o.StemKeep, t.o.StemSuffixes, t.o.Stopwords)
}

// termsVersion changes when the same options split text in another way.
const termsVersion = 2

// TokenizeToStrings returns the token texts without positions.
func (t *Tokenizer) TokenizeToStrings(text string) []string {
	tokens := t.Tokenize(text)
	out := make([]string, len(tokens))
	for i, tok := range tokens {
		out[i] = tok.Text
	}
	return out
}

// stem removes the first suffix that leaves more than StemKeep characters.
// "es" is an ending only after a hiss (boxes, matches), so notes and note stay
// one word; and a double s (process) is not a plural.
func (t *Tokenizer) stem(word string) string {
	for _, suffix := range t.o.StemSuffixes {
		rest, found := strings.CutSuffix(word, suffix)
		if !found || len(rest) <= t.o.StemKeep ||
			suffix == "es" && !hisses(rest) || suffix == "s" && strings.HasSuffix(rest, "s") {
			continue
		}
		return rest
	}
	return word
}

func hisses(word string) bool {
	for _, end := range []string{"s", "x", "z", "ch", "sh"} {
		if strings.HasSuffix(word, end) {
			return true
		}
	}
	return false
}
