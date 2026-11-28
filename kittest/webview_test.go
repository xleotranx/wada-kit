package kittest

import (
	"errors"
	"slices"
	"testing"
)

func TestWebViewKeepsABrowserHistory(t *testing.T) {
	v := &WebView{}
	if v.URL() != "" || v.CanGoBack() || v.CanGoForward() {
		t.Fatalf("a new page shows %q, back %v, forward %v", v.URL(), v.CanGoBack(), v.CanGoForward())
	}
	var seen []string
	off := v.OnChange(func() { seen = append(seen, v.URL()+"|"+v.Title()) })

	if err := v.LoadURL("https://a.test/"); err != nil {
		t.Fatal(err)
	}
	v.Navigate("https://a.test/next", "Next")
	_ = v.LoadURL("https://b.test/")
	v.GoBack()
	v.GoBack()
	if v.URL() != "https://a.test/" || v.CanGoBack() || !v.CanGoForward() {
		t.Fatalf("after going back twice: %q, back %v, forward %v", v.URL(), v.CanGoBack(), v.CanGoForward())
	}
	v.GoForward()
	v.Navigate("https://c.test/", "C") // drops b.test, ahead of the page
	if v.CanGoForward() || !slices.Equal(v.History, []string{"https://a.test/", "https://a.test/next", "https://c.test/"}) {
		t.Fatalf("history %q at %d", v.History, v.At)
	}
	if !slices.Equal(v.URLs, []string{"https://a.test/", "https://b.test/"}) {
		t.Fatalf("LoadURL was given %q", v.URLs)
	}
	want := []string{
		"https://a.test/|", "https://a.test/next|Next", "https://b.test/|",
		"https://a.test/next|", "https://a.test/|", "https://a.test/next|", "https://c.test/|C",
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("OnChange saw %q, want %q", seen, want)
	}

	off()
	v.GoBack()
	if len(seen) != len(want) {
		t.Fatal("a listener that was turned off was called")
	}
}

func TestWebViewLoadURLErrGoesNowhere(t *testing.T) {
	v := &WebView{LoadURLErr: errors.New("bad address")}
	called := false
	v.OnChange(func() { called = true })
	if err := v.LoadURL("::"); err == nil {
		t.Fatal("LoadURL succeeded")
	}
	if called || v.URL() != "" || len(v.URLs) != 0 {
		t.Fatalf("a refused load moved the page: %q, %q, called %v", v.URL(), v.URLs, called)
	}
}

func TestWebViewLoadFileIsAFileURLAndCloseStopsListeners(t *testing.T) {
	v := &WebView{}
	called := 0
	v.OnChange(func() { called++ })
	_ = v.LoadFile("/tmp/page.html")
	if v.URL() != "file:///tmp/page.html" || !slices.Equal(v.Loaded, []string{"/tmp/page.html"}) {
		t.Fatalf("shows %q, loaded %q", v.URL(), v.Loaded)
	}
	v.Close()
	v.Navigate("https://a.test/", "")
	if called != 1 {
		t.Fatalf("OnChange called %d times, want once before Close", called)
	}
}
