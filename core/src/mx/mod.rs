// check-if-email-exists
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

use crate::syntax::SyntaxDetails;
use crate::util::ser_with_display::ser_with_display;
use hickory_resolver::error::{ResolveError, ResolveErrorKind};
use hickory_resolver::lookup::MxLookup;
use hickory_resolver::system_conf::read_system_conf;
use hickory_resolver::TokioAsyncResolver;
use serde::{ser::SerializeMap, Serialize, Serializer};
use std::io;
use thiserror::Error;

/// Details about the MX lookup.
#[derive(Debug)]
pub struct MxDetails {
	/// MX lookup of this DNS.
	pub lookup: Result<MxLookup, ResolveError>,
}

impl Default for MxDetails {
	fn default() -> Self {
		MxDetails {
			lookup: Err(ResolveError::from("Skipped")),
		}
	}
}

impl From<MxLookup> for MxDetails {
	fn from(lookup: MxLookup) -> Self {
		MxDetails { lookup: Ok(lookup) }
	}
}

impl Serialize for MxDetails {
	fn serialize<S>(&self, serializer: S) -> Result<S::Ok, S::Error>
	where
		S: Serializer,
	{
		let records: Vec<String> = self
			.lookup
			.as_ref()
			.map(|lookup| {
				lookup
					.iter()
					.map(|host| host.exchange().to_string())
					.collect::<Vec<_>>()
			})
			.unwrap_or_else(|_| Vec::new()); // In case of a resolve error, we don't serialize the error.

		let mut map = serializer.serialize_map(Some(2))?;
		map.serialize_entry("accepts_mail", &!records.is_empty())?;
		map.serialize_entry("records", &records)?;
		map.end()
	}
}

/// Errors that can happen on MX lookups.
#[derive(Debug, Error, Serialize)]
#[serde(tag = "type", content = "message")]
pub enum MxError {
	/// Error with IO.
	#[serde(serialize_with = "ser_with_display")]
	#[error("IO error: {0}")]
	IoError(io::Error),
	/// Error while resolving MX lookups.
	#[serde(serialize_with = "ser_with_display")]
	#[error("Resolve error: {0}")]
	ResolveError(Box<ResolveError>),
}

impl From<io::Error> for MxError {
	fn from(e: io::Error) -> Self {
		MxError::IoError(e)
	}
}

impl From<ResolveError> for MxError {
	fn from(e: ResolveError) -> Self {
		MxError::ResolveError(Box::new(e))
	}
}

/// Make a MX lookup.
pub async fn check_mx(syntax: &SyntaxDetails) -> Result<MxDetails, MxError> {
	// Construct a new Resolver with default configuration options
	let (config, opts) = read_system_conf()?;
	let resolver = TokioAsyncResolver::tokio(config, opts);

	match resolver.mx_lookup(&syntax.domain).await {
		Ok(lookup) => Ok(MxDetails::from(lookup)),
		Err(err) => match err.kind() {
			// Prefer to return an empty MX lookup if there are no records.
			ResolveErrorKind::NoRecordsFound { .. } => Ok(MxDetails { lookup: Err(err) }),
			_ => Err(err.into()),
		},
	}
}

/// Check if the MX host is from Google, i.e. either a @gmail.com address, or
/// a Google Suite email.
pub fn is_gmail(mx_host: &str) -> bool {
	mx_host.to_lowercase().ends_with(".google.com.")
}

/// Check if a MX host is from outlook (includes @hotmail.*, @outlook.* and
/// all Microsoft 365 addresses).
///
/// After some testing I got:
/// After some testing, I got:
/// - *@outlook.com -> `outlook-com.olc.protection.outlook.com.`
/// - *@outlook.fr -> `eur.olc.protection.outlook.com.`
/// - *@hotmail.com -> `hotmail-com.olc.protection.outlook.com.`
/// - *@hotmail.fr -> `eur.olc.protection.outlook.com.`
/// - *@hotmail.nl -> `eur.olc.protection.outlook.com.`
///
/// But Microsoft 365 (B2B) addresses end with "mail.protection.outlook.com."
///
/// TL;DR:
/// - B2C emails -> end with ".olc.protection.outlook.com."
/// - B2B emails -> end with ".mail.protection.outlook.com."
pub fn is_hotmail(mx_host: &str) -> bool {
	mx_host.to_lowercase().ends_with(".protection.outlook.com.")
}

