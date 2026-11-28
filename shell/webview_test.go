package shell

import "testing"

func TestPageTitleFollowsThePageAndForgetsTheOneItLeft(t *testing.T) {
	var title pageTitle
	if got := title.get(); got != "" {
		t.Fatalf("before any page: %q, want none", got)
	}
	title.navigated()
	title.titled("Example Domain")
	if got := title.get(); got != "Example Domain" {
		t.Fatalf("named page: %q", got)
	}
	title.navigated()
	if got := title.get(); got != "" {
		t.Fatalf("after leaving it: %q, want none until the next page names itself", got)
	}
}

func TestPageTitleIsSafeFromAnyGoroutine(t *testing.T) {
	var title pageTitle
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 100 {
			title.titled("a")
			title.navigated()
		}
	}()
	for range 100 {
		_ = title.get()
	}
	<-done
}
