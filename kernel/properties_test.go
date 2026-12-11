package kernel_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/xleotranx/wada-kit/kernel"
	"github.com/xleotranx/wada-kit/kernel/kerneltest"
)

func FuzzShutdown(f *testing.F) {
	f.Add(uint8(3), uint8(1), false)
	f.Add(uint8(5), uint8(0), true)
	f.Fuzz(func(t *testing.T, size, position uint8, fail bool) {
		k := kernel.New(kernel.Options{Post: func(func()) {}, Store: kerneltest.NewStore()})
		fs := make([]kernel.Factory, 1+int(size%16))
		stop := int(position) % len(fs)
		setups, cleanups := 0, 0
		var shutdown error
		for i := range fs {
			fs[i] = plug(fmt.Sprintf("p%d", i), func(c *kernel.Context) error {
				setups++
				kernel.On(c, ping, func(string) {})
				c.OnDispose(func() {
					cleanups++
					if fail && i == 0 {
						panic("cleanup")
					}
				})
				if i == stop {
					shutdown = k.Close(context.Background())
				}
				return nil
			}).New
		}
		if err := k.Install(fs...); err != nil {
			t.Fatal(err)
		}
		if err := k.Start(); err != nil {
			t.Fatal(err)
		}
		if setups != stop+1 || cleanups != setups || kernel.Leaks(k) != 0 || (shutdown != nil) != fail {
			t.Fatalf("stop=%d setups=%d cleanups=%d leaks=%d err=%v", stop, setups, cleanups, kernel.Leaks(k), shutdown)
		}
		var pe *kernel.PluginError
		if fail && (!errors.As(shutdown, &pe) || pe.Plugin != "p0") {
			t.Fatalf("unattributed failure %v", shutdown)
		}
		if k.Enable("p0") == nil || k.Disable("p0") == nil || k.Start() == nil || k.Install() == nil || k.Close(context.Background()) != nil {
			t.Fatal("shutdown was not terminal and idempotent")
		}
	})
}

func FuzzPipeline(f *testing.F) {
	for _, mode := range []byte{0, 1, 2, 3, 4, 5, 6, 7} {
		f.Add([]byte{2, 1, 2, 0, 1}, mode)
	}
	f.Fuzz(func(t *testing.T, orders []byte, mode byte) {
		orders = orders[:min(len(orders), 64)]
		p, client := plug("filter", nil), plug("client", nil)
		h := kerneltest.Start(t, kerneltest.Config{Lenient: true}, p.New, client.New)
		caller := client.ctx.NewScope()
		pipe := kernel.NewPipeline[any]("property.pipeline")
		var want, ran, committed []int
		for i, order := range orders {
			want = append(want, i)
			kernel.Transform(p.ctx, pipe, int(order%8), func(v any) (any, func(), error) {
				if v != nil {
					t.Fatal("lost nil payload")
				}
				ran = append(ran, i)
				if i == 0 {
					switch mode % 8 {
					case 1:
						return nil, nil, errors.New("reject")
					case 2:
						panic("reject")
					case 3:
						caller.Dispose()
					case 4:
						kernel.Transform(h, pipe, -1, func(any) (any, func(), error) { t.Fatal("late transform"); return nil, nil, nil })
					}
				}
				return nil, func() { committed = append(committed, i) }, nil
			})
		}
		slices.SortStableFunc(want, func(i, j int) int { return int(orders[i]%8) - int(orders[j]%8) })
		v, commit, err := kernel.Run(caller, pipe, nil)
		if len(want) > 0 && mode%8 >= 1 && mode%8 <= 3 {
			if err == nil || commit != nil || !slices.Equal(ran, want[:slices.Index(want, 0)+1]) {
				t.Fatalf("failed run: %v %v", ran, err)
			}
			return
		}
		if err != nil || v != nil || !slices.Equal(ran, want) {
			t.Fatalf("run %v want %v: %v", ran, want, err)
		}
		switch mode % 8 {
		case 5:
			caller.Dispose()
			want = nil
		case 6:
			p.ctx.Dispose()
			want = nil
		case 7:
			if len(committed) != 0 {
				t.Fatal("committed without consent")
			}
			return
		}
		commit()
		commit()
		if !slices.Equal(committed, want) {
			t.Fatalf("committed %v want %v", committed, want)
		}
	})
}

func TestFirstCloseDuringDisable(t *testing.T) {
	p := plug("p", nil)
	h := kerneltest.New(t, p.New)
	p.ctx.OnDispose(func() {
		if h.Kernel.Close(context.Background()) == nil {
			t.Error("Close returned success inside pending disposal")
		}
	})
	if err := h.Disable("p"); err != nil {
		t.Fatal(err)
	}
	closeClean(t, h)
}

