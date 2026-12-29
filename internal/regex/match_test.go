package regex

import (
	"strings"
	"testing"
	"time"
)

func TestMatchString(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		input   string
		want    bool
	}{
		{"empty pattern, empty input", "", "", true},
		{"empty pattern matches anything", "", "abc", true},
		{"literal, empty input", "a", "", false},
		{"exact match", "abc", "abc", true},
		{"match at start", "ab", "abxx", true},
		{"match at end", "ab", "xxab", true},
		{"match in middle", "ab", "xabx", true},
		{"no match", "abc", "xyz", false},
		{"input shorter than pattern", "abc", "ab", false},
		{"partial match then failure", "abc", "abxabd", false},
		{"overlapping attempt", "aab", "aaab", true},
		{"retry after partial match", "abab", "ababab", true},
		{"case sensitive", "a", "A", false},
		{"multi-byte pattern", "é", "café", true},
		{"multi-byte input, ascii pattern", "fé", "café", true},
		{"CJK", "日本", "日本語", true},
		// Invalid UTF-8 input bytes decode as U+FFFD, one byte at a time,
		// the same way regexp handles them.
		{"invalid UTF-8 input before match", "a", "\xffa", true},
		{"invalid UTF-8 input, no match", "ab", "a\xffb", false},

		// '.'
		{"dot, empty input", ".", "", false},
		{"dot matches a letter", ".", "a", true},
		{"dot matches a space", ".", " ", true},
		{"dot matches a literal dot", ".", ".", true},
		{"dot does not match newline", ".", "\n", false},
		{"dot skips newline to find a rune", ".", "\nx", true},
		{"dot between literals", "a.c", "abc", true},
		{"dot needs exactly one rune", "a.c", "ac", false},
		{"dot is only one rune", "a.c", "abbc", false},
		{"dot does not cross newline", "a.c", "a\nc", false},
		{"dot in a longer line", "a.c", "xxaxcxx", true},
		{"two dots, one input rune", "..", "x", false},
		{"dot matches a multi-byte rune whole", "c.f", "cæf", true},
		{"dots count runes, not bytes", "...", "日本語", true},
		{"two dots, one multi-byte rune", "..", "é", false},
		{"dot matches an invalid UTF-8 byte", "a.b", "a\xffb", true},
		{"dot at end of pattern", "ab.", "ab", false},
		{"dot at start of pattern", ".b", "b", false},

		// Alternation
		{"bar, first alternative", "a|b", "a", true},
		{"bar, second alternative", "a|b", "b", true},
		{"bar, neither", "a|b", "c", false},
		{"bar, empty input", "a|b", "", false},
		{"words", "cat|dog", "hotdog", true},
		{"word prefix only", "cat|dog", "ca do", false},
		{"three alternatives, last one", "a|b|c", "xxc", true},
		{"alternatives sharing a prefix", "abc|abd", "abd", true},
		{"shared prefix, both fail late", "abc|abd", "abe", false},
		{"one alternative is a prefix of another", "ab|abc", "abc", true},
		{"identical alternatives", "a|a", "a", true},
		{"dot as an alternative skips newline", "a|.", "\n", false},
		{"multi-byte alternatives", "é|ü", "über", true},

		// Precedence: ab|cd means (ab)|(cd), not a(b|c)d.
		{"precedence, second whole alternative", "ab|cd", "xcd", true},
		{"precedence, not a(b|c)d", "ab|cd", "ac", false},

		// Grouping
		{"group in middle", "a(b|c)d", "acd", true},
		{"group in middle, other branch", "a(b|c)d", "abd", true},
		{"group needs the rest", "a(b|c)d", "ab", false},
		{"group, wrong branch", "a(b|c)d", "aed", false},
		{"two groups", "(a|b)(c|d)", "bd", true},
		{"two groups, wrong order", "(a|b)(c|d)", "da", false},
		{"nested groups", "((a|b)|c)d", "cd", true},
		{"duplicate states in one step", "(a|a)(a|a)", "aa", true},
		{"group around concat", "(ab)c", "abc", true},
		{"group around concat, split", "(ab)c", "acb", false},

		// Empty alternatives and groups match the empty string.
		{"empty group, empty input", "()", "", true},
		{"empty group in concat", "a()b", "ab", true},
		{"empty right alternative", "a|", "", true},
		{"empty right alternative, any input", "a|", "xyz", true},
		{"optional by empty alternative", "(|a)b", "b", true},
		{"optional by empty alternative, taken", "x(|a)b", "xab", true},
		{"optional by empty alternative, wrong rune", "x(|a)b", "xcb", false},

		// Star
		{"star, zero times", "ab*c", "ac", true},
		{"star, once", "ab*c", "abc", true},
		{"star, many times", "ab*c", "abbbbc", true},
		{"star, wrong rune inside", "ab*c", "abxbc", false},
		{"star alone matches empty input", "a*", "", true},
		{"star alone matches anything", "a*", "xyz", true},
		{"star on a group", "(ab)*c", "ababc", true},
		{"star on a group, partial repeat", "x(ab)*c", "xabac", false},
		{"dot star", "a.*b", "a123b", true},
		{"dot star does not cross newline", "a.*b", "a1\n2b", false},
		{"star on alternation", "(a|b)*c", "abbac", true},
		{"star on alternation, bad rune", "x(a|b)*c", "xabdc", false},

		// Plus
		{"plus, zero times", "ab+c", "ac", false},
		{"plus, once", "ab+c", "abc", true},
		{"plus, many times", "ab+c", "abbbc", true},
		{"plus on a group", "(ab)+", "xxab", true},
		{"plus on a group, incomplete", "(ab)+", "aab", true},
		{"plus on multi-byte rune", "x日+y", "x日日y", true},

		// Quest
		{"quest, absent", "colou?r", "color", true},
		{"quest, present", "colou?r", "colour", true},
		{"quest, present twice", "colou?r", "colouur", false},
		{"quest on a group", "a(bc)?d", "ad", true},
		{"quest on a group, half there", "a(bc)?d", "abd", false},

		// Loops that can match the empty string. The seen check in add stops
		// these from looping forever.
		{"star of star", "(a*)*", "b", true},
		{"star of star then literal", "(a*)*b", "aaab", true},
		{"star of star, no b", "(a*)*b", "aaa", false},
		{"plus of star", "(a*)+b", "b", true},
		{"star of empty group", "()*x", "x", true},
		{"star of quest", "(a?)*b", "aab", true},
		{"star of empty alternative", "(|a)*b", "aab", true},
		{"nested stars", "((a|b)*c)*d", "abcacd", true},

		// Escapes
		{"escaped dot matches a dot", `a\.b`, "a.b", true},
		{"escaped dot is not any rune", `a\.b`, "axb", false},
		{"escaped star", `a\*`, "a*", true},
		{"escaped star is not a quantifier", `a\*`, "b", false},
		{"escaped parens", `\(x\)`, "f(x)", true},
		{"escaped bar is not alternation", `a\|b`, "a", false},
		{"escaped bar", `a\|b`, "a|b", true},
		{"escaped backslash", `\\`, `C:\dir`, true},
		{"quantified escape", `\.+`, "...", true},
		{"newline escape", `x\ny`, "x\ny", true},
		{"tab escape", `a\tb`, "a\tb", true},
		{"tab escape is not a space", `a\tb`, "a b", false},

		// Character classes
		{"class, first member", "[abc]", "a", true},
		{"class, last member", "[abc]", "xc", true},
		{"class, not a member", "[abc]", "xyz", false},
		{"class, empty input", "[abc]", "", false},
		{"range, low end", "[a-z]", "a", true},
		{"range, high end", "[a-z]", "z", true},
		{"range, outside", "[a-z]", "A", false},
		{"several ranges", "[a-zA-Z0-9]+", "--Go1--", true},
		{"class in a pattern", "gr[ae]y", "grey", true},
		{"class in a pattern, other member", "gr[ae]y", "gray", true},
		{"class in a pattern, non-member", "gr[ae]y", "groy", false},
		{"class matches only one rune", "x[ab]y", "xaby", false},
		{"negated class", "[^abc]", "abcd", true},
		{"negated class, only members", "[^abc]", "cab", false},
		{"negated class matches newline", "a[^b]c", "a\nc", true},
		{"negated range", "x[^0-9]", "x5", false},
		{"dot is literal in class", "a[.]c", "abc", false},
		{"dot in class matches a dot", "a[.]c", "a.c", true},
		{"star is literal in class", "[*]", "a*", true},
		{"close bracket first", "[]a]", "]", true},
		{"dash last", "[a-]", "-", true},
		{"dash first", "[-a]", "x-", true},
		{"caret not first", "[a^]", "^", true},
		{"multi-byte range", "[à-ÿ]", "café", true},
		{"multi-byte range, outside", "[à-ÿ]", "cafe", false},
		{"CJK range", "[一-龥]+", "abc漢字", true},
		{"negated class matches multi-byte rune", "[^a]", "é", true},
		{"negated class matches invalid UTF-8 byte", "[^a]", "\xff", true},
		{"class matches U+FFFD", "[\uFFFD]", "\xff", true},
		{"highest rune", "[^a]", "\U0010FFFF", true},

		// Shorthand classes
		{"digit", `\d`, "abc5", true},
		{"no digit", `\d`, "abc", false},
		{"digits", `\d+-\d+`, "tel 555-1234", true},
		{"digit is ASCII only", `\d`, "٣", false},
		{"not digit", `\D`, "123", false},
		{"not digit matches newline", `\D`, "\n", true},
		{"word", `\w+`, "!!a_1!!", true},
		{"underscore is a word rune", `\w`, "_", true},
		{"word is ASCII only", `\w`, "é", false},
		{"not word", `\W`, "abc_123", false},
		{"not word matches space", `\W`, "a b", true},
		{"space", `a\sb`, "a b", true},
		{"tab is space", `a\sb`, "a\tb", true},
		{"newline is space", `a\sb`, "a\nb", true},
		{"vertical tab is not space", `a\sb`, "a\vb", false},
		{"not space", `\S`, " \t\n", false},
		{"shorthand in class", `[\d_]+`, "--_9--", true},
		{"shorthand in negated class", `[^\s]`, "   x  ", true},
		{"shorthand in negated class, all excluded", `[^\s]`, "  \t ", false},

		// Anchors
		{"caret, match at start", "^ab", "abc", true},
		{"caret, match not at start", "^ab", "xab", false},
		{"dollar, match at end", "bc$", "abc", true},
		{"dollar, match not at end", "bc$", "bcx", false},
		{"both anchors, exact", "^abc$", "abc", true},
		{"both anchors, longer input", "^abc$", "abcabc", false},
		{"both anchors, empty input", "^$", "", true},
		{"both anchors, non-empty input", "^$", "a", false},
		{"caret alone matches anything", "^", "abc", true},
		{"dollar alone matches anything", "$", "", true},
		{"dollar does not match before final newline", "a$", "a\n", false},
		{"caret does not match after newline", "^b", "a\nb", false},
		{"anchored with quantifier", "^a+$", "aaaa", true},
		{"anchored with quantifier, bad rune", "^a+$", "aaba", false},
		{"anchored dot star", "^.*$", "anything at all", true},
		{"anchored dot star, newline", "^.*$", "two\nlines", false},
		{"anchor in alternation, first", "^a|b$", "ax", true},
		{"anchor in alternation, second", "^a|b$", "xb", true},
		{"anchor in alternation, neither", "^a|b$", "xax", false},
		{"optional start anchor", "(^|x)a", "ya", false},
		{"optional start anchor, at start", "(^|x)a", "ab", true},
		{"optional start anchor, x", "(^|x)a", "yxa", true},
		{"caret in the middle never matches", "a^b", "ab", false},
		{"dollar in the middle never matches", "a$b", "ab", false},
		{"quantified caret", "^*a", "ba", true},
		{"anchored multi-byte", "^日本$", "日本", true},
		{"anchored after invalid UTF-8", "^.$", "\xff", true},
		{"anchored class", "^[0-9]+$", "12345", true},
		{"anchored class, letter", "^[0-9]+$", "123a45", false},

		// Counted repetition
		{"exact count", "^a{3}$", "aaa", true},
		{"exact count, too few", "^a{3}$", "aa", false},
		{"exact count, too many", "^a{3}$", "aaaa", false},
		{"exact count, unanchored, too many", "a{3}", "aaaa", true},
		{"at least, minimum", "^a{2,}$", "aa", true},
		{"at least, many", "^a{2,}$", "aaaaaaa", true},
		{"at least, too few", "^a{2,}$", "a", false},
		{"between, low", "^a{2,4}$", "aa", true},
		{"between, middle", "^a{2,4}$", "aaa", true},
		{"between, high", "^a{2,4}$", "aaaa", true},
		{"between, too many", "^a{2,4}$", "aaaaa", false},
		{"between, too few", "^a{2,4}$", "a", false},
		{"zero count matches empty", "^a{0}$", "", true},
		{"zero count does not match a", "^a{0}$", "a", false},
		{"zero to n", "^a{0,2}b$", "b", true},
		{"one or more as count", "^a{1,}$", "", false},
		{"count of a group", "^(ab){2}$", "abab", true},
		{"count of a group, broken", "^(ab){2}$", "abba", false},
		{"count of a class", `^\d{3}-\d{4}$`, "555-1234", true},
		{"count of a class, short", `^\d{3}-\d{4}$`, "55-1234", false},
		{"count of alternation", "^(a|bc){3}$", "abca", true},
		{"count of dot", "^.{5}$", "héllo", true},
		{"nested counts", "^(a{2}){3}$", "aaaaaa", true},
		{"nested counts, wrong length", "^(a{2}){3}$", "aaaaa", false},
		{"large count", "^a{1000}$", strings.Repeat("a", 1000), true},
		{"large count, one short", "^a{1000}$", strings.Repeat("a", 999), false},
		{"large range", "^a{0,1000}b$", strings.Repeat("a", 500) + "b", true},
		{"count of empty-matching group", "^(a*){3}b$", "aab", true},

		// Literal braces
		{"literal open brace", "a{", "xa{", true},
		{"literal braces with letters", "a{x}", "a{x}", true},
		{"literal brace with no min", "a{,3}", "a{,3}", true},
		{"literal brace with no min is not a count", "a{,3}", "aaa", false},
		{"literal close brace", "}", "}", true},
		{"escaped open brace", `a\{2\}`, "a{2}", true},
		{"escaped open brace is not a count", `a\{2\}`, "aa", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MustCompile(tc.pattern).MatchString(tc.input); got != tc.want {
				t.Errorf("MatchString(%q, %q) = %v, want %v", tc.pattern, tc.input, got, tc.want)
			}
			checkAgainstStdlib(t, tc.pattern, tc.input)
		})
	}
}

