package adr

import "testing"

func TestDialogueSimilarityNormalization(t *testing.T) {
	if got := DialogueSimilarity("We don't have much time.", "We don’t have much time!"); got != 1 {
		t.Errorf("punctuation/case-only change = %v, want 1", got)
	}
	if got := DialogueSimilarity("I can't do it.", "I cannot do it."); got != 1 {
		t.Errorf("contraction change = %v, want 1", got)
	}
	if got := DialogueSimilarity("Do not move.", "Don't move."); got != 1 {
		t.Errorf("negation contraction change = %v, want 1", got)
	}
	if got := DialogueSimilarity("The train leaves at nine.", "The train leaves at 9."); got != 1 {
		t.Errorf("number word/digit change = %v, want 1", got)
	}
	got := DialogueSimilarity("The train leaves at nine.", "The train leaves at ten.")
	if got >= DefaultOptions().KeepDialogue {
		t.Errorf("number replacement similarity = %v, want below keep threshold", got)
	}
}

func TestCriticalTextChanges(t *testing.T) {
	cases := []struct {
		oldText string
		newText string
		code    string
	}{
		{"The train leaves at nine.", "The train leaves at ten.", "number_changed"},
		{"I can do it.", "I can't do it.", "negation_changed"},
		{"我们还有时间。", "我们没时间了。", "negation_changed"},
	}
	for _, tc := range cases {
		changes := criticalTextChanges(tc.oldText, tc.newText)
		found := false
		for _, change := range changes {
			if change.Code == tc.code {
				found = true
			}
		}
		if !found {
			t.Errorf("%q -> %q: missing %s, got %+v", tc.oldText, tc.newText, tc.code, changes)
		}
	}

	equivalent := []struct{ oldText, newText string }{
		{"I can't do it.", "I cannot do it."},
		{"The train leaves at nine.", "The train leaves at 9."},
	}
	for _, tc := range equivalent {
		if changes := criticalTextChanges(tc.oldText, tc.newText); len(changes) != 0 {
			t.Errorf("%q -> %q should have no critical change, got %+v", tc.oldText, tc.newText, changes)
		}
	}
}

func TestDiffText(t *testing.T) {
	ops := DiffText("The train leaves at nine.", "The train leaves at ten.")
	var oldPart, newPart string
	for _, op := range ops {
		switch op.Op {
		case "-":
			oldPart += op.Text
		case "+":
			newPart += op.Text
		}
	}
	if oldPart != "9" || newPart != "10" {
		t.Errorf("diff changed parts = %q -> %q, want 9 -> 10; ops=%+v", oldPart, newPart, ops)
	}
}

func TestSpanUnionAndIntersection(t *testing.T) {
	if got := UnionLen([]Span{{0, 10}, {5, 20}, {30, 40}}); got != 30 {
		t.Errorf("UnionLen = %d, want 30", got)
	}
	got := Intersect(Span{10, 20}, Span{15, 30})
	if got != (Span{15, 20}) {
		t.Errorf("Intersect = %+v", got)
	}
}
