// Reacher - Email Verification
// Copyright (C) 2018-2023 Reacher

// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.

// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.

// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <https://www.gnu.org/licenses/>.

use serde::Serialize;
use std::convert::TryFrom;

/// Wrapper for serde json value to convert
/// into a csv response
#[derive(Debug)]
pub struct CsvWrapper(pub serde_json::Value);

/// Simplified output of `CheckEmailOutput` struct
/// for csv fields.
#[derive(Debug, Serialize)]
pub struct CsvResponse {
	input: String,
	is_reachable: String,
	#[serde(rename = "misc.is_disposable")]
	misc_is_disposable: bool,
	#[serde(rename = "misc.is_role_account")]
	misc_is_role_account: bool,
	#[serde(rename = "misc.gravatar_url")]
	misc_gravatar_url: Option<String>,
	#[serde(rename = "mx.accepts_mail")]
	mx_accepts_mail: bool,
	#[serde(rename = "smtp.can_connect")]
	smtp_can_connect: bool,
	#[serde(rename = "smtp.has_full_inbox")]
	smtp_has_full_inbox: bool,
	#[serde(rename = "smtp.is_catch_all")]
	smtp_is_catch_all: bool,
	#[serde(rename = "smtp.is_deliverable")]
	smtp_is_deliverable: bool,
	#[serde(rename = "smtp.is_disabled")]
	smtp_is_disabled: bool,
	#[serde(rename = "syntax.is_valid_syntax")]
	syntax_is_valid_syntax: bool,
	#[serde(rename = "syntax.domain")]
	syntax_domain: String,
	#[serde(rename = "syntax.username")]
	syntax_username: String,
	error: Option<String>,
}

impl TryFrom<CsvWrapper> for CsvResponse {
	type Error = &'static str;

	fn try_from(value: CsvWrapper) -> Result<Self, Self::Error> {
		// We only read the fields that are actually present in the JSON value,
		// defaulting anything that is missing. This is important because when
		// the verification of a component (misc/mx/smtp) errors out, that field
		// is serialized as an `{ "error": ... }` object instead of the full
		// details object (see the custom `Serialize` impl of `CheckEmailOutput`
		// in the `check-if-email-exists` crate). Eagerly requiring every nested
		// field would make those (very common) errored results fail to convert
		// to CSV, even though they are returned fine as JSON.
		let mut input = String::default();
		let mut is_reachable = String::default();
		let mut misc_is_disposable = false;
		let mut misc_is_role_account = false;
		let mut misc_gravatar_url = None;
		let mut mx_accepts_mail = false;
		let mut smtp_can_connect = false;
		let mut smtp_has_full_inbox = false;
		let mut smtp_is_catch_all = false;
		let mut smtp_is_deliverable = false;
		let mut smtp_is_disabled = false;
		let mut syntax_is_valid_syntax = false;
		let mut syntax_domain = String::default();
		let mut syntax_username = String::default();
		let mut error = None;

		let top_level = value
			.0
			.as_object()
			.ok_or("Failed to find top level object")?;

		for (key, val) in top_level {
			match key.as_str() {
				"input" => {
					if let Some(s) = val.as_str() {
						input = s.to_string();
					}
				}
				"is_reachable" => {
					if let Some(s) = val.as_str() {
						is_reachable = s.to_string();
					}
				}
				"misc" => {
					if let Some(misc) = val.as_object() {
						for (key, val) in misc {
							match key.as_str() {
								// When the misc check errored, surface the error
								// in the dedicated `error` column.
								"error" => error = Some(val.to_string()),
								"is_disposable" => {
									misc_is_disposable = val.as_bool().unwrap_or(false)
								}
								"is_role_account" => {
									misc_is_role_account = val.as_bool().unwrap_or(false)
								}
								"gravatar_url" => {
									misc_gravatar_url = val.as_str().map(|s| s.to_string())
								}
								_ => {}
							}
						}
					}
				}
				"mx" => {
					if let Some(mx) = val.as_object() {
						for (key, val) in mx {
							match key.as_str() {
								"error" => error = Some(val.to_string()),
								"accepts_email" => {
									mx_accepts_mail = val.as_bool().unwrap_or(false)
								}
								_ => {}
							}
						}
					}
				}
				"smtp" => {
					if let Some(smtp) = val.as_object() {
						for (key, val) in smtp {
							match key.as_str() {
								"error" => error = Some(val.to_string()),
								"can_connect_smtp" => {
									smtp_can_connect = val.as_bool().unwrap_or(false)
								}
								"has_full_inbox" => {
									smtp_has_full_inbox = val.as_bool().unwrap_or(false)
								}
								"is_catch_all" => {
									smtp_is_catch_all = val.as_bool().unwrap_or(false)
								}
								"is_deliverable" => {
									smtp_is_deliverable = val.as_bool().unwrap_or(false)
								}
								"is_disabled" => {
									smtp_is_disabled = val.as_bool().unwrap_or(false)
								}
								_ => {}
							}
						}
					}
				}
				"syntax" => {
					if let Some(syntax) = val.as_object() {
						for (key, val) in syntax {
							match key.as_str() {
								"error" => error = Some(val.to_string()),
								"is_valid_syntax" => {
									syntax_is_valid_syntax = val.as_bool().unwrap_or(false)
								}
								"domain" => {
									if let Some(s) = val.as_str() {
										syntax_domain = s.to_string();
									}
								}
								"username" => {
									if let Some(s) = val.as_str() {
										syntax_username = s.to_string();
									}
								}
								_ => {}
							}
						}
					}
				}
				// Ignore any other (e.g. `debug`) or unknown fields.
				_ => {}
			}
		}

		Ok(CsvResponse {
			input,
			is_reachable,
			misc_is_disposable,
			misc_is_role_account,
			misc_gravatar_url,
			mx_accepts_mail,
			smtp_can_connect,
			smtp_has_full_inbox,
			smtp_is_catch_all,
			smtp_is_deliverable,
			smtp_is_disabled,
			syntax_is_valid_syntax,
			syntax_domain,
			syntax_username,
			error,
		})
	}
}

