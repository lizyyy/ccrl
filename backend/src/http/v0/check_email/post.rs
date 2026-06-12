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

//! This file implements the `POST /v0/check_email` endpoint.

use check_if_email_exists::smtp::verif_method::VerifMethod;
use check_if_email_exists::{check_email, CheckEmailInput, CheckEmailInputProxy, LOG_TARGET};
use serde::{Deserialize, Serialize};
use std::sync::Arc;
use std::time::Duration;
use warp::{http, Filter};

use super::backwardcompat::{BackwardCompatHotmailB2CVerifMethod, BackwardCompatYahooVerifMethod};
use crate::config::BackendConfig;
use crate::http::{check_header, ReacherResponseError};

/// The request body for the `POST /v0/check_email` endpoint.
#[derive(Debug, Default, Deserialize, Serialize)]
pub struct CheckEmailRequest {
	pub to_email: String,
	pub from_email: Option<String>,
	pub hello_name: Option<String>,
	pub proxy: Option<CheckEmailInputProxy>,
	pub smtp_timeout: Option<Duration>,
	pub smtp_port: Option<u16>,
	// The following fields are for backward compatibility.
	pub yahoo_verif_method: Option<BackwardCompatYahooVerifMethod>,
	pub hotmailb2c_verif_method: Option<BackwardCompatHotmailB2CVerifMethod>,
}

impl CheckEmailRequest {
	pub fn to_check_email_input(&self, config: Arc<BackendConfig>) -> CheckEmailInput {
		let hello_name = self
			.hello_name
			.clone()
			.unwrap_or_else(|| config.hello_name.clone());
		let from_email = self
			.from_email
			.clone()
			.unwrap_or_else(|| config.from_email.clone());
		let smtp_timeout = self
			.smtp_timeout
			.or_else(|| config.smtp_timeout.map(Duration::from_secs));
		let smtp_port = self.smtp_port.unwrap_or(25);
		let retries = 1;

		// If any request-level SMTP override is present (proxy, from_email,
		// hello_name, smtp_port, or smtp_timeout), we use the request-level
		// values to build a uniform config for all providers. Otherwise, we
		// fall back to the backend config's per-provider verif_method.
		let has_request_override = self.proxy.is_some()
			|| self.from_email.is_some()
			|| self.hello_name.is_some()
			|| self.smtp_port.is_some()
			|| self.smtp_timeout.is_some();

		let mut verif_method = if has_request_override {
			VerifMethod::new_with_same_config_for_all(
				self.proxy.clone(),
				hello_name.clone(),
				from_email.clone(),
				smtp_port,
				smtp_timeout.clone(),
				retries,
			)
		} else {
			config.get_verif_method()
		};

		// Also support backward compatibility of the *_verif_method fields, which
		// override the verif_method.
		if let Some(yahoo_verif_method) = &self.yahoo_verif_method {
			verif_method.yahoo = yahoo_verif_method.to_yahoo_verif_method(
				self.proxy.is_some(),
				hello_name.clone(),
				from_email.clone(),
				smtp_timeout.clone(),
				smtp_port,
				retries,
			);
		}
		if let Some(hotmailb2c_verif_method) = &self.hotmailb2c_verif_method {
			verif_method.hotmailb2c = hotmailb2c_verif_method.to_hotmailb2c_verif_method(
				self.proxy.is_some(),
				hello_name,
				from_email,
				smtp_timeout,
				smtp_port,
				retries,
			);
		}

		CheckEmailInput {
			to_email: self.to_email.clone(),
			verif_method,
			sentry_dsn: config.sentry_dsn.clone(),
			backend_name: config.backend_name.clone(),
			webdriver_config: config.webdriver.clone(),
			..Default::default()
		}
	}
}

/// The main endpoint handler that implements the logic of this route.
async fn http_handler(
	config: Arc<BackendConfig>,
	body: CheckEmailRequest,
) -> Result<impl warp::Reply, warp::Rejection> {
	// The to_email field must be present
	if body.to_email.is_empty() {
		Err(
			ReacherResponseError::new(http::StatusCode::BAD_REQUEST, "to_email field is required.")
				.into(),
		)
	} else {
		// Run the future to check an email.
		Ok(warp::reply::json(
			&check_email(&body.to_check_email_input(Arc::clone(&config))).await,
		))
	}
}

/// Create the `POST /check_email` endpoint.
pub fn post_check_email<'a>(
	config: Arc<BackendConfig>,
) -> impl Filter<Extract = (impl warp::Reply,), Error = warp::Rejection> + Clone + 'a {
	warp::path!("v0" / "check_email")
		.and(warp::post())
		.and(check_header(Arc::clone(&config)))
		.and(with_config(config))
		// When accepting a body, we want a JSON body (and to reject huge
		// payloads)...
		.and(warp::body::content_length_limit(1024 * 16))
		.and(warp::body::json())
		.and_then(http_handler)
		// View access logs by setting `RUST_LOG=reacher`.
		.with(warp::log(LOG_TARGET))
}

