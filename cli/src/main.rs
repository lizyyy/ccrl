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

use anyhow::{bail, Context};
use check_if_email_exists::{
	check_email, smtp::verif_method::VerifMethod, CheckEmailInputBuilder, CheckEmailInputProxy,
};
use clap::Parser;
use once_cell::sync::Lazy;

/// CLI options of this binary.
#[derive(Parser, Debug)]
#[clap(version, about)]
pub struct Cli {
	/// The email to use in the `MAIL FROM:` SMTP command.
	#[clap(long, env, default_value = "reacher.email@gmail.com")]
	pub from_email: String,

	/// The name to use in the `EHLO:` SMTP command.
	#[clap(long, env, default_value = "gmail.com")]
	pub hello_name: String,

	/// Use the specified SOCKS5 proxy host to perform email verification.
	#[clap(long, env)]
	pub proxy_host: Option<String>,

	/// Use the specified SOCKS5 proxy port to perform email verification.
	/// Only used when `--proxy-host` flag is set.
	#[clap(long, env, default_value = "1080")]
	pub proxy_port: u16,

	/// Username passed to the specified SOCKS5 proxy to perform email verification.
	/// Must be used together with `--proxy-password`. Only used when `--proxy-host` flag is set.
	#[clap(long, env)]
	pub proxy_username: Option<String>,

	/// Password passed to the specified SOCKS5 proxy to perform email verification.
	/// Must be used together with `--proxy-username`. Only used when `--proxy-host` flag is set.
	#[clap(long, env)]
	pub proxy_password: Option<String>,

	/// The port to use for the SMTP request.
	#[clap(long, env, default_value = "25")]
	pub smtp_port: u16,

	/// Whether to check if a gravatar image is existing for the given email.
	#[clap(long, env, default_value = "false", parse(try_from_str))]
	pub check_gravatar: bool,

	/// HaveIBeenPnwed API key, ignore if not provided.
	#[clap(long, env, parse(try_from_str))]
	pub haveibeenpwned_api_key: Option<String>,

	/// The email to check.
	pub to_email: String,
}

/// Global config of this application.
pub(crate) static CONF: Lazy<Cli> = Lazy::new(Cli::parse);

/// Build a [`CheckEmailInputProxy`] from the CLI arguments, validating that
/// proxy credentials are either fully provided (both username and password) or
/// both omitted.
///
/// Returns `Ok(None)` when no proxy host is configured.
/// Returns an error when only one of username/password is provided.
fn build_proxy(cli: &Cli) -> anyhow::Result<Option<CheckEmailInputProxy>> {
	let proxy_host = match cli.proxy_host.as_ref() {
		Some(host) => host,
		None => {
			// No proxy host: credentials should not be set, but we silently
			// ignore them (they have no effect without a host).
			return Ok(None);
		}
	};

	match (&cli.proxy_username, &cli.proxy_password) {
		(Some(_), None) => {
			bail!(
				"Proxy configuration error: --proxy-username was provided but --proxy-password \
				 is missing. Either provide both credentials for authenticated proxy, or omit both \
				 for an unauthenticated proxy."
			);
		}
		(None, Some(_)) => {
			bail!(
				"Proxy configuration error: --proxy-password was provided but --proxy-username \
				 is missing. Either provide both credentials for authenticated proxy, or omit both \
				 for an unauthenticated proxy."
			);
		}
		_ => {}
	}

	Ok(Some(CheckEmailInputProxy {
		host: proxy_host.clone(),
		port: cli.proxy_port,
		username: cli.proxy_username.clone(),
		password: cli.proxy_password.clone(),
		timeout_ms: None,
	}))
}

#[tokio::main]
async fn main() -> Result<(), anyhow::Error> {
	tracing_subscriber::fmt::init();

	let to_email = &CONF.to_email;

	let proxy = build_proxy(&CONF).context("Failed to configure proxy")?;
	let verif_method = VerifMethod::new_with_same_config_for_all(
		proxy,
		CONF.hello_name.clone(),
		CONF.from_email.clone(),
		CONF.smtp_port,
		None,
		1,
	);

	let mut input = CheckEmailInputBuilder::default();
	let input = input
		.to_email(to_email.clone())
		.verif_method(verif_method)
		.check_gravatar(CONF.check_gravatar)
		.haveibeenpwned_api_key(CONF.haveibeenpwned_api_key.clone())
		.backend_name("reacher-cli".to_string())
		.build()?;

	let result = check_email(&input).await;

	match serde_json::to_string_pretty(&result) {
		Ok(output) => {
			println!("{output}");
		}
		Err(err) => {
			println!("{err}");
		}
	};

	Ok(())
}

