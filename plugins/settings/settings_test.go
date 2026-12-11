package settings

import (
	"slices"
	"testing"

	"github.com/xleotranx/wada-kit/contract/settings"
	"github.com/xleotranx/wada-kit/kernel"
	"github.com/xleotranx/wada-kit/kernel/kerneltest"
	"github.com/xleotranx/wada-kit/kittest"

	"github.com/egoist/mygo/ui"
)

type contributor struct{}

func (contributor) Manifest() kernel.Manifest { return kernel.Manifest{ID: "extra", Title: "Extra"} }
func (contributor) New() kernel.Plugin        { return contributor{} }
func (contributor) Setup(c *kernel.Context) error {
	return kernel.Contribute(c, settings.Sections, "extra.section", 50, settings.Section{
		Title: "Extra section", Render: func(c *ui.Context) { ui.Text(c, "Extra body") }})
}

func TestPageShowsSectionsAndChangesSettings(t *testing.T) {
	host := &kittest.Host{Mode: "system"}
	var p *Plugin
	h := kerneltest.New(t, host.New, kerneltest.Keep(&p, func() *Plugin { return &Plugin{} }), contributor{}.New)
	host.PluginList = h.Plugins()
	tt := ui.NewTester(p.view, 900, 1200)
	tt.Frame()
	for _, want := range []string{"Appearance", "Extra section", "Plugins"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %q", want, tt.Texts())
		}
	}
	if i, j := slices.Index(tt.Texts(), "Extra section"), slices.Index(tt.Texts(), "Plugins"); i > j {
		t.Fatal("sections are out of order")
	}
	if err := tt.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	if tt.HasText("Extra body") {
		t.Fatal("inactive section rendered")
	}
	if err := tt.Click("Extra section"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Extra body") {
		t.Fatal("selected section did not render")
	}
	if err := tt.Click("Plugins"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Required") {
		t.Fatal("missing required plugin status")
	}
	texts := tt.Texts()
	optional, extra, required := slices.Index(texts, "Optional features"), slices.Index(texts, "Extra"), slices.Index(texts, "Required plugins")
	if optional < 0 || extra <= optional || required <= extra {
		t.Fatalf("optional and required plugins are not grouped: %q", texts)
	}
	if slices.Index(texts[required:], "Settings") < 0 {
		t.Fatalf("settings plugin missing from required group: %q", texts)
	}
	if err := tt.Click("Turn off Extra"); err != nil {
		t.Fatal(err)
	}
	h.RunPosts()
	tt.Frame()
	if host.Mode != "dark" || !slices.Equal(host.Toggled, []string{"-extra"}) {
		t.Fatalf("mode %q toggled %q", host.Mode, host.Toggled)
	}
	if tt.HasText("Back to chat") {
		t.Fatal("the page leads back to the chat; its tab does that")
	}
}

func TestSelectionFallsBackWhenASectionIsRemoved(t *testing.T) {
	host := &kittest.Host{Mode: "system"}
	var p *Plugin
	h := kerneltest.New(t, host.New, kerneltest.Keep(&p, func() *Plugin { return &Plugin{} }), contributor{}.New)
	tt := ui.NewTester(p.view, 900, 550)
	if err := tt.Click("Extra section"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Extra body") {
		t.Fatal("section did not open")
	}
	if err := h.Disable("extra"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Extra body") || !tt.HasText("Color theme") {
		t.Fatalf("missing fallback: %q", tt.Texts())
	}
	if err := tt.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if host.Mode != "dark" {
		t.Fatal("appearance control stopped working after section removal")
	}
}

func TestEveryPluginGrouping(t *testing.T) {
	host := &kittest.Host{}
	var p *Plugin
	kerneltest.New(t, host.New, kerneltest.Keep(&p, func() *Plugin { return &Plugin{} }))
	for mask := range 16 {
		host.PluginList = nil
		var want []string
		for i, title := range []string{"Alpha", "Beta", "Gamma", "Delta"} {
			locked := mask&(1<<i) != 0
			host.PluginList = append(host.PluginList, kernel.Status{Manifest: kernel.Manifest{ID: title, Title: title, Locked: locked}})
			if !locked {
				want = append(want, title)
			}
		}
		for _, st := range host.PluginList {
			if st.Manifest.Locked {
				want = append(want, st.Manifest.Title)
			}
		}
		tt := ui.NewTester(p.plugins, 900, 1000)
		tt.Frame()
		var got []string
		for _, text := range tt.Texts() {
			if slices.Contains(want, text) {
				got = append(got, text)
			}
		}
		if !slices.Equal(got, want) || tt.HasText("Required plugins") != (mask != 0) || tt.HasText("Optional features") != (mask != 15) {
			t.Fatalf("mask %04b: %q", mask, tt.Texts())
		}
	}
}
