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

	/// Username for SOCKS5 proxy authentication. Only used when `--proxy-host`
	/// is set, and must be provided together with `--proxy-password`.
	#[clap(long, env)]
	pub proxy_username: Option<String>,

	/// Password for SOCKS5 proxy authentication. Only used when `--proxy-host`
	/// is set, and must be provided together with `--proxy-username`.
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

/// Build the optional SOCKS5 proxy configuration from the CLI options.
///
/// Proxy authentication is only meaningful when *both* a username and a password
/// are provided. Supplying only one of them is almost always a misconfiguration:
/// the partial pair used to be silently ignored, and the connection fell back to
/// an *unauthenticated* proxy (see `Socks5Stream::connect` in the core crate).
/// We now reject that case with a clear configuration error instead.
///
/// The two valid authentication setups are preserved:
/// - neither username nor password set -> unauthenticated proxy,
/// - both username and password set     -> authenticated proxy.
fn build_proxy(
	proxy_host: Option<String>,
	proxy_port: u16,
	proxy_username: Option<String>,
	proxy_password: Option<String>,
) -> Result<Option<CheckEmailInputProxy>, anyhow::Error> {
	// Credentials are only used alongside a proxy host (see the `--proxy-*` help
	// text), so without a host there is no proxy to configure at all.
	let host = match proxy_host {
		Some(host) => host,
		None => return Ok(None),
	};

	let (username, password) = match (proxy_username, proxy_password) {
		(None, None) => (None, None),
		(Some(username), Some(password)) => (Some(username), Some(password)),
		(Some(_), None) => anyhow::bail!(
			"Proxy authentication is misconfigured: `--proxy-username` (env PROXY_USERNAME) was set but `--proxy-password` (env PROXY_PASSWORD) is missing. Provide both to authenticate, or neither to use an unauthenticated proxy."
		),
		(None, Some(_)) => anyhow::bail!(
			"Proxy authentication is misconfigured: `--proxy-password` (env PROXY_PASSWORD) was set but `--proxy-username` (env PROXY_USERNAME) is missing. Provide both to authenticate, or neither to use an unauthenticated proxy."
		),
	};

	Ok(Some(CheckEmailInputProxy {
		host,
		port: proxy_port,
		username,
		password,
		timeout_ms: None,
	}))
}

#[tokio::main]
async fn main() -> Result<(), anyhow::Error> {
	tracing_subscriber::fmt::init();

	let to_email = &CONF.to_email;

	let proxy = build_proxy(
		CONF.proxy_host.clone(),
		CONF.proxy_port,
		CONF.proxy_username.clone(),
		CONF.proxy_password.clone(),
	)?;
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
	use super::build_proxy;

	#[test]
	fn no_proxy_host_returns_none_even_with_credentials() {
		// Without a proxy host there is no proxy to configure, so any dangling
		// credentials are simply ignored rather than treated as an error.
		let proxy = build_proxy(
			None,
			1080,
			Some("user".to_string()),
			Some("pass".to_string()),
		)
		.unwrap();
		assert!(proxy.is_none());
	}

	#[test]
	fn proxy_without_credentials_is_unauthenticated() {
		let proxy = build_proxy(Some("127.0.0.1".to_string()), 1080, None, None)
			.unwrap()
			.expect("a proxy host was provided");
		assert_eq!(proxy.host, "127.0.0.1");
		assert_eq!(proxy.port, 1080);
		assert_eq!(proxy.username, None);
		assert_eq!(proxy.password, None);
	}

	#[test]
	fn proxy_with_full_credentials_is_authenticated() {
		let proxy = build_proxy(
			Some("127.0.0.1".to_string()),
			1080,
			Some("user".to_string()),
			Some("pass".to_string()),
		)
		.unwrap()
		.expect("a proxy host was provided");
		assert_eq!(proxy.username.as_deref(), Some("user"));
		assert_eq!(proxy.password.as_deref(), Some("pass"));
	}

	#[test]
	fn proxy_with_only_username_is_a_config_error() {
		let err = build_proxy(
			Some("127.0.0.1".to_string()),
			1080,
			Some("user".to_string()),
			None,
		)
		.unwrap_err();
		// The error must point at the *missing* half of the credential pair.
		assert!(err.to_string().contains("--proxy-password"));
	}

	#[test]
	fn proxy_with_only_password_is_a_config_error() {
		let err = build_proxy(
			Some("127.0.0.1".to_string()),
			1080,
			None,
			Some("pass".to_string()),
		)
		.unwrap_err();
		assert!(err.to_string().contains("--proxy-username"));
	}
}