#[cfg(test)]
mod tests {
	use super::{CsvResponse, CsvWrapper};
	use serde_json::json;
	use std::convert::TryInto;

	// Regression test for the reported bug: a bulk result whose SMTP (and MX)
	// verification errored serializes those fields as an `{ "error": ... }`
	// object instead of the full details object. Such results are returned
	// fine as JSON, but used to make the CSV download fail with a 500
	// "<field> should be a boolean" error. The conversion must now succeed.
	#[test]
	fn should_convert_result_with_smtp_and_mx_errors() {
		let value = json!({
			"input": "foo@bar.com",
			"is_reachable": "unknown",
			"misc": {
				"is_disposable": false,
				"is_role_account": false,
				"gravatar_url": null
			},
			"mx": {
				"error": { "type": "Io", "message": "no MX records found" }
			},
			"smtp": {
				"error": {
					"type": "AsyncSmtpError",
					"message": "transient: blacklist"
				},
				"description": "IpBlacklisted"
			},
			"syntax": {
				"address": "foo@bar.com",
				"domain": "bar.com",
				"is_valid_syntax": true,
				"username": "foo"
			},
			"debug": { "smtp": {} }
		});

		let csv: CsvResponse = CsvWrapper(value)
			.try_into()
			.expect("CSV conversion must succeed even when smtp/mx errored");

		assert_eq!(csv.input, "foo@bar.com");
		assert_eq!(csv.is_reachable, "unknown");
		// Fields that are absent because the component errored fall back to
		// their default instead of aborting the whole conversion.
		assert!(!csv.smtp_can_connect);
		assert!(!csv.smtp_is_deliverable);
		assert!(!csv.mx_accepts_mail);
		// The nested error is surfaced in the dedicated `error` column.
		assert!(csv.error.is_some());
		// Always-present fields are still parsed correctly.
		assert_eq!(csv.syntax_domain, "bar.com");
		assert_eq!(csv.syntax_username, "foo");
		assert!(csv.syntax_is_valid_syntax);
	}

	// A fully-successful result must still convert with every value populated.
	#[test]
	fn should_convert_fully_successful_result() {
		let value = json!({
			"input": "foo@bar.com",
			"is_reachable": "safe",
			"misc": {
				"is_disposable": false,
				"is_role_account": true,
				"gravatar_url": "https://example.com/avatar"
			},
			"mx": {
				"accepts_email": true,
				"records": ["mx.bar.com"]
			},
			"smtp": {
				"can_connect_smtp": true,
				"has_full_inbox": false,
				"is_catch_all": false,
				"is_deliverable": true,
				"is_disabled": false
			},
			"syntax": {
				"address": "foo@bar.com",
				"domain": "bar.com",
				"is_valid_syntax": true,
				"username": "foo"
			}
		});

		let csv: CsvResponse = CsvWrapper(value)
			.try_into()
			.expect("CSV conversion of a successful result failed");

		assert!(csv.mx_accepts_mail);
		assert!(csv.smtp_can_connect);
		assert!(csv.smtp_is_deliverable);
		assert!(csv.misc_is_role_account);
		assert_eq!(
			csv.misc_gravatar_url.as_deref(),
			Some("https://example.com/avatar")
		);
		assert!(csv.error.is_none());
	}

	// Guard the exact CSV column names and their order so the download stays
	// backwards-compatible with existing consumers.
	#[test]
	fn csv_header_columns_stay_compatible() {
		let value = json!({
			"input": "foo@bar.com",
			"is_reachable": "safe",
			"misc": { "is_disposable": false, "is_role_account": false, "gravatar_url": null },
			"mx": { "accepts_email": true },
			"smtp": {
				"can_connect_smtp": true,
				"has_full_inbox": false,
				"is_catch_all": false,
				"is_deliverable": true,
				"is_disabled": false
			},
			"syntax": { "domain": "bar.com", "is_valid_syntax": true, "username": "foo" }
		});

		let csv: CsvResponse = CsvWrapper(value).try_into().unwrap();
		let mut wtr = csv::WriterBuilder::new()
			.has_headers(true)
			.from_writer(vec![]);
		wtr.serialize(csv).unwrap();
		let data = String::from_utf8(wtr.into_inner().unwrap()).unwrap();
		let header = data.lines().next().unwrap();

		assert_eq!(
			header,
			"input,is_reachable,\
			 misc.is_disposable,misc.is_role_account,misc.gravatar_url,\
			 mx.accepts_mail,\
			 smtp.can_connect,smtp.has_full_inbox,smtp.is_catch_all,smtp.is_deliverable,smtp.is_disabled,\
			 syntax.is_valid_syntax,syntax.domain,syntax.username,\
			 error"
		);
	}
}
