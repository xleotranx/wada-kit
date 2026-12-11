package kernel_test

import (
	"fmt"
	"testing"

	"github.com/xleotranx/wada-kit/kernel"
	"github.com/xleotranx/wada-kit/kernel/kerneltest"
)

func BenchmarkInspect(b *testing.B) {
	for _, n := range []int{8, 128} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			factories := make([]kernel.Factory, n)
			for i := range factories {
				id := fmt.Sprintf("plugin-%d", i)
				topic := kernel.NewTopic[string](id + ".change")
				factories[i] = plug(id, func(c *kernel.Context) error {
					kernel.On(c, topic, func(string) {})
					kernel.On(c, ping, func(string) {})
					return kernel.Contribute(c, sidebar, id+".page", i, id)
				}).New
			}
			h := kerneltest.New(b, factories...)
			for b.Loop() {
				h.Inspect()
			}
		})
	}
}

func BenchmarkEmit(b *testing.B) {
	for _, n := range []int{1, 32} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			p := plug("subscriber", nil)
			h := kerneltest.New(b, p.New)
			for range n {
				kernel.On(p.ctx, ping, func(string) {})
			}
			for b.Loop() {
				kernel.Emit(h, ping, "changed")
			}
		})
	}
}

func BenchmarkScopeSubscriptions(b *testing.B) {
	p := plug("subscriber", nil)
	kerneltest.New(b, p.New)
	for b.Loop() {
		s := p.ctx.NewScope()
		for range 64 {
			kernel.On(s, ping, func(string) {})
		}
		s.Dispose()
	}
}
