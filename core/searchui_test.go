package core

import (
	"testing"
)

// Typing in the search window waits, searches and takes the result, each step
// through the Effect of the one before.
func TestTypingInTheSearchWindowSearches(t *testing.T) {
	a := newCoreWithText(t, "needle\n")
	a.OpenSearch(FQuery)
	var typed []Effect
	for _, r := range "needle" {
		typed = a.HandleSearchKey(textKey(string(r)))
	}
	if len(typed) != 1 {
		t.Fatalf("typing must start a wait, got %#v", typed)
	}
	wait, ok := typed[0].(StartTimer)
	if !ok {
		t.Fatalf("got %#v", typed[0])
	}
	effs := a.HandleEvent(wait.Fire)
	if len(effs) != 1 {
		t.Fatalf("the end of the wait must start a search, got %#v", effs)
	}
	run, ok := effs[0].(RunSearch)
	if !ok {
		t.Fatalf("got %#v", effs[0])
	}
	a.HandleEvent(run.Run())
	if a.Search.Busy || len(a.Search.Res.Hits) != 1 {
		t.Fatalf("the result was not taken: busy=%v hits=%d", a.Search.Busy, len(a.Search.Res.Hits))
	}
}
