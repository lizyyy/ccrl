// The OpenAPI document in `dashboard::api` is a single large `serde_json::json!`
// literal whose expansion exceeds the default macro recursion limit (128).
#![recursion_limit = "256"]

pub mod audit;
pub mod config;
pub mod control;
pub mod core;
pub mod dashboard;
pub mod db;
pub mod edge;
pub mod error;
pub mod net;
pub mod tls;
