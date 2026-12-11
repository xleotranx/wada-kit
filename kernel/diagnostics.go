package kernel

import (
	"cmp"
	"errors"
	"slices"
	"time"
)

// Inspector is read-only and UI-thread-only. The host exposes the kernel through
// InspectorKey so a diagnostics plugin needs no private access to the shell.
type Inspector interface{ Inspect() []Diagnostic }

var InspectorKey = NewKey[Inspector]("kernel.inspector")

type Dependency struct{ Key, Provider string }

// Meter is the time a plugin's callbacks took on the UI thread since it was
// installed, each charged without the callbacks of other plugins it ran.
type Meter struct {
	Busy    time.Duration // in all
	Calls   int64
	Slowest time.Duration // the longest single call
}

func (m *Meter) add(d time.Duration) {
	m.Busy += d
	m.Calls++
	m.Slowest = max(m.Slowest, d)
}

type Registration struct{ Kind, Name, ID string }
type Diagnostic struct {
	Status        Status
	Requires      []Dependency
	Scopes        int   // active scopes, including the plugin root
	Workers       int64 // work still running, including cancelled work from older scopes
	Time          Meter // its UI-thread time, across activations
	Registrations []Registration
	Stack         string // recovered panic stack, when present
}

// Inspect returns a snapshot in install order. It performs no I/O or mutation.
func (k *Kernel) Inspect() []Diagnostic {
	statuses := k.Plugins()
	out := make([]Diagnostic, len(k.plugins))
	for i, p := range k.plugins {
		d := Diagnostic{Status: statuses[i], Workers: p.workers.Load(), Time: p.meter}
		var panicErr *PanicError
		if errors.As(p.err, &panicErr) {
			d.Stack = string(panicErr.Stack)
		}
		for _, key := range p.m.Requires {
			dependency := Dependency{Key: key.Name()}
			if service := k.services[key.Name()]; service != nil {
				dependency.Provider = service.by.id()
			}
			d.Requires = append(d.Requires, dependency)
		}
		if p.ctx != nil {
			d.Scopes = countScopes(p.ctx.s)
		}
		out[i] = d
	}

	// Plugin indices are stable install positions. Walk each registry once
	// and omit registrations owned by the host.
	add := func(p *plugin, r Registration) {
		if p != nil {
			d := &out[p.index]
			d.Registrations = append(d.Registrations, r)
		}
	}
	for name, topic := range k.topics {
		for _, l := range topic.listeners {
			add(l.s.plugin, Registration{Kind: "listener", Name: name})
		}
	}
	for name, pipe := range k.pipes {
		for _, stage := range pipe.stages {
			add(stage.s.plugin, Registration{Kind: "transform", Name: name})
		}
	}
	for name, point := range k.points {
		for _, entry := range point.entries {
			add(entry.s.plugin, Registration{Kind: "contribution", Name: name, ID: entry.id})
		}
	}
	for name, service := range k.services {
		add(service.by, Registration{Kind: "service", Name: name})
	}
	for i := range out {
		slices.SortFunc(out[i].Registrations, func(a, b Registration) int {
			if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
				return c
			}
			if c := cmp.Compare(a.Name, b.Name); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
	}
	return out
}

func countScopes(s *scope) int {
	n := 1
	for _, child := range s.children {
		n += countScopes(child)
	}
	return n
}
