package forms

import (
	"fmt"
	"testing"
)

func TestPlaceholderReplacer(t *testing.T) {
	tests := []struct {
		In       string
		Replacer func(string) string
		Expect   string
	}{
		{
			In:       "<MyKey>",
			Replacer: placeholderReplacer("<", ">", map[string]string{"mykey": "foobar"}),
			Expect:   "foobar",
		},
		{
			In:       "<mykey>",
			Replacer: placeholderReplacer("<", ">", map[string]string{"MyKey": "foobar"}),
			Expect:   "foobar",
		},
		{
			In:       "<   mykey   \t>",
			Replacer: placeholderReplacer("<", ">", map[string]string{"MyKey": "foobar"}),
			Expect:   "foobar",
		},
		{
			In:       "<var      MyKey>",
			Replacer: placeholderReplacer("<Var", ">", map[string]string{"mykey": "foobar"}),
			Expect:   "foobar",
		},
	}
	for i, tt := range tests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if got := tt.Replacer(tt.In); got != tt.Expect {
				t.Errorf("Expected %q, got %q", tt.Expect, got)
			}

		})
	}
}

// A value that holds a placeholder is put in as it is, never expanded
// again: posted form data can hold "<var other>", and expanding it again
// would multiply its size by the other value's.
func TestPlaceholderReplacerDoesNotExpandValues(t *testing.T) {
	replace := placeholderReplacer("<Var ", ">", map[string]string{
		"a": "<var b><var b>",
		"b": "<var c>",
		"c": "x",
	})
	// Every key order gives the same answer.
	for i := 0; i < 50; i++ {
		if got, want := replace("<var a>|<var b>|<var c>"), "<var b><var b>|<var c>|x"; got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}

// Tags and variables go in one pass too: a tag's value (a replied-to
// message's body) is not searched for variables, nor a variable's for tags.
func TestOnePassReplacerAcrossKinds(t *testing.T) {
	replace := onePassReplacer(
		placeholders{"<Var ", ">", map[string]string{"v": "<Tag>", "w": "plain"}},
		placeholders{"<", ">", map[string]string{"Tag": "<var w>"}},
	)
	if got, want := replace("<var v> <tag> <VAR   W> <unknown>"), "<Tag> <var w> plain <unknown>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Keys are matched by case folding, as the old per-key patterns did; a
// key that only folds to the posted name (long s for s) still matches.
func TestOnePassReplacerFoldsCase(t *testing.T) {
	replace := placeholderReplacer("<", ">", map[string]string{"MsgSender": "N0CALL"})
	for _, in := range []string{"<msgsender>", "<MSGSENDER>", "<Mſgſender>"} {
		if got := replace(in); got != "N0CALL" {
			t.Errorf("%q gave %q, want N0CALL", in, got)
		}
	}
}

// Case and spacing inside a variable still match; unknown names stay.
func TestVariableReplacerCaseSpacingAndUnknown(t *testing.T) {
	replace := variableReplacer("<", ">", map[string]string{"name": "Ada"})
	if got, want := replace("<VAR  name >|<var other>"), "Ada|<var other>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Names with punctuation and inner spaces match as they did when each key
// had its own pattern.
func TestVariableReplacerPunctuatedNames(t *testing.T) {
	replace := variableReplacer("<", ">", map[string]string{"a.b-c (x)": "1", "msg$2": "2"})
	if got, want := replace("<var a.b-c (x)>|<Var  MSG$2 >|<var a.b>"), "1|2|<var a.b>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
