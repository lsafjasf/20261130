package adr

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type DiffOp struct {
	Op   string `json:"op"` // "=", "-", or "+"
	Text string `json:"text"`
}

type TextChange struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

var numberPattern = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)

var numberWords = map[string]string{
	"zero": "0", "one": "1", "two": "2", "three": "3", "four": "4",
	"five": "5", "six": "6", "seven": "7", "eight": "8", "nine": "9",
	"ten": "10", "eleven": "11", "twelve": "12", "thirteen": "13",
	"fourteen": "14", "fifteen": "15", "sixteen": "16", "seventeen": "17",
	"eighteen": "18", "nineteen": "19", "twenty": "20", "thirty": "30",
	"forty": "40", "fifty": "50", "sixty": "60", "seventy": "70",
	"eighty": "80", "ninety": "90", "hundred": "100", "thousand": "1000",
	"million": "1000000", "billion": "1000000000",
}

var negationWords = map[string]bool{
	"no": true, "not": true, "never": true, "none": true, "nobody": true,
	"nothing": true, "neither": true, "nor": true, "cannot": true,
	"dont": true, "doesnt": true, "didnt": true, "isnt": true, "arent": true,
	"wasnt": true, "werent": true, "wont": true, "cant": true, "couldnt": true,
	"shouldnt": true, "wouldnt": true, "hasnt": true, "havent": true,
	"hadnt": true,
}

var contractions = map[string][]string{
	"cant": {"can", "not"}, "cannot": {"can", "not"},
	"dont": {"do", "not"}, "doesnt": {"does", "not"}, "didnt": {"did", "not"},
	"isnt": {"is", "not"}, "arent": {"are", "not"}, "wasnt": {"was", "not"},
	"werent": {"were", "not"}, "wont": {"will", "not"}, "wouldnt": {"would", "not"},
	"shouldnt": {"should", "not"}, "couldnt": {"could", "not"},
	"hasnt": {"has", "not"}, "havent": {"have", "not"}, "hadnt": {"had", "not"},
	"mustnt": {"must", "not"}, "aint": {"is", "not"},
	"im": {"i", "am"}, "ive": {"i", "have"}, "youre": {"you", "are"},
	"theyre": {"they", "are"}, "weve": {"we", "have"}, "hes": {"he", "is"},
}

func normalizeRunes(s string) []rune {
	var out []rune
	if hasCJK(s) {
		for _, r := range strings.ToLower(s) {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
				out = append(out, r)
			}
		}
		return out
	}
	for _, tok := range canonicalTokens(s) {
		for _, r := range tok {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
				out = append(out, r)
			}
		}
	}
	return out
}

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			return true
		}
	}
	return false
}

func textTokens(s string) []string {
	if hasCJK(s) {
		runes := normalizeRunes(s)
		out := make([]string, len(runes))
		for i, r := range runes {
			out[i] = string(r)
		}
		return out
	}
	return canonicalTokens(s)
}

func canonicalTokens(s string) []string {
	s = strings.NewReplacer("'", "", "’", "", "‘", "").Replace(strings.ToLower(s))
	var out []string
	for _, field := range strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r)
	}) {
		if field == "" {
			continue
		}
		if expansion, ok := contractions[field]; ok {
			out = append(out, expansion...)
		} else if value, ok := numberWords[field]; ok {
			out = append(out, value)
		} else {
			out = append(out, field)
		}
	}
	return out
}

// DialogueSimilarity combines character edit distance with order-aware token
// sequence matching. Exact text after case/punctuation normalization is 1.0.
func DialogueSimilarity(oldText, newText string) float64 {
	a := normalizeRunes(oldText)
	b := normalizeRunes(newText)
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if string(a) == string(b) {
		return 1
	}
	denom := len(a)
	if len(b) > denom {
		denom = len(b)
	}
	runeSim := 1 - float64(editDistance(a, b))/float64(denom)
	at, bt := textTokens(oldText), textTokens(newText)
	seqSim := sequenceSimilarity(at, bt)
	sim := 0.5*runeSim + 0.5*seqSim
	if sim < 0 {
		return 0
	}
	if sim > 1 {
		return 1
	}
	return sim
}

func editDistance(a, b []rune) int {
	if len(a) > len(b) {
		a, b = b, a
	}
	prev := make([]int, len(a)+1)
	cur := make([]int, len(a)+1)
	for i := range prev {
		prev[i] = i
	}
	for j := 1; j <= len(b); j++ {
		cur[0] = j
		for i := 1; i <= len(a); i++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[i] = min3(cur[i-1]+1, prev[i]+1, prev[i-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(a)]
}

func min3(a, b, c int) int {
	if b < a {
		a = b
	}
	if c < a {
		a = c
	}
	return a
}

func lcsLen(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				cur[j] = prev[j-1] + 1
			} else if prev[j] >= cur[j-1] {
				cur[j] = prev[j]
			} else {
				cur[j] = cur[j-1]
			}
		}
		prev, cur = cur, prev
		for j := range cur {
			cur[j] = 0
		}
	}
	return prev[len(b)]
}

