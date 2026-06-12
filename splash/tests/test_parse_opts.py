"""Unit tests for splash.server.parse_opts.

These tests exercise CLI boolean option parsing **without** starting Qt,
the Twisted reactor, or any real Splash server machinery.
"""
import sys
import types
import unittest
from unittest import mock

# ---------------------------------------------------------------------------
# Mock heavy dependencies (twisted, PyQt5, etc.) so that ``splash.server``
# can be imported in a lightweight test environment.
# ---------------------------------------------------------------------------
_mock_modules = [
    'twisted', 'twisted.python', 'twisted.python.log',
    'twisted.internet', 'twisted.internet.reactor',
    'twisted.python.logfile',
    'PyQt5', 'PyQt5.QtWebKit', 'PyQt5.QtCore',
    'qt5reactor',
    'splash.qtutils',
    'splash.xvfb',
]

_saved = {}
for _name in _mock_modules:
    _saved[_name] = sys.modules.get(_name)
    sys.modules[_name] = types.ModuleType(_name)

# Provide the specific symbols that splash.server imports at module level.
sys.modules['splash.xvfb'].autostart = mock.MagicMock()
sys.modules['splash.xvfb'].log_options = mock.MagicMock()
sys.modules['splash.qtutils'].init_qt_app = mock.MagicMock()

try:
    from splash import defaults
    from splash.server import parse_opts
finally:
    # Restore original sys.modules so we don't pollute other imports.
    for _name, _mod in _saved.items():
        if _mod is None:
            sys.modules.pop(_name, None)
        else:
            sys.modules[_name] = _mod


# ===========================================================================
# Tests
# ===========================================================================

class ParseOptsDefaultsTest(unittest.TestCase):
    """parse_opts with an empty / minimal argv."""

    def _parse(self, argv=None):
        if argv is None:
            argv = ['splash']
        opts, args = parse_opts(argv=argv)
        return opts

    # -- JS cross-domain access --------------------------------------------------

    def test_js_cross_domain_default_is_false(self):
        """defaults.JS_CROSS_DOMAIN_ENABLED is False, so with no flags the
        parsed value must also be False (cross-domain access *disabled*)."""
        self.assertIs(defaults.JS_CROSS_DOMAIN_ENABLED, False,
                       "Precondition broken: defaults changed")
        opts = self._parse()
        self.assertFalse(opts.js_cross_domain_enabled)

    def test_js_cross_domain_explicit_enable(self):
        opts = self._parse(['splash', '--js-cross-domain-access'])
        self.assertTrue(opts.js_cross_domain_enabled)

    def test_js_cross_domain_explicit_disable(self):
        opts = self._parse(['splash', '--no-js-cross-domain-access'])
        self.assertFalse(opts.js_cross_domain_enabled)

    def test_js_cross_domain_last_flag_wins(self):
        """When both flags are passed the last one on the command line wins."""
        opts = self._parse([
            'splash',
            '--no-js-cross-domain-access',
            '--js-cross-domain-access',
        ])
        self.assertTrue(opts.js_cross_domain_enabled)

        opts = self._parse([
            'splash',
            '--js-cross-domain-access',
            '--no-js-cross-domain-access',
        ])
        self.assertFalse(opts.js_cross_domain_enabled)

    # -- Private mode ------------------------------------------------------------

    def test_private_mode_default_is_enabled(self):
        """defaults.PRIVATE_MODE is True -> disable_private_mode must be False."""
        self.assertIs(defaults.PRIVATE_MODE, True,
                       "Precondition broken: defaults changed")
        opts = self._parse()
        self.assertFalse(opts.disable_private_mode)

    def test_private_mode_explicit_disable(self):
        opts = self._parse(['splash', '--disable-private-mode'])
        self.assertTrue(opts.disable_private_mode)

    # -- Downstream semantics (js_disable_cross_domain_access / private_mode) ----

    def test_downstream_js_disable_cross_domain(self):
        """main() passes ``js_disable_cross_domain_access = not opts.js_cross_domain_enabled``."""
        opts = self._parse()
        js_disable = not opts.js_cross_domain_enabled
        self.assertTrue(js_disable)  # disabled by default

        opts = self._parse(['splash', '--js-cross-domain-access'])
        js_disable = not opts.js_cross_domain_enabled
        self.assertFalse(js_disable)  # user enabled it

    def test_downstream_private_mode(self):
        """main() passes ``private_mode = not opts.disable_private_mode``."""
        opts = self._parse()
        private_mode = not opts.disable_private_mode
        self.assertTrue(private_mode)  # enabled by default

        opts = self._parse(['splash', '--disable-private-mode'])
        private_mode = not opts.disable_private_mode
        self.assertFalse(private_mode)  # user disabled it


