// The same work as bench/speed.bx, with backon and backoff. tokio-retry needs an
// async runtime, and neither has a breaker.
use backon::{BackoffBuilder, BlockingRetryable, ConstantBuilder, ExponentialBuilder};
use std::hint::black_box;
use std::time::{Duration, Instant, SystemTime};

const CALLS: usize = 200_000;

#[inline(never)]
fn work(n: usize, good: usize) -> Result<usize, &'static str> {
    if black_box(n) < good { Err("down") } else { Ok(n) }
}

fn show(name: &str, mut f: impl FnMut() -> usize) {
    let mut best = u128::MAX;
    let mut sum = 0;
    for _ in 0..15 {
        let start = Instant::now();
        sum = black_box(f());
        best = best.min(start.elapsed().as_nanos());
    }
    println!("{name}\t{:.1}\t{sum}", best as f64 / CALLS as f64);
}

fn with_backon<B: BackoffBuilder + Copy>(good: usize, b: B) -> usize {
    (0..CALLS)
        .map(|_| {
            let mut n = 0;
            (|| {
                n += 1;
                work(n, good)
            })
            .retry(b)
            .sleep(|d: Duration| assert!(d.is_zero()))
            .call()
            .unwrap()
        })
        .sum()
}

fn main() {
    let exp = ExponentialBuilder::default().with_jitter().with_max_times(4);
    show("works the first time", || with_backon(1, exp));
    show("works the first time (backoff)", || {
        (0..CALLS)
            .map(|_| {
                let mut n = 0;
                backoff::retry(backoff::ExponentialBackoff::default(), || {
                    n += 1;
                    Ok(work(n, 1)?)
                })
                .unwrap()
            })
            .sum()
    });
    let zero = ConstantBuilder::default().with_delay(Duration::ZERO).with_max_times(4);
    show("works the fourth time, without pauses", || with_backon(4, zero));
    show("one pause of ten, by chance", || {
        let mut bad = 0;
        for _ in 0..CALLS / 10 {
            let b = ExponentialBuilder::default().with_min_delay(Duration::from_millis(100)).with_jitter().with_max_times(10).build();
            bad += b.filter(|d| *d < Duration::from_millis(50) || *d > Duration::from_secs(120)).count();
        }
        bad
    });
    show("a Retry-After date", || {
        (0..CALLS)
            .map(|_| {
                let at = httpdate::parse_http_date(black_box("Fri, 31 Dec 1999 23:59:59 GMT")).unwrap();
                at.duration_since(SystemTime::now()).map_or(0, |d| d.as_millis() as usize)
            })
            .sum()
    });
}