/// Warp filter that adds the BackendConfig to the handler.
pub fn with_config(
	config: Arc<BackendConfig>,
) -> impl Filter<Extract = (Arc<BackendConfig>,), Error = std::convert::Infallible> + Clone {
	warp::any().map(move || Arc::clone(&config))
}

#[cfg(test)]
mod tests {
	use super::*;
	use check_if_email_exists::smtp::verif_method::{
		EverythingElseVerifMethod, GmailVerifMethod, HotmailB2BVerifMethod, MimecastVerifMethod,
		ProofpointVerifMethod, VerifMethodSmtpConfig,
	};

	/// Helper to create a BackendConfig with non-empty defaults so we can
	/// distinguish config values from request overrides.
	fn test_config() -> Arc<BackendConfig> {
		let mut config = BackendConfig::empty();
		config.from_email = "config@example.com".to_string();
		config.hello_name = "config.host".to_string();
		config.smtp_timeout = Some(30);
		Arc::new(config)
	}

	/// Extract the VerifMethodSmtpConfig from a GmailVerifMethod.
	fn gmail_smtp_config(vm: &GmailVerifMethod) -> &VerifMethodSmtpConfig {
		match vm {
			GmailVerifMethod::Smtp(c) => c,
		}
	}

	/// Extract the VerifMethodSmtpConfig from an EverythingElseVerifMethod.
	fn everything_else_smtp_config(vm: &EverythingElseVerifMethod) -> &VerifMethodSmtpConfig {
		match vm {
			EverythingElseVerifMethod::Smtp(c) => c,
		}
	}

	/// Extract the VerifMethodSmtpConfig from a HotmailB2BVerifMethod.
	fn hotmailb2b_smtp_config(vm: &HotmailB2BVerifMethod) -> &VerifMethodSmtpConfig {
		match vm {
			HotmailB2BVerifMethod::Smtp(c) => c,
		}
	}

	/// Extract the VerifMethodSmtpConfig from a MimecastVerifMethod.
	fn mimecast_smtp_config(vm: &MimecastVerifMethod) -> &VerifMethodSmtpConfig {
		match vm {
			MimecastVerifMethod::Smtp(c) => c,
		}
	}

	/// Extract the VerifMethodSmtpConfig from a ProofpointVerifMethod.
	fn proofpoint_smtp_config(vm: &ProofpointVerifMethod) -> &VerifMethodSmtpConfig {
		match vm {
			ProofpointVerifMethod::Smtp(c) => c,
		}
	}

	/// When no request-level overrides are sent (except to_email), the
	/// generated VerifMethod should come entirely from BackendConfig.
	#[test]
	fn test_no_overrides_uses_config_defaults() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@example.com".to_string(),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		// Gmail should use config values.
		let gmail = gmail_smtp_config(&input.verif_method.gmail);
		assert_eq!(gmail.from_email, "config@example.com");
		assert_eq!(gmail.hello_name, "config.host");
		assert_eq!(gmail.smtp_timeout, Some(Duration::from_secs(30)));
		assert!(gmail.proxy.is_none());