func sequenceSimilarity(a, b []string) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1
	}
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	return 2 * float64(lcsLen(a, b)) / float64(len(a)+len(b))
}

// DiffText returns an LCS-based token diff. Long inputs degrade to a
// common-prefix/suffix summary to keep the analysis bounded.
func DiffText(oldText, newText string) []DiffOp {
	a, b := textTokens(oldText), textTokens(newText)
	if len(a) > 400 || len(b) > 400 {
		return coarseDiff(a, b)
	}
	table := make([][]int, len(a)+1)
	for i := range table {
		table[i] = make([]int, len(b)+1)
	}
	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				table[i][j] = table[i-1][j-1] + 1
			} else if table[i-1][j] >= table[i][j-1] {
				table[i][j] = table[i-1][j]
			} else {
				table[i][j] = table[i][j-1]
			}
		}
	}
	var ops []DiffOp
	i, j := len(a), len(b)
	for i > 0 || j > 0 {
		switch {
		case i > 0 && j > 0 && a[i-1] == b[j-1]:
			ops = append(ops, DiffOp{Op: "=", Text: a[i-1]})
			i--
			j--
		case j > 0 && (i == 0 || table[i][j-1] >= table[i-1][j]):
			ops = append(ops, DiffOp{Op: "+", Text: b[j-1]})
			j--
		default:
			ops = append(ops, DiffOp{Op: "-", Text: a[i-1]})
			i--
		}
	}
	reverseOps(ops)
	return tidyDiff(ops, hasCJK(oldText) || hasCJK(newText))
}

func coarseDiff(a, b []string) []DiffOp {
	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix &&
		a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	var ops []DiffOp
	if prefix > 0 {
		ops = append(ops, DiffOp{Op: "=", Text: strings.Join(a[:prefix], " ")})
	}
	if len(a)-prefix-suffix > 0 {
		ops = append(ops, DiffOp{Op: "-", Text: strings.Join(a[prefix:len(a)-suffix], " ")})
	}
	if len(b)-prefix-suffix > 0 {
		ops = append(ops, DiffOp{Op: "+", Text: strings.Join(b[prefix:len(b)-suffix], " ")})
	}
	if suffix > 0 {
		ops = append(ops, DiffOp{Op: "=", Text: strings.Join(a[len(a)-suffix:], " ")})
	}
	return ops
}

func reverseOps(ops []DiffOp) {
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
}

func tidyDiff(ops []DiffOp, cjk bool) []DiffOp {
	// Reversing can split multi-token runs. Merge adjacent equal operations
	// only; keeping "-" and "+" separate preserves the change direction.
	var out []DiffOp
	for _, op := range ops {
		if len(out) > 0 && out[len(out)-1].Op == op.Op {
			sep := " "
			if cjk {
				sep = ""
			}
			out[len(out)-1].Text += sep + op.Text
			continue
		}
		out = append(out, op)
	}
	return out
}

func criticalTextChanges(oldText, newText string) []TextChange {
	var out []TextChange
	oldNums := numberSet(oldText)
	newNums := numberSet(newText)
	if !sameSet(oldNums, newNums) {
		out = append(out, TextChange{
			Code: "number_changed",
			Message: fmt.Sprintf("数字发生变化: %s -> %s",
				joinSorted(oldNums), joinSorted(newNums)),
		})
	}
	oldNeg := negationSet(oldText)
	newNeg := negationSet(newText)
	if (len(oldNeg) > 0) != (len(newNeg) > 0) {
		out = append(out, TextChange{
			Code: "negation_changed",
			Message: fmt.Sprintf("否定语义发生变化: %s -> %s",
				joinSorted(oldNeg), joinSorted(newNeg)),
		})
	}
	return out
}

func numberSet(s string) map[string]bool {
	out := make(map[string]bool)
	for _, tok := range textTokens(s) {
		if numberPattern.MatchString(tok) {
			out[tok] = true
		} else if value, ok := numberWords[tok]; ok {
			out[value] = true
		}
	}
	return out
}

func negationSet(s string) map[string]bool {
	out := make(map[string]bool)
	for _, tok := range textTokens(s) {
		if negationWords[tok] {
			out[tok] = true
		}
	}
	for _, r := range []rune{'不', '没', '无', '未', '别'} {
		if strings.ContainsRune(s, r) {
			out[string(r)] = true
		}
	}
	return out
}

func sameSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func joinSorted(m map[string]bool) string {
	if len(m) == 0 {
		return "无"
	}
	items := make([]string, 0, len(m))
	for k := range m {
		items = append(items, k)
	}
	sort.Strings(items)
	return strings.Join(items, ",")
}
