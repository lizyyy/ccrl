use std::fmt::{self, Display, Formatter};

/// An "event", either an incoming message or some meta-action that needs to be
/// applied to the stream.
#[derive(Debug, Clone, Eq, PartialEq)]
#[cfg_attr(docsrs, doc(cfg(feature = "sse")))]
pub enum Event {
    /// An incoming message.
    Message {
        /// The ID of this event.
        ///
        /// See also the [Server-Sent Events spec](https://html.spec.whatwg.org/multipage/server-sent-events.html#concept-event-stream-last-event-id).
        id: String,
        /// The event type. Defaults to "message" if no event name is provided.
        event: String,
        /// The data for this event.
        data: String,
    },
    /// Set the _reconnection time_.
    ///
    /// See also the [Server-Sent Events spec](https://html.spec.whatwg.org/multipage/server-sent-events.html#concept-event-stream-reconnection-time).
    Retry {
        /// The new reconnection time in milliseconds.
        retry: u64,
    },
}

impl Display for Event {
    fn fmt(&self, f: &mut Formatter<'_>) -> fmt::Result {
        match self {
            Event::Message { id, event, data } => {
                if !id.is_empty() {
                    writeln!(f, "id: {}", id)?;
                }
                if !event.is_empty() && event != "message" {
                    writeln!(f, "event: {}", event)?;
                }
                // Split on `\n` rather than using `str::lines()`, which drops a
                // trailing newline and a trailing empty line. Each segment is
                // emitted as its own `data:` field so that empty lines and
                // trailing newlines in `data` are preserved on the client side.
                for line in data.split('\n') {
                    writeln!(f, "data: {line}")?;
                }
                writeln!(f)?;
                Ok(())
            }
            Event::Retry { retry } => {
                writeln!(f, "retry: {retry}")?;
                writeln!(f)
            }
        }
    }
}

impl Event {
    /// Create a server-sent event message.
    #[must_use]
    pub fn message(data: impl Into<String>) -> Self {
        Event::Message {
            id: String::new(),
            event: String::new(),
            data: data.into(),
        }
    }

    /// Set the id of the message. If the event is not a message type, there
    /// will be no effect.
    #[must_use]
    pub fn id(mut self, id: impl Into<String>) -> Self {
        if let Event::Message { id: msg_id, .. } = &mut self {
            *msg_id = id.into();
        }
        self
    }

    /// Set the event type of the message. If the event is not a message type,
    /// there will be no effect.
    #[must_use]
    pub fn event_type(mut self, event: impl Into<String>) -> Self {
        if let Event::Message {
            event: msg_event, ..
        } = &mut self
        {
            *msg_event = event.into();
        }
        self
    }

    /// Create a message that configures the retry timeout.
    #[must_use]
    pub fn retry(time: u64) -> Self {
        Event::Retry { retry: time }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn single_line() {
        assert_eq!(Event::message("hello").to_string(), "data: hello\n\n");
    }

    #[test]
    fn multiple_lines() {
        assert_eq!(
            Event::message("line1\nline2").to_string(),
            "data: line1\ndata: line2\n\n"
        );
    }

    // A trailing newline must be preserved: it represents a final empty line in
    // the data. `str::lines()` used to drop it, so the client received one line
    // fewer than the original data.
    #[test]
    fn trailing_newline() {
        assert_eq!(
            Event::message("hello\n").to_string(),
            "data: hello\ndata: \n\n"
        );
    }

    #[test]
    fn empty_line_in_middle() {
        assert_eq!(
            Event::message("a\n\nb").to_string(),
            "data: a\ndata: \ndata: b\n\n"
        );
    }

    // Multiple trailing newlines (i.e. trailing empty lines) must all be
    // preserved, each as its own `data:` field.
    #[test]
    fn trailing_empty_lines() {
        assert_eq!(
            Event::message("a\n\n").to_string(),
            "data: a\ndata: \ndata: \n\n"
        );
    }

    // The `id` and `event` fields keep their existing format alongside
    // multi-line data.
    #[test]
    fn with_id_and_event_type() {
        assert_eq!(
            Event::message("data\nwith\nlines")
                .id("42")
                .event_type("update")
                .to_string(),
            "id: 42\nevent: update\ndata: data\ndata: with\ndata: lines\n\n"
        );
    }

    #[test]
    fn empty_data() {
        assert_eq!(Event::message("").to_string(), "data: \n\n");
    }

    #[test]
    fn retry() {
        assert_eq!(Event::retry(3000).to_string(), "retry: 3000\n\n");
    }
}
