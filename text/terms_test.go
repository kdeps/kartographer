package text

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func termTexts(s string) []string {
	var out []string
	for _, t := range Terms(s, nil) {
		out = append(out, t.Text)
	}
	return out
}

func TestTermsOfEveryScript(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		want     []string
	}{
		{"English", "The Quick-brown fox 42", []string{"the", "quick", "brown", "fox", "42"}},
		{"accents do not count", "Le CAFÉ d'Hélène", []string{"le", "cafe", "d", "helene"}},
		{"decomposed accents", "re\u0301sume\u0301", []string{"resume"}},
		{"letters without an accent", "Straße Łódź Ørsted", []string{"strasse", "lodz", "orsted"}},
		{"Russian", "Возврат её", []string{"возврат", "ее"}},
		{"Greek final sigma", "ΟΔΟΣ οδός", []string{"οδοσ", "οδοσ"}},
		{"Arabic vowel marks do not count", "مُحَمَّد", []string{"محمد"}},
		{"Hindi vowel signs stay", "नीति", []string{"नीति"}},
		{"Chinese", "退货政策", []string{"退货", "货政", "政策"}},
		{"one Chinese character", "猫", []string{"猫"}},
		{"Japanese without particles", "返品は無料", []string{"返品", "無料"}},
		{"Japanese kana", "ガイドがりんご", []string{"ガイ", "イド", "りん", "んご"}},
		{"half width kana", "ｶﾞｲﾄﾞ", []string{"ガイ", "イド"}},
		{"full width Latin", "ＡＢＣ", []string{"abc"}},
		{"Korean", "환불이 됩니다", []string{"환불", "불이", "됩니", "니다"}},
		{"Thai vowels stay on their letter", "คืนเงิน", []string{"คืน", "นเ", "เงิ", "งิน"}},
		{"Latin inside Japanese", "iPhoneの保証", []string{"iphone", "保証"}},
		{"nothing", " ,.!", nil},
	} {
		t.Run(tc.name, func(t *testing.T) { assert.Equal(t, tc.want, termTexts(tc.in)) })
	}
}

func TestTermsKeep(t *testing.T) {
	got := Terms("charge_card", func(r rune) bool { return r == '_' })
	assert.Equal(t, []Term{{Text: "charge_card"}}, got)
}

// A graph stores the words of a note and splits them again when it is read.
func TestTermsOfTermsAreTheSame(t *testing.T) {
	for _, s := range []string{"返品は購入後三十日以内に受け付けます", "Größe Łódź", "คืนเงิน", "환불이 됩니다", "नीति"} {
		for _, term := range termTexts(s) {
			assert.Equal(t, []string{term}, termTexts(term))
		}
	}
}

func TestWordsKeepAPairShorterThanTheMinimum(t *testing.T) {
	assert.Contains(t, Words("返品は無料です", opts), "返品")
	assert.NotContains(t, Words("да нет", opts), "да", "two letters are fewer than three")
	assert.Contains(t, Words("да нет", opts), "нет")
}

func TestSplitCamelOfAccentedNames(t *testing.T) {
	assert.Equal(t, "cléÉtat clé État", SplitCamel("cléÉtat"))
}