#[cfg(test)]
mod tests {
	use super::*;

	/// Helper: build a `Cli` with only the proxy-related fields populated.
	/// Other fields get sensible defaults since they are irrelevant for proxy
	/// validation.
	fn cli_with_proxy(
		host: Option<&str>,
		port: u16,
		username: Option<&str>,
		password: Option<&str>,
	) -> Cli {
		Cli {
			from_email: "test@example.com".to_string(),
			hello_name: "example.com".to_string(),
			proxy_host: host.map(|s| s.to_string()),
			proxy_port: port,
			proxy_username: username.map(|s| s.to_string()),
			proxy_password: password.map(|s| s.to_string()),
			smtp_port: 25,
			check_gravatar: false,
			haveibeenpwned_api_key: None,
			to_email: "target@example.com".to_string(),
		}
	}

	#[test]
	fn no_proxy_returns_none() {
		let cli = cli_with_proxy(None, 1080, None, None);
		let result = build_proxy(&cli).expect("should succeed");
		assert!(result.is_none(), "expected None when no proxy host is set");
	}

	#[test]
	fn no_proxy_with_stray_credentials_returns_none() {
		// Credentials without a host are meaningless; we silently ignore them.
		let cli = cli_with_proxy(None, 1080, Some("user"), Some("pass"));
		let result = build_proxy(&cli).expect("should succeed");
		assert!(result.is_none());
	}

	#[test]
	fn unauthenticated_proxy_succeeds() {
		let cli = cli_with_proxy(Some("proxy.example.com"), 1080, None, None);
		let proxy = build_proxy(&cli)
			.expect("should succeed")
			.expect("proxy should be Some");
		assert_eq!(proxy.host, "proxy.example.com");
		assert_eq!(proxy.port, 1080);
		assert!(proxy.username.is_none());
		assert!(proxy.password.is_none());
	}

	#[test]
	fn fully_authenticated_proxy_succeeds() {
		let cli = cli_with_proxy(Some("proxy.example.com"), 9050, Some("user"), Some("pass"));
		let proxy = build_proxy(&cli)
			.expect("should succeed")
			.expect("proxy should be Some");
		assert_eq!(proxy.host, "proxy.example.com");
		assert_eq!(proxy.port, 9050);
		assert_eq!(proxy.username.as_deref(), Some("user"));
		assert_eq!(proxy.password.as_deref(), Some("pass"));
	}

	#[test]
	fn only_username_errors() {
		let cli = cli_with_proxy(Some("proxy.example.com"), 1080, Some("user"), None);
		let err = build_proxy(&cli).expect_err("should fail with only username");
		let msg = format!("{err}");
		assert!(
			msg.contains("--proxy-username") && msg.contains("--proxy-password"),
			"error message should mention both flags, got: {}",
			msg
		);
	}

	#[test]
	fn only_password_errors() {
		let cli = cli_with_proxy(Some("proxy.example.com"), 1080, None, Some("pass"));
		let err = build_proxy(&cli).expect_err("should fail with only password");
		let msg = format!("{err}");
		assert!(
			msg.contains("--proxy-password") && msg.contains("--proxy-username"),
			"error message should mention both flags, got: {}",
			msg
		);
	}

	#[test]
	fn error_message_mentions_both_options() {
		// Ensure the error message tells the user what to do: provide both or
		// omit both.
		let cli = cli_with_proxy(Some("proxy.example.com"), 1080, Some("user"), None);
		let err = build_proxy(&cli).unwrap_err();
		let msg = format!("{err}");
		assert!(
			msg.contains("authenticated proxy") && msg.contains("unauthenticated proxy"),
			"error should explain both valid configurations, got: {}",
			msg
		);
	}
}
