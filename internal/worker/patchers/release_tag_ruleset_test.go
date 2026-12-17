package patchers

import "testing"

func TestReleaseTagRuleset(t *testing.T) {
	r := getReleaseTagRuleset()

	if r.GetTarget() != "tag" {
		t.Fatalf("target = %q, want tag", r.GetTarget())
	}
	if inc := r.Conditions.RefName.Include; len(inc) != 1 || inc[0] != "refs/tags/v*" {
		t.Fatalf("include = %v, want [refs/tags/v*]", inc)
	}
	got := map[string]bool{}
	for _, rule := range r.Rules {
		got[rule.Type] = true
	}
	for _, want := range []string{"update", "deletion"} {
		if !got[want] {
			t.Errorf("missing rule %q", want)
		}
	}
	if got["creation"] {
		t.Error("creation must stay allowed: a release creates its tag")
	}
}