// TestConcurrentUse checks that one Regexp can be used from many goroutines.
// Run with -race to make this meaningful.
func TestConcurrentUse(t *testing.T) {
	re := MustCompile("abc")
	done := make(chan bool)
	for range 8 {
		go func() {
			for range 100 {
				if !re.MatchString("xxabcxx") || re.MatchString("xxabxx") {
					t.Error("wrong result under concurrent use")
				}
			}
			done <- true
		}()
	}
	for range 8 {
		<-done
	}
}

// TestNoExponentialBlowup checks that matching time grows linearly with the
// input, on patterns that make backtracking engines take exponential time.
//
// A backtracking engine tries a?ⁿaⁿ against aⁿ by first giving every a? an
// 'a', failing, and then trying each of the 2ⁿ ways to choose which a? are
// empty. Simulating the NFA keeps one set of states instead, so the work is
// at most len(input) × number of states. (See Russ Cox, "Regular Expression
// Matching Can Be Simple And Fast", 2007.)
func TestNoExponentialBlowup(t *testing.T) {
	const n = 30 // 2³⁰ ≈ 10⁹ paths for a backtracking engine
	tests := []struct {
		name    string
		pattern string
		input   string
		want    bool
	}{
		{"a?ⁿaⁿ against aⁿ", strings.Repeat("a?", n) + strings.Repeat("a", n), strings.Repeat("a", n), true},
		{"(a*)*b against aⁿ", "(a*)*b", strings.Repeat("a", n), false},
		{"(a|a)*b against aⁿ", "(a|a)*b", strings.Repeat("a", n), false},
		{"(a+)+b against a long input", "(a+)+b", strings.Repeat("a", 100_000), false},
		{"(.*)*x against a long input", "(.*)*x", strings.Repeat("y", 100_000), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			got := MustCompile(tc.pattern).MatchString(tc.input)
			elapsed := time.Since(start)
			if got != tc.want {
				t.Errorf("MatchString = %v, want %v", got, tc.want)
			}
			// Each of these takes about a millisecond. The limit is far
			// above that, so a slow machine won't make the test flaky,
			// but far below the hours an exponential search would take.
			if elapsed > 2*time.Second {
				t.Errorf("took %v; matching should be linear in the input", elapsed)
			}
			checkAgainstStdlib(t, tc.pattern, tc.input)
		})
	}
}