class ParseOptsHelpTest(unittest.TestCase):
    """Verify that the auto-generated help text is consistent with the defaults."""

    def _help_text(self):
        """Capture the --help output without exiting."""
        import io
        import contextlib
        buf = io.StringIO()
        with self.assertRaises(SystemExit):
            with contextlib.redirect_stdout(buf):
                parse_opts(argv=['splash', '--help'])
        return buf.getvalue()

    @staticmethod
    def _option_help_block(help_text, option_flag):
        """Return the full help block (option line + continuation lines)
        for a given option flag, handling optparse line-wrapping."""
        lines = help_text.splitlines()
        block_lines = []
        capturing = False
        for line in lines:
            if option_flag in line:
                capturing = True
                block_lines.append(line)
            elif capturing:
                # Continuation lines are indented and don't start with '--'
                stripped = line.lstrip()
                if stripped and not stripped.startswith('--'):
                    block_lines.append(line)
                else:
                    break
            # else: skip lines before our option
        return '\n'.join(block_lines)

    def test_no_js_cross_domain_access_shows_default_marker(self):
        """Since JS_CROSS_DOMAIN_ENABLED=False, disabling *is* the default,
        so ``--no-js-cross-domain-access`` must carry the '(default)' tag."""
        help_text = self._help_text()
        block = self._option_help_block(help_text, '--no-js-cross-domain-access')
        self.assertTrue(block, "--no-js-cross-domain-access not found in help output")
        self.assertIn('(default)', block,
                       "--no-js-cross-domain-access should show (default) "
                       "because JS_CROSS_DOMAIN_ENABLED is False")

    def test_js_cross_domain_access_does_not_show_default_marker(self):
        """``--js-cross-domain-access`` enables a non-default feature,
        so it must NOT carry the '(default)' tag."""
        help_text = self._help_text()
        block = self._option_help_block(help_text, '--js-cross-domain-access')
        # --js-cross-domain-access is a substring of --no-js-cross-domain-access,
        # so make sure we got the right block (it should NOT mention "disable").
        self.assertIn('enable', block.lower())
        self.assertNotIn('(default)', block,
                         "--js-cross-domain-access should NOT show (default) "
                         "because JS_CROSS_DOMAIN_ENABLED is False")

    def test_disable_private_mode_does_not_show_default_marker(self):
        """Private mode is ON by default, so ``--disable-private-mode``
        is the *non-default* action and must NOT show '(default)'."""
        help_text = self._help_text()
        block = self._option_help_block(help_text, '--disable-private-mode')
        self.assertTrue(block, "--disable-private-mode not found in help output")
        self.assertNotIn('(default)', block,
                         "--disable-private-mode should NOT show (default) "
                         "because PRIVATE_MODE is True")


class ParseOptsJupyterTest(unittest.TestCase):
    """parse_opts(jupyter=True) skips server-only options."""

    def test_jupyter_skips_server_options(self):
        opts, _ = parse_opts(jupyter=True, argv=['splash'])
        self.assertTrue(opts.disable_ui)
        self.assertFalse(opts.disable_lua)
        self.assertIsNone(opts.port)
        self.assertIsNone(opts.slots)

    def test_jupyter_still_parses_boolean_flags(self):
        opts, _ = parse_opts(
            jupyter=True,
            argv=['splash', '--js-cross-domain-access', '--disable-private-mode'],
        )
        self.assertTrue(opts.js_cross_domain_enabled)
        self.assertTrue(opts.disable_private_mode)


class ParseOptsOtherFlagsTest(unittest.TestCase):
    """Smoke-test a handful of non-boolean options to guard against regressions."""

    def test_port_and_slots(self):
        opts, _ = parse_opts(argv=['splash', '-p', '9999', '-s', '5'])
        self.assertEqual(opts.port, 9999)
        self.assertEqual(opts.slots, 5)

    def test_verbosity(self):
        opts, _ = parse_opts(argv=['splash', '-v', '3'])
        self.assertEqual(opts.verbosity, 3)

    def test_browser_engines_default_is_list(self):
        opts, _ = parse_opts(argv=['splash'])
        self.assertIsInstance(opts.browser_engines, list)

    def test_browser_engines_explicit(self):
        opts, _ = parse_opts(argv=['splash', '--browser-engines', 'webkit'])
        self.assertEqual(opts.browser_engines, ['webkit'])


if __name__ == '__main__':
    unittest.main()