/// Check if an address is a Hotmail B2B email address.
pub fn is_hotmail_b2b(mx_host: &str) -> bool {
	let lower = mx_host.to_lowercase();
	is_hotmail(mx_host) && !lower.ends_with(".olc.protection.outlook.com.")
}

/// Check if an address is a Hotmail B2C email address.
pub fn is_hotmail_b2c(mx_host: &str) -> bool {
	let lower = mx_host.to_lowercase();
	is_hotmail(mx_host) && lower.ends_with(".olc.protection.outlook.com.")
}

/// Check if the MX host is behind Mimecast.
pub fn is_mimecast(mx_host: &str) -> bool {
	mx_host.to_lowercase().ends_with(".mimecast.com.")
}

/// Check if the MX host is behind Proofpoint.
pub fn is_proofpoint(mx_host: &str) -> bool {
	let lower = mx_host.to_lowercase();
	lower.ends_with(".pphosted.com.") || lower.ends_with("ppe-hosted.com.")
}

/// Check if the MX host is from Yahoo.
/// Examples:
/// - mta7.am0.yahoodns.net.
/// - mx-eu.mail.am0.yahoodns.net.
pub fn is_yahoo(mx_host: &str) -> bool {
	mx_host.to_lowercase().ends_with(".yahoodns.net.")
}

#[cfg(test)]
mod tests {
	use super::*;

	// ── B2C: consumer Hotmail / Outlook (.olc.protection.outlook.com.) ──

	#[test]
	fn test_b2c_lowercase() {
		assert!(is_hotmail_b2c(
			"outlook-com.olc.protection.outlook.com."
		));
		assert!(is_hotmail_b2c(
			"hotmail-com.olc.protection.outlook.com."
		));
		assert!(is_hotmail_b2c(
			"eur.olc.protection.outlook.com."
		));
	}

	#[test]
	fn test_b2c_mixed_case() {
		assert!(is_hotmail_b2c(
			"outlook-com.OLC.protection.outlook.com."
		));
		assert!(is_hotmail_b2c(
			"outlook-com.OLC.Protection.Outlook.com."
		));
		assert!(is_hotmail_b2c(
			"EUR.OLC.PROTECTION.OUTLOOK.COM."
		));
		assert!(is_hotmail_b2c(
			"Hotmail-Com.Olc.Protection.Outlook.Com."
		));
	}

	#[test]
	fn test_b2c_uppercase() {
		assert!(is_hotmail_b2c(
			"OUTLOOK-COM.OLC.PROTECTION.OUTLOOK.COM."
		));
	}

	#[test]
	fn test_is_hotmail_b2c_also_matches_is_hotmail() {
		assert!(is_hotmail(
			"outlook-com.OLC.protection.outlook.com."
		));
	}

	// ── B2B: Microsoft 365 (.mail.protection.outlook.com.) ──

	#[test]
	fn test_b2b_lowercase() {
		assert!(is_hotmail_b2b(
			"contoso.mail.protection.outlook.com."
		));
		assert!(is_hotmail_b2b(
			"company-com.mail.protection.outlook.com."
		));
	}

	#[test]
	fn test_b2b_mixed_case() {
		assert!(is_hotmail_b2b(
			"contoso.Mail.Protection.Outlook.com."
		));
		assert!(is_hotmail_b2b(
			"CONTOSO.MAIL.PROTECTION.OUTLOOK.COM."
		));
		assert!(is_hotmail_b2b(
			"Contoso-CoM.Mail.Protection.Outlook.Com."
		));
	}

