// The same work as bench/speed.bx, with the Go packages. Where there are several,
// each has its line.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	avast "github.com/avast/retry-go/v4"
	"github.com/cenkalti/backoff/v5"
	"github.com/sethvargo/go-retry"
	"github.com/sony/gobreaker/v2"
)

const calls = 200_000

var down = errors.New("down")

//go:noinline
func work(n, good int) (int, error) {
	if n < good {
		return 0, down
	}
	return n, nil
}

func show(name string, f func() int) {
	best := time.Duration(1 << 62)
	sum := 0
	for range 15 {
		start := time.Now()
		sum = f()
		best = min(best, time.Since(start))
	}
	fmt.Printf("%s\t%.1f\t%d\n", name, float64(best.Nanoseconds())/calls, sum)
}

type zero struct{}

func (zero) NextBackOff() time.Duration { return 0 }
func (zero) Reset()                     {}

func cenkalti(good int, b func() backoff.BackOff) int {
	ctx := context.Background()
	sum := 0
	for range calls {
		n := 0
		v, _ := backoff.Retry(ctx, func() (int, error) { n++; return work(n, good) }, backoff.WithBackOff(b()), backoff.WithMaxTries(5))
		sum += v
	}
	return sum
}

func sethvargo(good int, base retry.Backoff) int {
	ctx := context.Background()
	b := retry.WithMaxRetries(4, base)
	sum := 0
	for range calls {
		n := 0
		v, _ := retry.DoValue(ctx, b, func(context.Context) (int, error) {
			n++
			v, err := work(n, good)
			return v, retry.RetryableError(err)
		})
		sum += v
	}
	return sum
}

func avastDo(good int, opts ...avast.Option) int {
	sum := 0
	for range calls {
		n := 0
		v, _ := avast.DoWithData(func() (int, error) { n++; return work(n, good) }, opts...)
		sum += v
	}
	return sum
}

func main() {
	exp := func() backoff.BackOff { return backoff.NewExponentialBackOff() }
	show("works the first time", func() int { return cenkalti(1, exp) })
	show("works the first time (sethvargo)", func() int { return sethvargo(1, retry.NewExponential(100*time.Millisecond)) })
	show("works the first time (avast)", func() int { return avastDo(1, avast.Attempts(5)) })
	show("works the fourth time, without pauses", func() int { return cenkalti(4, func() backoff.BackOff { return zero{} }) })
	show("works the fourth time, without pauses (sethvargo)", func() int {
		return sethvargo(4, func(uint64) (time.Duration, bool) { return 0, false })
	})
	show("works the fourth time, without pauses (avast)", func() int { return avastDo(4, avast.Attempts(5), avast.Delay(0), avast.MaxJitter(1), avast.DelayType(avast.FixedDelay)) })
	show("one pause of ten, by chance", func() int {
		b := backoff.NewExponentialBackOff()
		b.InitialInterval, b.Multiplier = 100*time.Millisecond, 2
		bad := 0
		for i := range calls {
			if i%10 == 0 {
				b.Reset()
			}
			if d := b.NextBackOff(); d < 50*time.Millisecond || d > 90*time.Second {
				bad++
			}
		}
		return bad
	})
	cb := gobreaker.NewCircuitBreaker[int](gobreaker.Settings{})
	show("a call through a breaker", func() int {
		sum := 0
		for range calls {
			v, _ := cb.Execute(func() (int, error) { return work(1, 1) })
			sum += v
		}
		return sum
	})
	show("a Retry-After date", func() int {
		sum := 0
		for range calls {
			at, _ := http.ParseTime("Fri, 31 Dec 1999 23:59:59 GMT")
			sum += int(max(0, time.Until(at)))
		}
		return sum
	})
}
