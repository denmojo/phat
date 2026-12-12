package forms

import (
	"regexp"
	"sort"
	"strings"

	"github.com/la5nta/pat/internal/debug"
)

// placeholders is one kind of placeholder: a key between prefix and
// suffix, replaced by its value in fields. Keys match case-insensitively,
// and whitespace between prefix/suffix and key is ignored.
type placeholders struct {
	prefix, suffix string
	fields         map[string]string
}

// placeholderReplacer returns a function that performs a case-insensitive search and replace.
// The placeholders are expected to be encapsulated with prefix and suffix.
// Any whitespace between prefix/suffix and key is ignored.
func placeholderReplacer(prefix, suffix string, fields map[string]string) func(string) string {
	return onePassReplacer(placeholders{prefix, suffix, fields})
}

// onePassReplacer returns a function that replaces every placeholder of
// every kind in sets in a single pass over its input. A value put in is
// never scanned again, so a value that itself holds a placeholder (posted
// form data can hold "<var other>") stays as it is. Replacing kind by kind,
// or key by key, would expand such a value again, and a few hundred KB of
// input could grow to gigabytes.
func onePassReplacer(sets ...placeholders) func(string) string {
	const (
		space               = `\s*`
		caseInsensitiveFlag = `(?i)`
	)
	var (
		alts     []string
		lookups  []map[string]string // per set, keyed by lower-cased key
		leftover []*regexp.Regexp    // per set, for the debug log
	)
	for _, set := range sets {
		prefix, suffix := regexp.QuoteMeta(set.prefix)+space, space+regexp.QuoteMeta(set.suffix)
		leftover = append(leftover, regexp.MustCompile(caseInsensitiveFlag+prefix+`[\w_-]+`+suffix))
		if len(set.fields) == 0 {
			continue
		}
		lookup := make(map[string]string, len(set.fields))
		keys := make([]string, 0, len(set.fields))
		for key, value := range set.fields {
			lower := strings.ToLower(key)
			if _, dup := lookup[lower]; !dup {
				keys = append(keys, regexp.QuoteMeta(key))
			}
			lookup[lower] = value
		}
		// Longest first, so a key that is a prefix of another never wins.
		sort.Slice(keys, func(i, j int) bool {
			if len(keys[i]) != len(keys[j]) {
				return len(keys[i]) > len(keys[j])
			}
			return keys[i] < keys[j]
		})
		alts = append(alts, prefix+"("+strings.Join(keys, "|")+")"+suffix)
		lookups = append(lookups, lookup)
	}
	if len(alts) == 0 {
		return func(str string) string { return str }
	}
	re := regexp.MustCompile(caseInsensitiveFlag + "(?:" + strings.Join(alts, "|") + ")")

	return func(str string) string {
		var b strings.Builder
		last := 0
		for _, m := range re.FindAllStringSubmatchIndex(str, -1) {
			b.WriteString(str[last:m[0]])
			for i := range lookups {
				if start := m[2+2*i]; start >= 0 {
					b.WriteString(lookupFold(lookups[i], str[start:m[3+2*i]]))
					break
				}
			}
			last = m[1]
		}
		b.WriteString(str[last:])
		out := b.String()
		if debug.Enabled() {
			// Log remaining insertion tags
			for _, re := range leftover {
				if matches := re.FindAllString(out, -1); len(matches) > 0 {
					debug.Printf("Unhandled placeholder: %v", matches)
				}
			}
		}
		return out
	}
}

// lookupFold finds key in lookup, whose keys are lower-cased, matching
// case the way the (?i) pattern did. ToLower settles nearly every key;
// the loop covers letters such as the long s, which fold to "s" but do
// not lower-case to it.
func lookupFold(lookup map[string]string, key string) string {
	if v, ok := lookup[strings.ToLower(key)]; ok {
		return v
	}
	for k, v := range lookup {
		if strings.EqualFold(k, key) {
			return v
		}
	}
	return ""
}
