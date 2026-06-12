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
		let top_level = value
			.0
			.as_object()
			.ok_or("Failed to find top level object")?;

		let input = top_level
			.get("input")
			.and_then(|v| v.as_str())
			.ok_or("input should be a string")?
			.to_string();
		let is_reachable = top_level
			.get("is_reachable")
			.and_then(|v| v.as_str())
			.ok_or("is_reachable should be a string")?
			.to_string();

		let misc = top_level
			.get("misc")
			.and_then(|v| v.as_object())
			.ok_or("misc field should be an object")?;
		let misc_is_disposable = misc
			.get("is_disposable")
			.and_then(|v| v.as_bool())
			.ok_or("is_disposable should be a boolean")?;
		let misc_is_role_account = misc
			.get("is_role_account")
			.and_then(|v| v.as_bool())
			.ok_or("is_role_account should be a boolean")?;
		let misc_gravatar_url = misc
			.get("gravatar_url")
			.and_then(|v| v.as_str())
			.map(|s| s.to_string());

		let mx = top_level
			.get("mx")
			.and_then(|v| v.as_object())
			.ok_or("mx field should be an object")?;
		let mx_accepts_mail = mx
			.get("accepts_mail")
			.and_then(|v| v.as_bool())
			.ok_or("accepts_mail should be a boolean")?;

		let smtp = top_level
			.get("smtp")
			.and_then(|v| v.as_object())
			.ok_or("smtp field should be an object")?;
		let smtp_can_connect = smtp
			.get("can_connect_smtp")
			.and_then(|v| v.as_bool())
			.ok_or("can_connect_smtp should be a boolean")?;
		let smtp_has_full_inbox = smtp
			.get("has_full_inbox")
			.and_then(|v| v.as_bool())
			.ok_or("has_full_inbox should be a boolean")?;
		let smtp_is_catch_all = smtp
			.get("is_catch_all")
			.and_then(|v| v.as_bool())
			.ok_or("is_catch_all should be a boolean")?;
		let smtp_is_deliverable = smtp
			.get("is_deliverable")
			.and_then(|v| v.as_bool())
			.ok_or("is_deliverable should be a boolean")?;
		let smtp_is_disabled = smtp
			.get("is_disabled")
			.and_then(|v| v.as_bool())
			.ok_or("is_disabled should be a boolean")?;

		let syntax = top_level
			.get("syntax")
			.and_then(|v| v.as_object())
			.ok_or("syntax field should be an object")?;
		let syntax_is_valid_syntax = syntax
			.get("is_valid_syntax")
			.and_then(|v| v.as_bool())
			.ok_or("is_valid_syntax should be a boolean")?;
		let syntax_domain = syntax
			.get("domain")
			.and_then(|v| v.as_str())
			.ok_or("domain should be a string")?
			.to_string();
		let syntax_username = syntax
			.get("username")
			.and_then(|v| v.as_str())
			.ok_or("username should be a string")?
			.to_string();

		let error = top_level.get("error").map(|v| v.to_string());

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
	use super::*;
	use serde_json::json;
	use std::convert::TryInto;

	/// Regression test: the JSON stored in the DB uses the field name
	/// produced by `MxDetails::serialize()`, which is `"accepts_mail"`
	/// (not `"accepts_email"`).  A previous version of the CSV converter
	/// looked for the wrong key, causing every CSV download to fail with
	/// a parse error.
	#[test]
	fn test_csv_response_from_real_check_email_output_json() {
		// This mirrors the exact JSON shape produced by
		// `serde_json::to_value(CheckEmailOutput)` and stored in
		// `v1_task_result.result`.
		let json = json!({
			"input": "user@example.com",
			"is_reachable": "safe",
			"misc": {
				"is_disposable": false,
				"is_role_account": false,
				"is_b2c": false,
				"gravatar_url": null,
				"haveibeenpwned": null
			},
			"mx": {
				"accepts_mail": true,
				"records": ["mx.example.com."]
			},
			"smtp": {
				"can_connect_smtp": true,
				"has_full_inbox": false,
				"is_catch_all": false,
				"is_deliverable": true,
				"is_disabled": false
			},
			"syntax": {
				"address": "user@example.com",
				"domain": "example.com",
				"is_valid_syntax": true,
				"username": "user",
				"normalized_email": null,
				"suggestion": null
			},
			"debug": {
				"start_time": null,
				"duration": null
			}
		});

		let result: Result<CsvResponse, _> = CsvWrapper(json).try_into();
		assert!(result.is_ok(), "CSV conversion failed: {:?}", result.err());

		let csv = result.unwrap();
		assert_eq!(csv.input, "user@example.com");
		assert_eq!(csv.is_reachable, "safe");
		assert!(csv.mx_accepts_mail);
		assert!(csv.smtp_can_connect);
		assert!(csv.smtp_is_deliverable);
		assert!(!csv.smtp_is_disabled);
		assert!(!csv.smtp_has_full_inbox);
		assert!(!csv.smtp_is_catch_all);
		assert!(csv.syntax_is_valid_syntax);
		assert_eq!(csv.syntax_domain, "example.com");
		assert_eq!(csv.syntax_username, "user");
		assert!(!csv.misc_is_disposable);
		assert!(!csv.misc_is_role_account);
		assert!(csv.misc_gravatar_url.is_none());
		assert!(csv.error.is_none());
	}

	#[test]
	fn test_csv_response_mx_accepts_mail_false() {
		let json = json!({
			"input": "nobody@invalid.test",
			"is_reachable": "invalid",
			"misc": {
				"is_disposable": false,
				"is_role_account": false,
				"is_b2c": false,
				"gravatar_url": null
			},
			"mx": {
				"accepts_mail": false,
				"records": []
			},
			"smtp": {
				"can_connect_smtp": false,
				"has_full_inbox": false,
				"is_catch_all": false,
				"is_deliverable": false,
				"is_disabled": false
			},
			"syntax": {
				"domain": "invalid.test",
				"is_valid_syntax": true,
				"username": "nobody"
			}
		});

		let csv: CsvResponse = CsvWrapper(json).try_into().unwrap();
		assert!(!csv.mx_accepts_mail);
	}

	#[test]
	fn test_csv_response_with_error_fields() {
		// When misc/mx/smtp are Err, CheckEmailOutput serializes them as
		// `{"error": ..., "description": ...}` objects.  The CSV helper
		// should still handle the top-level "error" gracefully.
		let json = json!({
			"input": "bad@",
			"is_reachable": "invalid",
			"misc": {"error": {"type": "SyntaxError", "message": "bad email"}},
			"mx": {"error": {"type": "NoMx", "message": "no MX records"}},
			"smtp": {"error": {"type": "SmtpError", "message": "timeout"}, "description": "timeout"},
			"syntax": {
				"domain": "",
				"is_valid_syntax": false,
				"username": ""
			},
			"error": "some top-level error"
		});

		let result: Result<CsvResponse, _> = CsvWrapper(json).try_into();
		// misc, mx, smtp are error objects (not MiscDetails/MxDetails/SmtpDetails),
		// so extracting typed fields from them will fail.
		// This is expected: rows with errors can't be fully converted.
		assert!(result.is_err());
	}
}
