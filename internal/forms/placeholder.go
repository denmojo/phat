package forms

import (
	"regexp"
	"strings"
	"sync"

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
//
// The pattern depends only on the prefixes and suffixes, never on the
// keys: a name is captured as anything up to the suffix, then looked up.
// Keys come from posted forms and received messages, and a pattern built
// from them would cost memory in proportion to names a sender chooses.
// Names the lookup does not know stay as written.
func onePassReplacer(sets ...placeholders) func(string) string {
	re, leftover := placeholderPattern(sets)
	lookups := make([]map[string]string, len(sets)) // per set, keyed by lower-cased key
	for i, set := range sets {
		lookup := make(map[string]string, len(set.fields))
		for key, value := range set.fields {
			lookup[strings.ToLower(key)] = value
		}
		lookups[i] = lookup
	}

	return func(str string) string {
		var b strings.Builder
		last := 0
		for _, m := range re.FindAllStringSubmatchIndex(str, -1) {
			b.WriteString(str[last:m[0]])
			replaced := false
			for i := range lookups {
				if start := m[2+2*i]; start >= 0 {
					if v, ok := lookupFold(lookups[i], strings.TrimSpace(str[start:m[3+2*i]])); ok {
						b.WriteString(v)
						replaced = true
					}
					break
				}
			}
			if !replaced {
				b.WriteString(str[m[0]:m[1]])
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

var placeholderPatterns struct {
	mu sync.Mutex
	m  map[string]placeholderRegexps
}

type placeholderRegexps struct {
	re       *regexp.Regexp
	leftover []*regexp.Regexp
}

// placeholderPattern returns the compiled pattern for sets' prefixes and
// suffixes, compiling it once per combination. Each set contributes one
// capture group, in order.
func placeholderPattern(sets []placeholders) (*regexp.Regexp, []*regexp.Regexp) {
	const (
		space               = `\s*`
		caseInsensitiveFlag = `(?i)`
	)
	var id strings.Builder
	for _, set := range sets {
		id.WriteString(set.prefix + "\x00" + set.suffix + "\x00")
	}
	placeholderPatterns.mu.Lock()
	defer placeholderPatterns.mu.Unlock()
	if p, ok := placeholderPatterns.m[id.String()]; ok {
		return p.re, p.leftover
	}
	var alts []string
	var leftover []*regexp.Regexp
	for _, set := range sets {
		prefix, suffix := regexp.QuoteMeta(set.prefix)+space, space+regexp.QuoteMeta(set.suffix)
		leftover = append(leftover, regexp.MustCompile(caseInsensitiveFlag+prefix+`[\w_-]+`+suffix))
		// A name is any run of characters that are neither the opening
		// nor the closing character, so one match never spans two
		// placeholders.
		name := "[^" + regexp.QuoteMeta(set.prefix[:1]+set.suffix[:1]) + "]+?"
		alts = append(alts, prefix+"("+name+")"+suffix)
	}
	re := regexp.MustCompile(caseInsensitiveFlag + "(?:" + strings.Join(alts, "|") + ")")
	if placeholderPatterns.m == nil {
		placeholderPatterns.m = map[string]placeholderRegexps{}
	}
	placeholderPatterns.m[id.String()] = placeholderRegexps{re, leftover}
	return re, leftover
}

// lookupFold finds key in lookup, whose keys are lower-cased, matching
// case the way the (?i) pattern did. ToLower settles nearly every key;
// the loop covers letters such as the long s, which fold to "s" but do
// not lower-case to it.
func lookupFold(lookup map[string]string, key string) (string, bool) {
	if v, ok := lookup[strings.ToLower(key)]; ok {
		return v, true
	}
	// Only a non-ASCII key can fold without lower-casing to a match, so
	// an unknown plain name costs one map read, however many keys exist.
	if isASCII(key) {
		return "", false
	}
	for k, v := range lookup {
		if strings.EqualFold(k, key) {
			return v, true
		}
	}
	return "", false
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}
