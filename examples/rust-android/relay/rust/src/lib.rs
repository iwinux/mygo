//! The implementation of package relay in Rust: values that cross to the
//! echo module.

mod mygo;

use mygo::*;
use std::sync::Arc;

pub fn make_relay() -> Result<Arc<dyn Relay>, Error> {
    Ok(Arc::new(Relayer))
}

struct Relayer;

impl Relay for Relayer {
    fn value(&self, name: String, n: i64) -> Value {
        Value { name, n }
    }
}