		// EverythingElse should also use config values.
		let ee = everything_else_smtp_config(&input.verif_method.everything_else);
		assert_eq!(ee.from_email, "config@example.com");
		assert_eq!(ee.hello_name, "config.host");
	}

	/// Passing only `from_email` (without proxy) should override from_email
	/// across all SMTP-based providers.
	#[test]
	fn test_from_email_only_overrides_all_providers() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@example.com".to_string(),
			from_email: Some("override@example.com".to_string()),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		// All SMTP providers should have the overridden from_email.
		assert_eq!(
			gmail_smtp_config(&input.verif_method.gmail).from_email,
			"override@example.com"
		);
		assert_eq!(
			hotmailb2b_smtp_config(&input.verif_method.hotmailb2b).from_email,
			"override@example.com"
		);
		assert_eq!(
			mimecast_smtp_config(&input.verif_method.mimecast).from_email,
			"override@example.com"
		);
		assert_eq!(
			proofpoint_smtp_config(&input.verif_method.proofpoint).from_email,
			"override@example.com"
		);
		assert_eq!(
			everything_else_smtp_config(&input.verif_method.everything_else).from_email,
			"override@example.com"
		);

		// hello_name should fall back to config default since it was not overridden.
		assert_eq!(
			gmail_smtp_config(&input.verif_method.gmail).hello_name,
			"config.host"
		);

		// Proxy should be None.
		assert!(gmail_smtp_config(&input.verif_method.gmail).proxy.is_none());
		assert!(everything_else_smtp_config(&input.verif_method.everything_else).proxy.is_none());
	}

	/// Passing only `hello_name` (without proxy) should override hello_name
	/// across all SMTP-based providers.
	#[test]
	fn test_hello_name_only_overrides_all_providers() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@example.com".to_string(),
			hello_name: Some("override.host".to_string()),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		assert_eq!(
			gmail_smtp_config(&input.verif_method.gmail).hello_name,
			"override.host"
		);
		assert_eq!(
			hotmailb2b_smtp_config(&input.verif_method.hotmailb2b).hello_name,
			"override.host"
		);
		assert_eq!(
			everything_else_smtp_config(&input.verif_method.everything_else).hello_name,
			"override.host"
		);

		// from_email should fall back to config default.
		assert_eq!(
			gmail_smtp_config(&input.verif_method.gmail).from_email,
			"config@example.com"
		);
	}

	/// Passing only `smtp_port` (without proxy) should override smtp_port
	/// across all SMTP-based providers.
	#[test]
	fn test_smtp_port_only_overrides_all_providers() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@example.com".to_string(),
			smtp_port: Some(587),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		assert_eq!(gmail_smtp_config(&input.verif_method.gmail).smtp_port, 587);
		assert_eq!(
			hotmailb2b_smtp_config(&input.verif_method.hotmailb2b).smtp_port,
			587
		);
		assert_eq!(
			mimecast_smtp_config(&input.verif_method.mimecast).smtp_port,
			587
		);
		assert_eq!(
			proofpoint_smtp_config(&input.verif_method.proofpoint).smtp_port,
			587
		);
		assert_eq!(
			everything_else_smtp_config(&input.verif_method.everything_else).smtp_port,
			587
		);
	}

	/// Passing multiple overrides (from_email + smtp_port + smtp_timeout)
	/// without proxy should apply all of them.
	#[test]
	fn test_multiple_overrides_without_proxy() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@example.com".to_string(),
			from_email: Some("multi@example.com".to_string()),
			smtp_port: Some(465),
			smtp_timeout: Some(Duration::from_secs(10)),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		let gmail = gmail_smtp_config(&input.verif_method.gmail);
		assert_eq!(gmail.from_email, "multi@example.com");
		assert_eq!(gmail.smtp_port, 465);
		assert_eq!(gmail.smtp_timeout, Some(Duration::from_secs(10)));
		assert!(gmail.proxy.is_none());

		let ee = everything_else_smtp_config(&input.verif_method.everything_else);
		assert_eq!(ee.from_email, "multi@example.com");
		assert_eq!(ee.smtp_port, 465);
		assert_eq!(ee.smtp_timeout, Some(Duration::from_secs(10)));
		assert!(ee.proxy.is_none());
	}

	/// Passing proxy along with other overrides should still work as before.
	#[test]
	fn test_proxy_with_overrides() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@example.com".to_string(),
			from_email: Some("proxy@example.com".to_string()),
			proxy: Some(CheckEmailInputProxy {
				host: "proxy.host".to_string(),
				port: 1080,
				username: None,
				password: None,
				timeout_ms: None,
			}),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		// Proxy should be set via the "default" proxy ID.
		assert!(input.verif_method.proxies.contains_key("default"));
		assert_eq!(input.verif_method.proxies["default"].host, "proxy.host");

		let gmail = gmail_smtp_config(&input.verif_method.gmail);
		assert_eq!(gmail.from_email, "proxy@example.com");
		assert_eq!(gmail.proxy, Some("default".to_string()));
	}

	/// Passing smtp_timeout alone (without proxy) should override timeout.
	#[test]
	fn test_smtp_timeout_only_overrides() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@example.com".to_string(),
			smtp_timeout: Some(Duration::from_secs(5)),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		assert_eq!(
			gmail_smtp_config(&input.verif_method.gmail).smtp_timeout,
			Some(Duration::from_secs(5))
		);
		assert_eq!(
			everything_else_smtp_config(&input.verif_method.everything_else).smtp_timeout,
			Some(Duration::from_secs(5))
		);
	}

	/// Backward-compat yahoo_verif_method field should still override Yahoo
	/// provider even when other request-level overrides are present.
	#[test]
	fn test_backward_compat_yahoo_with_request_overrides() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@yahoo.com".to_string(),
			from_email: Some("override@example.com".to_string()),
			yahoo_verif_method: Some(BackwardCompatYahooVerifMethod::Headless),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		// Yahoo should be Headless as specified by backward compat field.
		assert_eq!(input.verif_method.yahoo, check_if_email_exists::smtp::verif_method::YahooVerifMethod::Headless);

		// Other providers should still have the from_email override.
		assert_eq!(
			gmail_smtp_config(&input.verif_method.gmail).from_email,
			"override@example.com"
		);
	}

	/// Backward-compat hotmailb2c_verif_method field should still override
	/// HotmailB2C provider even when other request-level overrides are present.
	#[test]
	fn test_backward_compat_hotmailb2c_with_request_overrides() {
		let config = test_config();
		let req = CheckEmailRequest {
			to_email: "test@hotmail.com".to_string(),
			from_email: Some("override@example.com".to_string()),
			hotmailb2c_verif_method: Some(BackwardCompatHotmailB2CVerifMethod::Headless),
			..Default::default()
		};

		let input = req.to_check_email_input(config);

		// HotmailB2C should be Headless as specified by backward compat field.
		assert_eq!(
			input.verif_method.hotmailb2c,
			check_if_email_exists::smtp::verif_method::HotmailB2CVerifMethod::Headless
		);

		// Other providers should still have the from_email override.
		assert_eq!(
			gmail_smtp_config(&input.verif_method.gmail).from_email,
			"override@example.com"
		);
	}
}