	#[test]
	fn test_b2b_not_classified_as_b2c() {
		// Even with mixed case, B2B must NOT be classified as B2C.
		assert!(!is_hotmail_b2c(
			"contoso.Mail.Protection.Outlook.com."
		));
		assert!(!is_hotmail_b2c(
			"CONTOSO.MAIL.PROTECTION.OUTLOOK.COM."
		));
	}

	#[test]
	fn test_b2c_not_classified_as_b2b() {
		// B2C must NOT be classified as B2B.
		assert!(!is_hotmail_b2b(
			"outlook-com.OLC.protection.outlook.com."
		));
		assert!(!is_hotmail_b2b(
			"OUTLOOK-COM.OLC.PROTECTION.OUTLOOK.COM."
		));
	}

	// ── is_hotmail (shared) ──

	#[test]
	fn test_is_hotmail_mixed_case() {
		assert!(is_hotmail(
			"contoso.Mail.Protection.Outlook.com."
		));
		assert!(is_hotmail(
			"outlook-com.OLC.Protection.Outlook.com."
		));
	}

	// ── Non-Microsoft hosts ──

	#[test]
	fn test_non_hotmail() {
		assert!(!is_hotmail("mail.example.com."));
		assert!(!is_hotmail_b2b("mail.example.com."));
		assert!(!is_hotmail_b2c("mail.example.com."));
	}

	// ── Gmail ──

	#[test]
	fn test_gmail_mixed_case() {
		assert!(is_gmail("alt1.gmail-smtp-in.l.google.com."));
		assert!(is_gmail("ALT1.GMAIL-SMTP-IN.L.GOOGLE.COM."));
		assert!(is_gmail("Alt1.Gmail-Smtp-In.L.Google.Com."));
	}

	// ── Yahoo ──

	#[test]
	fn test_yahoo_mixed_case() {
		assert!(is_yahoo("mta7.am0.yahoodns.net."));
		assert!(is_yahoo("MTA7.AM0.YAHOODNS.NET."));
		assert!(is_yahoo("Mx-Eu.Mail.Am0.YahooDns.Net."));
	}

	// ── Proofpoint ──

	#[test]
	fn test_proofpoint_mixed_case() {
		assert!(is_proofpoint(
			"mx-01-us-west-1.pphosted.com."
		));
		assert!(is_proofpoint(
			"MX-01-US-WEST-1.PPHOSTED.COM."
		));
		assert!(is_proofpoint(
			"Mx-01-Us-West-1.PpHosted.Com."
		));
		assert!(is_proofpoint(
			"ppe-hosted.com."
		));
		assert!(is_proofpoint(
			"PPE-HOSTED.COM."
		));
		assert!(is_proofpoint(
			"Ppe-Hosted.Com."
		));
	}

	// ── Mimecast ──

	#[test]
	fn test_mimecast_mixed_case() {
		assert!(is_mimecast("us-smtp-inbound-1.mimecast.com."));
		assert!(is_mimecast("US-SMTP-INBOUND-1.MIMECAST.COM."));
		assert!(is_mimecast("Us-Smtp-Inbound-1.Mimecast.Com."));
	}

	// ── EmailProvider::from_mx_host integration (via re-export) ──

	#[test]
	fn test_from_mx_host_b2c_mixed_case() {
		use crate::smtp::verif_method::EmailProvider;

		assert!(matches!(
			EmailProvider::from_mx_host("outlook-com.OLC.Protection.Outlook.com."),
			EmailProvider::HotmailB2C
		));
		assert!(matches!(
			EmailProvider::from_mx_host("EUR.OLC.PROTECTION.OUTLOOK.COM."),
			EmailProvider::HotmailB2C
		));
	}

	#[test]
	fn test_from_mx_host_b2b_mixed_case() {
		use crate::smtp::verif_method::EmailProvider;

		assert!(matches!(
			EmailProvider::from_mx_host("contoso.Mail.Protection.Outlook.com."),
			EmailProvider::HotmailB2B
		));
		assert!(matches!(
			EmailProvider::from_mx_host("CONTOSO.MAIL.PROTECTION.OUTLOOK.COM."),
			EmailProvider::HotmailB2B
		));
	}
}
