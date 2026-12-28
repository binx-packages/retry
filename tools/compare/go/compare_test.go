// What the Go packages answer, for tests/go_test.bx:
//
//	cd tools/compare/go && go test -count=1 -run . -out ../../../tests/data
//
// It's a test and not a program because only a test can have a clock of its own
// (testing/synctest), which gobreaker needs. Four files, one line for each case:
//
//	pauses.txt   rule, first pause in ms, factor, then the pauses 1 to 20 in ms
//	headers.txt  a Retry-After header as JSON, and its wait in ms, or -1
//	status.txt   the statuses that go-retryablehttp tries again
//	breaker.txt  failures in a row, rest in ms, probes, then steps: a time that
//	             passes, a call that asks, or one that ends, with the state after it
package compare

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cenkalti/backoff/v5"
	"github.com/hashicorp/go-retryablehttp"
	"github.com/sethvargo/go-retry"
	"github.com/sony/gobreaker/v2"
)

var out = flag.String("out", "", "the folder for the files")
var random = rand.New(rand.NewPCG(7, 7))

func write(t *testing.T, name string, lines []string) {
	if *out == "" {
		t.Fatal("say where with -out")
	}
	if err := os.WriteFile(*out+"/"+name, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPauses(t *testing.T) {
	var lines []string
	add := func(rule string, first int, factor float64, next func(n int) time.Duration) {
		line := fmt.Sprintf("%s %d %v", rule, first, factor)
		for n := range 20 {
			line += fmt.Sprintf(" %d", next(n).Milliseconds())
		}
		lines = append(lines, line)
	}
	for range 200 {
		first := 1 + random.IntN(5000)
		base := time.Duration(first) * time.Millisecond
		for name, b := range map[string]retry.Backoff{"constant": retry.NewConstant(base), "exponential": retry.NewExponential(base), "fibonacci": retry.NewFibonacci(base)} {
			add(name, first, 2, func(n int) time.Duration {
				d, _ := b(uint64(n))
				return d
			})
		}
		factor := []float64{1, 1.25, 1.5, 1.75, 2, 2.5, 3}[random.IntN(7)]
		e := backoff.NewExponentialBackOff()
		e.InitialInterval, e.Multiplier, e.RandomizationFactor, e.MaxInterval = base, factor, 0, 24*365*time.Hour
		add("exponential", first, factor, func(int) time.Duration { return e.NextBackOff() })
		add("linear", first, 1, func(n int) time.Duration { return retryablehttp.LinearJitterBackoff(base, base, n, nil) })
	}
	write(t, "pauses.txt", lines)
}

// The moment that go_test.bx takes for now: 2026-12-28 12:00:00 UTC.
var now = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func TestHeaders(t *testing.T) {
	var lines []string
	add := func(header string) {
		wait := int64(-1)
		if at, err := http.ParseTime(header); err == nil {
			wait = max(0, at.Sub(now).Milliseconds())
		}
		b, _ := json.Marshal(header)
		lines = append(lines, fmt.Sprintf("%d %s", wait, b))
	}
	forms := []string{http.TimeFormat, "Monday, 02-Jan-06 15:04:05 GMT", time.ANSIC}
	for range 1500 {
		at := now.Add(time.Duration(random.IntN(40_000_000)-10_000_000) * time.Second)
		header := at.Format(forms[random.IntN(3)])
		add(header)
		// The same with one sign changed or taken out. Days of the week in another
		// case are left out: Go takes them, and the standard doesn't.
		b := []byte(header)
		i := random.IntN(len(b))
		if random.IntN(3) == 0 {
			b = append(b[:i], b[i+1:]...)
		} else {
			b[i] = "0123456789 :,-GX"[random.IntN(16)]
		}
		add(string(b))
	}
	write(t, "headers.txt", lines)
}

func TestStatus(t *testing.T) {
	line := ""
	for code := range 1000 {
		again, _ := retryablehttp.DefaultRetryPolicy(context.Background(), &http.Response{StatusCode: code}, nil)
		if again {
			line += fmt.Sprintf(" %d", code)
		}
	}
	write(t, "status.txt", []string{strings.TrimSpace(line)})
}

func TestBreaker(t *testing.T) {
	var lines []string
	failed := errors.New("failed")
	for range 300 {
		row, rest, probes := 1+random.IntN(5), 100+random.IntN(900), 1+random.IntN(4)
		line := fmt.Sprintf("%d %d %d", row, rest, probes)
		synctest.Test(t, func(t *testing.T) {
			b := gobreaker.NewTwoStepCircuitBreaker[bool](gobreaker.Settings{
				MaxRequests: uint32(probes),
				Timeout:     time.Duration(rest) * time.Millisecond,
				ReadyToTrip: func(c gobreaker.Counts) bool { return c.ConsecutiveFailures >= uint32(row) },
			})
			var open []func(error)
			var half time.Time
			for range 60 {
				// After its rest, ours takes probes that never came back for lost ones, and
				// gobreaker waits for them: the steps end there.
				if b.State() != gobreaker.StateHalfOpen {
					half = time.Time{}
				} else if half.IsZero() {
					half = time.Now()
				} else if time.Since(half) >= time.Duration(rest)*time.Millisecond {
					break
				}
				switch step := random.IntN(10); {
				case step < 2:
					ms := 1 + random.IntN(rest)
					time.Sleep(time.Duration(ms) * time.Millisecond)
					line += fmt.Sprintf(" t%d", ms)
				case step < 6 || len(open) == 0:
					done, err := b.Allow()
					if err != nil {
						line += " no"
					} else {
						open = append(open, done)
						line += " in"
					}
				default:
					i := random.IntN(len(open))
					bad := random.IntN(5) < 3
					word := "good"
					var err error
					if bad {
						word, err = "bad", failed
					}
					open[i](err)
					open = append(open[:i], open[i+1:]...)
					line += fmt.Sprintf(" %s%d", word, i)
				}
				line += "=" + b.State().String()
			}
		})
		lines = append(lines, line)
	}
	write(t, "breaker.txt", lines)
}
