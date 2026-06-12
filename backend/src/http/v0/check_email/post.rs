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

		// If the proxy field is present, we force the use of that proxy (together
		// with the request-level SMTP settings) for all the verifications.
		//
		// If the proxy field is unset, we start from the backend's default
		// verification method and overlay any per-request SMTP fields that the
		// caller explicitly provided. This ensures that `from_email`,
		// `hello_name`, `smtp_port` and `smtp_timeout` take effect even when no
		// proxy is supplied, while still honoring the per-provider overrides
		// configured on the backend.
		let mut verif_method = if let Some(proxy) = &self.proxy {
			VerifMethod::new_with_same_config_for_all(
				Some(proxy.clone()),
				hello_name.clone(),
				from_email.clone(),
				smtp_port,
				smtp_timeout.clone(),
				retries,
			)
		} else {
			let mut verif_method = config.get_verif_method();
			verif_method.apply_smtp_overrides(
				self.from_email.as_deref(),
				self.hello_name.as_deref(),
				self.smtp_port,
				self.smtp_timeout,
			);
			verif_method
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
		EverythingElseVerifMethod, GmailVerifMethod, HotmailB2BVerifMethod, HotmailB2CVerifMethod,
		MimecastVerifMethod, ProofpointVerifMethod, VerifMethodSmtpConfig, YahooVerifMethod,
		DEFAULT_PROXY_ID,
	};

	/// Build a backend config with known, non-empty SMTP defaults so that tests
	/// can distinguish a value that came from the request from one that fell
	/// back to the backend configuration.
	fn config_with_defaults() -> Arc<BackendConfig> {
		let mut config = BackendConfig::empty();
		config.from_email = "default@example.com".to_string();
		config.hello_name = "default.example.com".to_string();
		Arc::new(config)
	}

	/// Extract the SMTP config used for the "everything else" provider, which is
	/// always SMTP. Panics if it is not.
	fn everything_else_smtp(input: &CheckEmailInput) -> &VerifMethodSmtpConfig {
		match &input.verif_method.everything_else {
			EverythingElseVerifMethod::Smtp(c) => c,
		}
	}

	#[test]
	fn test_request_overrides_apply_without_proxy() {
		// The regression under test: from_email / hello_name / smtp_port are
		// provided without a proxy, and must still take effect.
		let req = CheckEmailRequest {
			to_email: "someone@gmail.com".to_string(),
			from_email: Some("custom@example.com".to_string()),
			hello_name: Some("custom.example.com".to_string()),
			smtp_port: Some(587),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());

		let smtp = everything_else_smtp(&input);
		assert_eq!(smtp.from_email, "custom@example.com");
		assert_eq!(smtp.hello_name, "custom.example.com");
		assert_eq!(smtp.smtp_port, 587);
		// No proxy was requested or configured.
		assert_eq!(smtp.proxy, None);
		assert!(input.verif_method.proxies.is_empty());

		// The overrides must reach every SMTP provider, not just everything_else.
		match &input.verif_method.gmail {
			GmailVerifMethod::Smtp(c) => {
				assert_eq!(c.from_email, "custom@example.com");
				assert_eq!(c.hello_name, "custom.example.com");
				assert_eq!(c.smtp_port, 587);
			}
		}
		match &input.verif_method.hotmailb2b {
			HotmailB2BVerifMethod::Smtp(c) => {
				assert_eq!(c.from_email, "custom@example.com");
				assert_eq!(c.smtp_port, 587);
			}
		}
		match &input.verif_method.mimecast {
			MimecastVerifMethod::Smtp(c) => assert_eq!(c.smtp_port, 587),
		}
		match &input.verif_method.proofpoint {
			ProofpointVerifMethod::Smtp(c) => assert_eq!(c.smtp_port, 587),
		}

		// Providers that default to a non-SMTP method are left as-is.
		assert_eq!(input.verif_method.yahoo, YahooVerifMethod::Headless);
		assert_eq!(
			input.verif_method.hotmailb2c,
			HotmailB2CVerifMethod::Headless
		);
	}

	#[test]
	fn test_single_field_override_smtp_port_only() {
		// Only smtp_port is set; from_email / hello_name fall back to the config.
		let req = CheckEmailRequest {
			to_email: "someone@gmail.com".to_string(),
			smtp_port: Some(2525),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());

		let smtp = everything_else_smtp(&input);
		assert_eq!(smtp.smtp_port, 2525);
		assert_eq!(smtp.from_email, "default@example.com");
		assert_eq!(smtp.hello_name, "default.example.com");
	}

	#[test]
	fn test_single_field_override_from_email_only() {
		// Only from_email is set; smtp_port keeps its default (25) and hello_name
		// falls back to the config.
		let req = CheckEmailRequest {
			to_email: "someone@gmail.com".to_string(),
			from_email: Some("only-from@example.com".to_string()),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());

		let smtp = everything_else_smtp(&input);
		assert_eq!(smtp.from_email, "only-from@example.com");
		assert_eq!(smtp.hello_name, "default.example.com");
		assert_eq!(smtp.smtp_port, 25);
	}

	#[test]
	fn test_single_field_override_hello_name_only() {
		// Only hello_name is set; from_email falls back to the config.
		let req = CheckEmailRequest {
			to_email: "someone@gmail.com".to_string(),
			hello_name: Some("only-hello.example.com".to_string()),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());

		let smtp = everything_else_smtp(&input);
		assert_eq!(smtp.hello_name, "only-hello.example.com");
		assert_eq!(smtp.from_email, "default@example.com");
	}

	#[test]
	fn test_smtp_timeout_override_without_proxy() {
		let req = CheckEmailRequest {
			to_email: "someone@gmail.com".to_string(),
			smtp_timeout: Some(Duration::from_secs(11)),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());
		assert_eq!(
			everything_else_smtp(&input).smtp_timeout,
			Some(Duration::from_secs(11))
		);
	}

	#[test]
	fn test_proxy_path_still_works() {
		// With a proxy, all SMTP providers use that proxy together with the
		// request-level SMTP settings.
		let req = CheckEmailRequest {
			to_email: "someone@gmail.com".to_string(),
			from_email: Some("custom@example.com".to_string()),
			hello_name: Some("custom.example.com".to_string()),
			smtp_port: Some(465),
			proxy: Some(CheckEmailInputProxy {
				host: "proxy.example.com".to_string(),
				port: 1080,
				..Default::default()
			}),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());

		// The proxy is registered under the conventional default id.
		let proxy = input
			.verif_method
			.proxies
			.get(DEFAULT_PROXY_ID)
			.expect("default proxy must be registered");
		assert_eq!(proxy.host, "proxy.example.com");
		assert_eq!(proxy.port, 1080);

		let smtp = everything_else_smtp(&input);
		assert_eq!(smtp.from_email, "custom@example.com");
		assert_eq!(smtp.hello_name, "custom.example.com");
		assert_eq!(smtp.smtp_port, 465);
		assert_eq!(smtp.proxy.as_deref(), Some(DEFAULT_PROXY_ID));
	}

	#[test]
	fn test_backward_compat_verif_method_without_proxy() {
		// Legacy *_verif_method fields are still honored and pick up the
		// request-level SMTP overrides.
		let req = CheckEmailRequest {
			to_email: "someone@yahoo.com".to_string(),
			from_email: Some("custom@example.com".to_string()),
			smtp_port: Some(587),
			yahoo_verif_method: Some(BackwardCompatYahooVerifMethod::Smtp),
			hotmailb2c_verif_method: Some(BackwardCompatHotmailB2CVerifMethod::Smtp),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());

		match &input.verif_method.yahoo {
			YahooVerifMethod::Smtp(c) => {
				assert_eq!(c.from_email, "custom@example.com");
				assert_eq!(c.smtp_port, 587);
				// No proxy was supplied.
				assert_eq!(c.proxy, None);
			}
			other => panic!("expected Yahoo SMTP, got {other:?}"),
		}
		match &input.verif_method.hotmailb2c {
			HotmailB2CVerifMethod::Smtp(c) => {
				assert_eq!(c.from_email, "custom@example.com");
				assert_eq!(c.smtp_port, 587);
				assert_eq!(c.proxy, None);
			}
			other => panic!("expected Hotmail B2C SMTP, got {other:?}"),
		}
	}

	#[test]
	fn test_backward_compat_yahoo_api_preserved() {
		// A legacy Yahoo "Api" method stays Api and is not turned into SMTP by
		// the override logic.
		let req = CheckEmailRequest {
			to_email: "someone@yahoo.com".to_string(),
			from_email: Some("custom@example.com".to_string()),
			yahoo_verif_method: Some(BackwardCompatYahooVerifMethod::Api),
			..Default::default()
		};

		let input = req.to_check_email_input(config_with_defaults());
		assert_eq!(input.verif_method.yahoo, YahooVerifMethod::Api);
	}
}
