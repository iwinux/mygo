//! The implementation of package echo in Rust: plain calls, a callback
//! into Go, an object with a method, a stream and an error.

mod mygo;

use mygo::*;
use std::sync::atomic::{AtomicI64, Ordering};
use std::sync::Arc;

pub fn make_echo() -> Result<Arc<dyn Echo>, Error> {
    Ok(Arc::new(Echoer))
}

struct Echoer;

impl Echo for Echoer {
    fn add(&self, a: i64, b: i64) -> i64 {
        a + b
    }

    fn each(&self, words: Vec<String>, f: Arc<dyn Fn(String, i64) + Send + Sync>) -> i64 {
        for (i, word) in words.iter().enumerate() {
            f(word.clone(), i as i64);
        }
        words.len() as i64
    }

    fn ask(&self, ns: Vec<i64>, f: Arc<dyn Fn(i64) -> Result<i64, Error> + Send + Sync>) -> Result<i64, Error> {
        let mut sum = 0;
        for n in ns {
            sum += f(n)?;
        }
        Ok(sum)
    }

    fn counter(&self, n: i64) -> Result<Arc<dyn Counter>, Error> {
        Ok(Arc::new(Counting(AtomicI64::new(n))))
    }

    fn count(&self, _ctx: &Context, n: i64, fail: i64) -> Stream<Result<i64, Error>> {
        let mut i = 0;
        stream_of(std::iter::from_fn(move || {
            if i >= n {
                return None;
            }
            let v = i;
            i += 1;
            if v == fail {
                return Some(Err(EchoError::Named.into()));
            }
            Some(Ok(v))
        }))
    }

    fn fail(&self, name: String) -> Result<(), Error> {
        match name.as_str() {
            "" => Ok(()),
            "named" => Err(EchoError::Named.into()),
            "unsupported" => Err(Error::Unsupported),
            _ => Err(Error::Other {
                domain: "EchoDomain".into(),
                number: 7,
                message: name,
            }),
        }
    }

    fn from_relay(&self, v: relay::Value) -> i64 {
        v.n + 1
    }

    fn on_ui_thread(&self) -> bool {
        on_ui_thread()
    }
}

// on_ui_thread reports whether this is Android's UI thread, the process's
// main thread: bionic's gettid is the pid there.
#[cfg(target_os = "android")]
fn on_ui_thread() -> bool {
    unsafe extern "C" {
        fn gettid() -> i32;
        fn getpid() -> i32;
    }
    unsafe { gettid() == getpid() }
}

#[cfg(not(target_os = "android"))]
fn on_ui_thread() -> bool {
    true
}

struct Counting(AtomicI64);

impl Counter for Counting {
    fn close(&self) -> Result<(), Error> {
        Ok(())
    }

    fn next(&self) -> i64 {
        self.0.fetch_add(1, Ordering::SeqCst)
    }
}
