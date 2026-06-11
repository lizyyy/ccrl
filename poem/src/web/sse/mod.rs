//! Server-Sent Events (SSE) types.

mod event;
mod response;

pub use event::Event;
pub use response::SSE;

#[cfg(test)]
mod tests {
    use std::time::Duration;

    use tokio::{io::AsyncReadExt, time::Instant};

    use super::*;
    use crate::IntoResponse;

    #[tokio::test]
    async fn sse() {
        let sse = SSE::new(futures_util::stream::iter(
            vec![1, 2, 3, 4, 5].into_iter().map(|value| {
                if value == 3 {
                    Event::message(value.to_string()).id("a").event_type("tt")
                } else if value == 4 {
                    Event::message(value.to_string())
                        .id("b")
                        .event_type("message")
                } else {
                    Event::message(value.to_string())
                }
            }),
        ));
        let resp = sse.into_response();

        assert_eq!(resp.content_type(), Some("text/event-stream"));
        let data = resp.into_body().into_string().await.unwrap();
        assert_eq!(
            data,
            concat!(
                "data: 1\n\n",
                "data: 2\n\n",
                "id: a\nevent: tt\ndata: 3\n\n",
                "id: b\ndata: 4\n\n",
                "data: 5\n\n",
            ),
        );
    }

    #[tokio::test]
    async fn sse_multiline_data() {
        // Data with embedded empty lines and a trailing newline must be
        // preserved exactly so that the browser-side EventSource (or any
        // spec-compliant decoder such as sse-codec) reassembles the
        // original payload.
        //
        // The client joins all `data:` field values with '\n' and strips
        // exactly one trailing '\n' before dispatching, so:
        //   "hello"     → 1 field   → buffer "hello\n"    → strip → "hello"
        //   "hello\n"   → 2 fields  → buffer "hello\n\n"  → strip → "hello\n"
        //   "a\n\nb"    → 3 fields  → buffer "a\n\nb\n"   → strip → "a\n\nb"
        let cases: &[(&str, &str)] = &[
            // Simple single-line data.
            ("hello", "data: hello\n\n"),
            // Trailing newline must not be swallowed (was the original bug).
            ("hello\n", "data: hello\ndata: \n\n"),
            // Embedded empty line.
            ("a\n\nb", "data: a\ndata: \ndata: b\n\n"),
            // Two trailing newlines → two embedded blank lines preserved.
            (
                "line1\nline2\n\n",
                "data: line1\ndata: line2\ndata: \ndata: \n\n",
            ),
            // Only a newline.
            ("\n", "data: \ndata: \n\n"),
            // Empty data: still emits one (empty) `data:` field.
            ("", "data: \n\n"),
        ];

        for &(input, expected) in cases {
            let event = Event::message(input);
            assert_eq!(
                event.to_string(),
                expected,
                "mismatch for data = {:?}",
                input,
            );
        }
    }

    #[tokio::test]
    async fn keep_alive() {
        let sse = SSE::new(futures_util::stream::pending()).keep_alive(Duration::from_secs(1));
        let resp = sse.into_response();
        let mut body = resp.into_body().into_async_read();
        let mut s = Instant::now();

        for _ in 0..3 {
            let mut buf = [0; 16];
            assert_eq!(body.read(&mut buf).await.unwrap(), 3);
            assert_eq!(&buf[..3], b":\n\n");

            let now = Instant::now();
            let interval = now - s;
            assert!(interval >= Duration::from_millis(900) && interval < Duration::from_secs(2));
            s = now;
        }
    }
}
