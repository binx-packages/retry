# retry

Tries again, with pauses, for [BinX](https://binx-lang.org): a service that is down for a second, a database that starts, a server that says "not so fast". If you know Laravel's `retry()`, you know the start of it.

```binx
import retry

fn ask_price(n: Int) -> Int! {
  if n < 3 {
    return Unavailable("the price service is down")
  }
  525
}

let policy = retry.exponential(200).tries(5).within(60_000)
let price = policy.run_with(fn(n) => ask_price(n))
print(price)                                     // 525
```

- **Only what is worth it is tried again**: by default failures of the kind `Unavailable`. A wrong password stays wrong, however often it's sent.
- **Every kind of pause**: the same, growing, Fibonacci, a list, or your own rule, spread by chance so that thousands of programs don't come back in the same instant.
- **It listens**: when a failure says how long to wait, as `Retry-After` does, that is the pause.
- **It doesn't make an outage worse**: a budget for the new tries of the whole program, and a breaker that stops asking for a while.
- **Your tests don't wait**: with `binx test --seed 1`, a pause of an hour takes no time.
- **It asks for no permission**, and works for anything that can fail, not only for the web.

Times are in milliseconds everywhere, except where a name says otherwise.

## Installing

```sh
binx add github.com/binx-packages/retry
```

It needs a BinX with `shared.number`.

## Contents

- [In one line](#in-one-line)
- [A policy](#a-policy)
- [Pauses](#pauses)
- [Chance](#chance)
- [Which failures](#which-failures)
- [What a failure says](#what-a-failure-says)
- [With http](#with-http)
- [Seeing what happens](#seeing-what-happens)
- [Until a value is good](#until-a-value-is-good)
- [A loop of your own](#a-loop-of-your-own)
- [A budget for the whole program](#a-budget-for-the-whole-program)
- [A breaker](#a-breaker)
- [In your tests](#in-your-tests)
- [Compared with Go, Rust and Laravel](#compared-with-go-rust-and-laravel)
- [Speed](#speed)
- [Limits](#limits)
- [Tests](#tests)

## In one line

```binx
fn save_order() -> Int! {
  1042
}

let id = retry.run(fn() => save_order())                  // 4 tries, about 0.2, 0.4 and 0.8 seconds between them
let same = retry.times(3, 100, fn() => save_order())      // 3 tries, 100 ms between them
print(id == same)                                         // true
```

You get what the function gave. When every try failed, you get the failure of the last one, with its kind, so a web handler still answers 503. After more than one try, `e.fields["tries"]` says how many there were.

## A policy

A policy says how to try again. It's a value: make it once, use it everywhere, from any number of processes.

```binx
let calls = retry.exponential(200)
  .tries(6)
  .longest(5_000)
  .within(60_000)
for ms in calls.pauses(5) {
  print(ms)                                      // 200, then 400, then 800, then 1600, then 3200
}
```

| Setting | Unless you say otherwise | |
|---|---|---|
| `tries(n)` | 4 | How many in all, the first one included |
| `forever()` | | No end, except by `within`, by a failure that isn't tried again, or when the process is stopped |
| `longest(ms)` | 30,000 | No pause is longer, chance included |
| `within(ms)` | no limit | No try starts later than this after the first one |
| `each_within(ms)` | no limit | The most for one try. It then stops, and counts as `Unavailable` |
| `patience(ms)` | 60,000 | The longest wait to accept from [a failure that names one](#what-a-failure-says) |

| To run it | |
|---|---|
| `p.run(fn() => ...)` | Runs the work until it works |
| `p.run_with(fn(n) => ...)` | The same, for work that wants the number of the try: 1, 2, 3, ... |
| `p.run_until(fn() => ..., fn(value) => ...)` | Until a value is [good](#until-a-value-is-good) |
| `p.start()` | For [a loop of your own](#a-loop-of-your-own) |

| To ask it | |
|---|---|
| `p.pause_after(tries, e)` | How long to wait after this failure, or `none` for no other try. For a queue that keeps the time of the next try |
| `p.pauses(n)` | The first `n` pauses, without their part by chance |

**Is it safe to do twice?** A request can arrive and only its answer get lost. Reading again changes nothing, but a payment sent twice may be paid twice. Try such work again only when the other side knows it's the same, for example by an `Idempotency-Key`.

**Put a policy in one place.** When a function with 4 tries calls another one with 4, a service that is down gets 16.

## Pauses

| | Pauses for 100 |
|---|---|
| `retry.exponential(ms)` | 100, 200, 400, 800, 1600, ... `factor(1.5)` makes them grow more slowly |
| `retry.fibonacci(ms)` | 100, 100, 200, 300, 500, ... |
| `retry.linear(ms)` | 100, 200, 300, 400, 500, ... |
| `retry.constant(ms)` | 100, 100, 100, ... |
| `retry.listed([100, 500, 2_000])` | These, and one try more than there are pauses. With more tries the last one repeats |
| `retry.computed(fn(tries, e) => ...)` | Your own rule: it gets how many tries failed, and the last failure |

`exponential` is right for most things: soon at first, for a hiccup, and then seldom, for an outage.

## Chance

When a service comes back after an outage, all who failed together would try again together. So a part of each pause is left to chance: `exponential`, `fibonacci` and `linear` wait between half of the pause and all of it. `constant`, `listed` and `computed` are exact until you ask.

| `jitter(...)` | Waits |
|---|---|
| `retry.Exact`, `"exact"` | The whole pause |
| `retry.Half`, `"half"` | From half of it to all of it |
| `retry.Full`, `"full"` | From nothing to all of it. It spreads the most |
| `retry.Around`, `"around"` | From half of it to one and a half times |
| `retry.Wandering`, `"wandering"` | From the first pause to three times the one before (Amazon calls it "decorrelated") |

`jitter_between(90, 110)` says it in percent, and `jitter_ms(50)` adds up to 50 ms less or more. No pause gets longer than `longest`, and at that limit they are still spread.

## Which failures

In BinX a failure has a kind. `Unavailable` means "something we depend on is down, try again later", and only that one is tried again. The others are given back at once.

```binx
fn take_seat(n: Int) -> String! {
  n == 1 ? Conflict("somebody else changed it") : "seat 12"
}

let p = retry.constant(10).on([retry.Unavailable, retry.Conflict])
print(p.run_with(fn(n) => take_seat(n)))         // seat 12
```

| | |
|---|---|
| `on([...])` | These kinds: `retry.Unavailable`, `Conflict`, `Failed`, `NotFound`, `Invalid`, `Unauthorized`, `Forbidden`. `Failed` is what `error("...")` gives |
| `on_any()` | All of them |
| `when(fn(e) => ...)` | Your own rule instead, for example by `e.message` |
| `tries_for(retry.Conflict, 2)` | Fewer tries for one kind. They count for all the tries too |

## What a failure says

The work can decide for itself, whatever the policy says:

```binx
fn pay() -> Int! {
  let charged: Int! = Unavailable("the bank says: card stolen")
  charged catch e {
    return retry.give_up(e)                      // no other try
  }
}

let paid = retry.run(fn() => pay()) catch e {
  print(e.message)                               // the bank says: card stolen
  return
}
print(paid)
```

- `retry.give_up(e)`: this failure isn't tried again.
- `retry.after(e, 5_000)`: this one is, whatever its kind, in 5 seconds.

The wait is in `e.fields["retry_ms"]`, so any package can name one without knowing this one: [limit](https://github.com/binx-packages/limit) does. With chance, the pause is up to a tenth longer than the named one, and never shorter. A wait longer than the policy's `patience` ends it at once, and the failure still says when to come back.

## With http

This package doesn't import `http`, because that counts as a permission to use the network. `retry.check_status` takes the status and the `Retry-After` header of an answer, and fails when it's worth another try:

```binx
import http

fn fetch(url: String) -> http.Response! {
  let policy = retry.exponential(200).tries(4).within(20_000)
  policy.run(fn() -> http.Response! {
    let r = http.get(url)?
    retry.check_status(r.code, r.header_of("retry-after") ?? "")?
    r
  })
}
```

| | |
|---|---|
| `retry.check_status(code, header)` | Fails with `Unavailable` for 408, 429, and 500 and above without 501. The failure has `status`, and the wait of the header. All others pass, 404 too |
| `retry.is_worth_it(code)` | Only says whether it's one of those |
| `retry.wait_of(header)` | `"120"` or `"Fri, 31 Dec 1999 23:59:59 GMT"` in milliseconds, or `none` |

`http` can do the simplest case alone: `http.retry(3, 500).get(url)` waits the same time before each try, and doesn't look at `Retry-After`.

## Seeing what happens

`notice` runs before each pause, for your logs:

```binx
let p = retry.listed([10, 20]).notice(fn(a) {
  print("{a.error.message}: {a.tries} of {a.of}, again in {a.pause_ms} ms")     // no answer: 1 of 3, again in 10 ms, then no answer: 2 of 3, again in 20 ms
})
let got = p.run_with(fn(n) -> Int! => n < 3 ? Unavailable("no answer") : n)
print(got)                                       // 3
```

It also has `a.elapsed_ms`, since the first try. Several can be given. `history()` puts what the earlier tries said into the message of the last failure.

## Until a value is good

Some work gives an answer that isn't the one you wait for yet, like the state of a payment:

```binx
fn state(n: Int) -> String! {
  n < 3 ? "pending" : "paid"
}

import shared

let asked = shared.number(0)
let last = retry.constant(10).tries(10).run_until(fn() => state(asked.add(1)), fn(s) => s == "paid")
print(last)                                      // paid
```

When there are no more tries, it gives the last value, good or not: look at it.

## A loop of your own

A program that keeps a connection open wants to start from the first pause again each time the connection worked:

```binx
fn keep_connected(connect: fn() -> Int!, serve: fn(Int)) -> ! {
  let policy = retry.exponential(500).forever()
  var course = policy.start()
  while true {
    match connect() {
      ok(connection) -> {
        course = policy.start()
        serve(connection)
      }
      err(e) -> course = course.again(e)?        // waits, or fails when it's over
    }
  }
}
```

`course.tries` says how many failed since `start`.

## A budget for the whole program

When a service slows down, each of a thousand processes tries four times, and the service gets four times its usual work at its worst moment. With a budget, the new tries stay a small part of the first ones:

```binx
let budget = retry.budget().percent(20)
let calls = retry.constant(1).tries(3).budget(budget)
let got = calls.run(fn() -> Int! => Unavailable("no answer")) catch 0
print(got, " ", budget.left())                   // 0 48
```

Make it once for each service, when the program starts, and give it to its policies. Every process counts in the same place.

| Setting | Unless you say otherwise | |
|---|---|---|
| `percent(n)` | 20 | So many new tries for 100 first ones |
| `at_once(n)` | 50 | How many it holds: these can come together |
| `per_minute(n)` | 60 | So many come back by themselves, for a program with few calls |

When it's empty, the failure is given back at once, with `e.fields["retry_budget"]` = `"empty"`. `left()` says how many there are. `earn()` and `spend()` are for loops without a policy.

## A breaker

A budget limits new tries. A breaker stops the first ones too: after 5 failures in a row it opens, and for 30 seconds every call fails at once without reaching the service. Nobody waits for something that is down, and it gets the quiet to start again. Then one call goes through to look, and if it works, the breaker closes.

```binx
let bank = retry.breaker().after_failures(2).rest(10_000)
let calls = retry.constant(1).tries(5).breaker(bank)

let got = calls.run(fn() -> Int! => Unavailable("no answer")) catch e {
  print(e.message)                               // the breaker is open: the service failed too often
  print(bank.state().text())                     // open
  return
}
print(got)
```

| Setting | Unless you say otherwise | |
|---|---|---|
| `after_failures(n)` | 5 | Opens after so many in a row. 0: never by this |
| `after_share(50, 20, 10_000)` | off | Opens when 50% of the calls failed in the last 10 seconds, of at least 20 |
| `rest(ms)` | 30,000 | How long it stays open |
| `probes(n)` | 1 | How many calls have to work before it closes, and how many may go in together then |
| `on([...])`, `when(fn(e) => ...)` | `Unavailable` | The failures that count. With the others the service did answer |
| `ignore(fn(e) => ...)` | | Failures that say nothing about the service |
| `notice(fn(was, now) => ...)` | | Runs when the state changes |

| To use it | |
|---|---|
| `b.run(fn() => ...)` | Without a policy. While it's open, fails with `Unavailable`, and `e.fields["retry_ms"]` says until when |
| `b.ask()` | For work that isn't one function: gives a pass, or fails. Then `pass.worked()` or `pass.failed(e)` |
| `b.state()` | `retry.Closed`, `retry.Open`, `retry.HalfOpen` |
| `b.failures_in_a_row()`, `b.recent()` | What it counted. `recent()` has the `calls` and `failures` that `after_share` looks at |
| `b.open()`, `b.close()` | By hand |

A policy asks its breaker before every try. Once it's open, the policy gives up at once and doesn't wait for the rest. Make one breaker for each service. Each setting makes a new breaker with its own counts, so say them all when you make it.

## In your tests

With `binx test --seed 1`, time is simulated: pauses pass at once, and chance is the same in each run. Nothing has to change in your program.

Without a seed, give a policy, a budget or a breaker your own clock: `policy.clock(now, sleep)`, where `now` gives milliseconds and `sleep` gets the pause, `budget.clock(now)` and `breaker.clock(now)`.

## Compared with Go, Rust and Laravel

| | retry | Go: backoff v5, retry-go, go-retry, retryablehttp | Rust: backon, backoff, tokio-retry | Laravel |
|---|---|---|---|---|
| Pauses: the same, growing, Fibonacci | yes | go-retry; the others without Fibonacci | backon, tokio-retry; backoff without Fibonacci | the same |
| Pauses: a list, your own rule | yes | your own | your own | yes |
| The most for tries, a pause, the total | yes | tries: all. A pause: all. The total: backoff, or a context | backon; the total also in backoff | tries |
| The most for one try | `each_within` | with a context that the work looks at | no | no |
| Kinds of chance | 5, or in percent or ms | go-retry has 3, retry-go 2, backoff 1 | 1 each | no |
| Which failures | by kind, or your rule | `Permanent`, `RetryIf`, `RetryableError` | `when`, `Error::permanent` | `$when` |
| Tries for one kind of failure | yes | retry-go | no | no |
| A wait that the failure names | yes | backoff, retryablehttp | backoff, `adjust` of backon | with your own rule |
| Reads `Retry-After` | seconds, and all 3 forms of dates | retryablehttp: seconds, and 1 form | no | no |
| A most for that wait | `patience` | no | `adjust` | no |
| Notice before each new try | yes | backoff, retry-go | backon, backoff | with your own rule |
| Until a value is good | yes | retryablehttp, for answers | no | no |
| Budget for all of the program | yes | no | no | no |
| Breaker | yes | gobreaker | in other crates | no |
| Says what the earlier tries said | `history()` | retry-go | no | no |
| Pauses in tests | simulated by BinX | `testing/synctest` | your own sleeper | `Sleep::fake()` |

If you come from there:

| There | Here |
|---|---|
| `retry(3, fn () => ..., 100)` | `retry.times(3, 100, fn() => ...)` |
| `retry([100, 500], fn () => ...)` | `retry.listed([100, 500]).run(fn() => ...)` |
| `backoff.Retry(ctx, op, backoff.WithMaxTries(5))` | `retry.exponential(500).factor(1.5).jitter(retry.Around).tries(5).run(op)` |
| `backoff.Permanent(err)`, `backoff.RetryAfter(5)` | `retry.give_up(e)`, `retry.after(e, 5_000)` |
| `retry.WithCappedDuration(d, b)`, `WithJitterPercent(10, b)` | `.longest(d)`, `.jitter_between(90, 110)` |
| `retry.UntilSucceeded()`, `retry.OnRetry(f)` | `.forever()`, `.notice(f)` |
| `f.retry(ExponentialBuilder::default()).when(w).notify(n).call()` | `retry.exponential(1_000).when(w).notice(n).run(f)` |
| `gobreaker.NewCircuitBreaker[T](settings)`, `cb.Execute(f)` | `retry.breaker()`, `b.run(f)` |

Stopping needs no context: when a process is stopped, its pause ends at once, and so does the try that `each_within` runs.

## Speed

What it costs besides the work and the pauses, on an Apple M1 with macOS. "Tuned" is `binx build --unchecked`. Four runs of each, taking turns, the best one kept: `bench/run.sh`. Other programs were running, on 8 cores (a load from 25 to 146), so expect some difference.

| ns for one | retry | retry (tuned) | Go: backoff | Go: go-retry | Go: retry-go | Rust: backon | Rust: backoff |
|---|---|---|---|---|---|---|---|
| work that works the first time | 48 | 49 | 103 | 6 | 101 | 3 | 54 |
| work that works the fourth time | 576 | 606 | 1,147 | 665 | 1,014 | 8 | - |
| the first time, with a budget | 60 | 62 | - | - | - | - | - |
| one pause, by chance | 135 | 122 | 9 | - | - | 21 | - |

| ns for one | retry | retry (tuned) | Go | Rust |
|---|---|---|---|---|
| a call through a breaker | 41 | 41 | 102 (gobreaker) | - |
| a `Retry-After` date | 535 | 539 | 190 (net/http) | 55 (httpdate) |

Go 1.25.4 has backoff 5.0.3, go-retry 0.7.0, retry-go 4.7.0 and gobreaker 2.4.0. Rust 1.100.1 has backon 1.7.1, backoff 0.4.0 and httpdate 1. tokio-retry only runs inside an async program, so it isn't here.

- **Work that works** costs half as much as with backoff and retry-go. go-retry and backon do nearly nothing then, and are 8 and 16 times as fast.
- **A failure costs about 170 ns**, less than in the Go packages. In BinX it's a text and a map of fields; in Rust the test's failure is one fixed text.
- **Working out a pause and reading a date are slower** than in Go and Rust. Both come right before a pause of thousands of times as long.

## Limits

- **Any kind of work can be tried again, but nothing is undone** before the next try. Give the whole step to `run`: a transaction, not one of its lines.
- **`within` doesn't cut a try that is running.** `each_within` does. It runs each try in a process of its own, so what the work gives is copied, and a request that already left isn't called back.
- **Budgets and breakers are for one program.** Several servers each have their own. gobreaker can share one through a store.
- **A breaker is one for a service, not one for each key.** For many, keep them in a Map.
- **A probe whose process crashes tells nobody.** Another one goes in after a rest.
- **`http` calls a wrong certificate `Unavailable`**, so it's tried again though it can't help. `when` can look at the message.
- **Pauses are whole milliseconds, and a year at most.**

## Tests

`./test.sh` runs the tests with a simulated clock and requires every line of the package to run. Some of what they do:

- **Go's packages**: 1,000 rows of 20 pauses against backoff, go-retry and retryablehttp, all statuses from 0 to 999, 3,000 `Retry-After` dates against `net/http`, half of them damaged, and 300 stories of 60 steps against gobreaker.
- **Chance**: 2,000 pauses of each kind, to see that they stay within their limits and reach both ends.
- **Many processes at once** on one budget and on one breaker, in many different orders (`--seeds`).
- **Random headers**, 20,000 in each run, to see that nothing a server writes stops the program or makes it wait for more than a year.

## License

[Apache License, Version 2.0](LICENSE). [NOTICE](NOTICE) names what was made from the work of others.