func FuzzInstallation(f *testing.F) {
	for i := range byte(6) {
		f.Add(i, uint8(3))
	}
	f.Fuzz(func(t *testing.T, kind, n byte) {
		k := kernel.New(kernel.Options{Post: func(func()) {}, Store: kerneltest.NewStore()})
		defer k.Close(context.Background())
		if err := k.Install(plug("base", nil).New); err != nil {
			t.Fatal(err)
		}
		batch := make([]kernel.Factory, 1+int(n%16))
		for i := range batch {
			batch[i] = plug(fmt.Sprintf("p%d", i), nil).New
		}
		bad := plug("bad", nil)
		var factory kernel.Factory = bad.New
		switch kind % 6 {
		case 0:
			factory = nil
		case 1:
			factory = func() kernel.Plugin { panic("construction") }
		case 2:
			bad.m.ID = "base"
		case 3:
			bad.m.Provides = []kernel.Named{ping}
		case 4:
			bad.m.Requires = []kernel.Named{(*kernel.Key[agent])(nil)}
		case 5:
			bad.m.Requires = []kernel.Named{agentKey}
			bad.m.Provides = bad.m.Requires
		}
		if err := k.Install(append(batch, factory)...); err == nil {
			t.Fatal("accepted invalid batch")
		}
		if got := k.Plugins(); len(got) != 1 || got[0].Manifest.ID != "base" {
			t.Fatal("batch partially committed")
		}
		if err := k.Install(batch...); err != nil {
			t.Fatal(err)
		}
	})
}

func FuzzActivation(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 4, 5, 6})
	f.Add([]byte{5, 0, 4, 1, 0, 3, 6})
	f.Fuzz(func(t *testing.T, ops []byte) {
		key := agentKey
		var h *kerneltest.Harness
		var got agent
		d := consumer("dependent", &got)
		d.m.Requires = []kernel.Named{&key}
		d.m.DefaultOff = true
		p := backend("provider")
		p.m.DefaultOff = true
		fail := false
		p.setup = func(c *kernel.Context) error {
			if err := kernel.Provide[agent](c, agentKey, nil); err != nil {
				return err
			}
			if err := h.Enable("dependent"); err != nil {
				return err
			}
			if state(t, h, "dependent").State != kernel.Blocked {
				t.Fatal("uncommitted dependency")
			}
			if fail {
				return errors.New("failed setup")
			}
			return nil
		}
		h = kerneltest.New(t, d.New, p.New)
		key = kernel.NewKey[agent]("property.other")
		d.m.Requires[0] = key
		for _, op := range ops[:min(64, len(ops))] {
			switch op % 7 {
			case 0, 1:
				fail = op%7 == 1
				if err := h.Enable("provider"); err != nil && !fail {
					t.Fatal(err)
				}
			case 2:
				if err := h.Disable("provider"); err != nil {
					t.Fatal(err)
				}
			case 3:
				if p.ctx != nil {
					p.ctx.Dispose()
				}
			case 4:
				h.Plugins()[0].Manifest.Requires[0] = key
			case 5:
				h.Inspect()[0].Status.Manifest.Requires[0] = key
			case 6:
				if d.ctx != nil && !d.ctx.Alive() {
					if kernel.Contribute(d.ctx, sidebar, "dependent.old", 0, "") == nil {
						t.Fatal("stale registration")
					}
				}
			}
			active := state(t, h, "provider").State == kernel.Active
			v, ok := kernel.Use(h, agentKey)
			if ok != active || v != nil || got != nil || (state(t, h, "dependent").State == kernel.Active) != active || (d.ctx != nil && d.ctx.Alive()) != active {
				t.Fatalf("provider and dependent diverged: %+v", h.Plugins())
			}
		}
		closeClean(t, h)
	})
}

func FuzzNestedEmit(f *testing.F) {
	f.Add([]byte{0, 1, 2, 3, 0})
	f.Fuzz(func(t *testing.T, ops []byte) {
		h := kerneltest.New(t)
		topic := kernel.NewTopic[any]("property.events")
		var off []func()
		var calls, want []int
		ops = ops[:min(len(ops), 64)]
		kernel.On(h, topic, func(v any) {
			if v != nil {
				return
			}
			for i, op := range ops {
				if op&1 != 0 {
					off[i]()
				}
			}
			kernel.On(h, topic, func(any) { calls = append(calls, -1) })
			kernel.Emit(h, topic, true)
			for i, op := range ops {
				if op&2 != 0 {
					off[i]()
				}
			}
		})
		for i, op := range ops {
			off = append(off, kernel.On(h, topic, func(v any) { calls = append(calls, i) }))
			if op&1 == 0 {
				want = append(want, i)
			}
		}
		want = append(want, -1)
		for i, op := range ops {
			if op&3 == 0 {
				want = append(want, i)
			}
		}
		kernel.Emit(h, topic, nil)
		if !slices.Equal(calls, want) {
			t.Fatalf("calls %v want %v", calls, want)
		}
	})
}

func FuzzSaveRetry(f *testing.F) {
	f.Add([]byte{0, 3, 2, 4, 1})
	f.Add([]byte{1, 2, 3, 0, 4})
	f.Fuzz(func(t *testing.T, ops []byte) {
		p := plug("prefs", nil)
		h := kerneltest.New(t, p.New)
		s := p.ctx.Settings()
		want := ""
		for i, op := range ops[:min(64, len(ops))] {
			switch op % 5 {
			case 0:
				want = fmt.Sprint(i)
				if err := s.Set("k", i); err != nil {
					t.Fatal(err)
				}
			case 1:
				want = "null"
				if err := s.Set("k", nil); err != nil {
					t.Fatal(err)
				}
			case 2:
				want = ""
				s.Delete("k")
			case 3:
				if h.Work() > 0 {
					h.Store.Fail = errors.New("offline")
					h.RunWork(0)
					h.Store.Fail = nil
				}
			case 4:
				h.Flush()
			}
		}
		closeClean(t, h)
		if got := string(h.Store.Raw("prefs", "k")); got != want {
			t.Fatalf("stored %q want %q", got, want)
		}
	})
}

func TestRequiredProviderGenerationDuringSetup(t *testing.T) {
	for replacements := 1; replacements <= 4; replacements++ {
		p := backend("provider")
		generation := 0
		p.setup = func(c *kernel.Context) error {
			generation++
			return kernel.Provide[agent](c, agentKey, named(fmt.Sprint(generation)))
		}
		var got agent
		d := consumer("consumer", &got)
		d.m.DefaultOff = true
		h := kerneltest.New(t, p.New, d.New)
		d.setup = func(c *kernel.Context) error {
			got = kernel.Require(c, agentKey)
			for range replacements {
				if err := h.Disable("provider"); err != nil {
					return err
				}
				if err := h.Enable("provider"); err != nil {
					return err
				}
			}
			return nil
		}
		if err := h.Enable("consumer"); err == nil || d.ctx.Alive() || state(t, h, "consumer").State != kernel.Failed {
			t.Fatalf("active consumer holds generation %s, current %d", got.Name(), generation)
		}
		d.setup = consumer("consumer", &got).setup
		if err := h.Enable("consumer"); err != nil || got.Name() != fmt.Sprint(generation) {
			t.Fatalf("retry: %v, got %v", err, got)
		}
		closeClean(t, h)
	}
}

func TestTaskCompletionPermutations(t *testing.T) {
	// Every completion order of three generations, with a panic in any one or none.
	for _, order := range [][3]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		for crash := -1; crash < 3; crash++ {
			p := plug("worker", nil)
			h := kerneltest.Start(t, kerneltest.Config{Lenient: true}, p.New)
			var task kernel.Task
			var got []int
			for i := range 3 {
				kernel.Go(p.ctx, &task, func(context.Context) (int, error) {
					if i == crash {
						panic("work")
					}
					return i, nil
				}, func(v int, _ error) { got = append(got, v) })
			}
			pending := []int{0, 1, 2}
			for _, id := range order {
				index := slices.Index(pending, id)
				h.RunWork(index)
				pending = slices.Delete(pending, index, index+1)
				h.RunPosts()
			}
			var want []int
			if crash < 0 || slices.Index(order[:], 2) < slices.Index(order[:], crash) {
				want = []int{2}
			}
			if !slices.Equal(got, want) || (state(t, h, "worker").State == kernel.Failed) != (crash >= 0) {
				t.Fatalf("order %v crash %d applied %v want %v", order, crash, got, want)
			}
			closeClean(t, h)
		}
	}
}

func TestRegistrySnapshotRemoval(t *testing.T) {
	for mask := range 16 {
		p := plug("owner", nil)
		h := kerneltest.New(t, p.New)
		var scopes []*kernel.Scope
		point := kernel.NewPoint[any]("property.items")
		var want string
		for i := range 4 {
			s := p.ctx.NewScope()
			scopes = append(scopes, s)
			id := fmt.Sprint(i)
			kernel.Transform(s, outgoing, 0, func(v string) (string, func(), error) { return v + id, nil, nil })
			if err := kernel.Contribute(s, point, "owner."+id, 0, nil); err != nil {
				t.Fatal(err)
			}
			if mask&(1<<i) == 0 {
				want += id
			}
		}
		before := kernel.Items(h, point)
		if v, _, err := kernel.Run(h, outgoing, ""); err != nil || v != "0123" {
			t.Fatalf("warm run %q: %v", v, err)
		}
		for i, s := range scopes {
			if mask&(1<<i) != 0 {
				s.Dispose()
			}
		}
		var live, invoked string
		for _, e := range kernel.Items(h, point) {
			live += e.ID[len("owner."):]
		}
		for _, e := range before {
			kernel.Invoke(h, e, func(v any) {
				if v != nil {
					t.Fatal("nil contribution changed")
				}
				invoked += e.ID[len("owner."):]
			})
		}
		if v, _, err := kernel.Run(h, outgoing, ""); err != nil || v != want || live != want || invoked != want {
			t.Fatalf("mask %04b run %q items %q invoked %q want %q: %v", mask, v, live, invoked, want, err)
		}
		closeClean(t, h)
	}
}
