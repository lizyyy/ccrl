from argparse import Namespace
import contextlib
import io
import sys
import textwrap

import pytest

from falcon import App
from falcon import inspect
import falcon.asgi
from falcon.cmd import inspect_app

_WIN32 = sys.platform.startswith('win')

# NOTE(vytas): This is not the cleanest way to import as we lack __init__.py,
#   but it works as pytest (when operating in the default "prepend" import mode)
#   inserts the directory of every test file into sys.path.
_MODULE = 'test_cmd_inspect_app'


class DummyResource:
    def on_get(self, req, resp):
        resp.text = 'Test\n'
        resp.status = '200 OK'


class DummyResourceAsync:
    async def on_get(self, req, resp):
        resp.text = 'Test\n'
        resp.status = '200 OK'


def create_app(asgi):
    app_cls = falcon.asgi.App if asgi else App
    return app_cls()


def make_app(asgi=False):
    app = create_app(asgi)
    app.add_route('/test', DummyResourceAsync() if asgi else DummyResource())

    return app


_APP = make_app()


@pytest.fixture
def app(asgi):
    return make_app(asgi)


class TestMakeParser:
    @pytest.mark.parametrize(
        'args, exp',
        (
            (
                ['foo'],
                Namespace(
                    app_module='foo', route_only=False, verbose=False, internal=False
                ),
            ),
            (
                ['foo', '-r'],
                Namespace(
                    app_module='foo', route_only=True, verbose=False, internal=False
                ),
            ),
            (
                ['foo', '--route_only'],
                Namespace(
                    app_module='foo', route_only=True, verbose=False, internal=False
                ),
            ),
            (
                ['foo', '-v'],
                Namespace(
                    app_module='foo', route_only=False, verbose=True, internal=False
                ),
            ),
            (
                ['foo', '--verbose'],
                Namespace(
                    app_module='foo', route_only=False, verbose=True, internal=False
                ),
            ),
            (
                ['foo', '-i'],
                Namespace(
                    app_module='foo', route_only=False, verbose=False, internal=True
                ),
            ),
            (
                ['foo', '--internal'],
                Namespace(
                    app_module='foo', route_only=False, verbose=False, internal=True
                ),
            ),
            (
                ['foo', '-r', '-v', '-i'],
                Namespace(
                    app_module='foo', route_only=True, verbose=True, internal=True
                ),
            ),
        ),
    )
    def test_make_parser(self, args, exp):
        parser = inspect_app.make_parser()
        actual = parser.parse_args(args)
        assert actual == exp

    def test_make_parser_error(self):
        parser = inspect_app.make_parser()
        with pytest.raises(SystemExit):
            parser.parse_args([])


class TestLoadApp:
    @pytest.mark.parametrize('name', ('_APP', 'make_app'))
    def test_load_app(self, name):
        parser = inspect_app.make_parser()
        args = Namespace(
            app_module=f'{_MODULE}:{name}', route_only=False, verbose=False
        )
        app = inspect_app.load_app(parser, args)
        assert isinstance(app, App)
        assert app._router.find('/test') is not None

    @pytest.mark.parametrize(
        'name',
        (
            'foo',  # not exists
            '_MODULE',  # not callable and not app
            'DummyResource',  # callable and not app
        ),
    )
    def test_load_app_error(self, name):
        parser = inspect_app.make_parser()
        args = Namespace(
            app_module=f'{_MODULE}:{name}', route_only=False, verbose=False
        )
        with pytest.raises(SystemExit):
            inspect_app.load_app(parser, args)

    def test_load_app_module_error(self):
        parser = inspect_app.make_parser()
        args = Namespace(app_module='foo', route_only=False, verbose=False)
        with pytest.raises(SystemExit):
            inspect_app.load_app(parser, args)


@pytest.mark.skipif(sys.version_info < (3, 6), reason='dict order is not stable')
@pytest.mark.parametrize('verbose', (True, False), ids=['verbose', 'not-verbose'])
@pytest.mark.parametrize('internal', (True, False), ids=['internal', 'not-internal'])
class TestMain:
    def check(self, actual, expect):
        if _WIN32:
            # windows randomly returns the driver name as lowercase
            assert actual.casefold() == expect.casefold()
        else:
            assert actual == expect

    def test_routes_only(self, verbose, internal, monkeypatch):
        args = ['some-file.py', '{}:{}'.format(_MODULE, '_APP'), '-r']
        if verbose:
            args.append('-v')
        if internal:
            args.append('-i')
        monkeypatch.setattr('sys.argv', args)
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            inspect_app.main()
        routes = inspect.inspect_routes(_APP)
        sv = inspect.StringVisitor(verbose, internal)
        expect = '\n'.join([sv.process(r) for r in routes])
        self.check(output.getvalue().strip(), expect)

    def test_inspect(self, verbose, internal, monkeypatch):
        args = ['some-file.py', '{}:{}'.format(_MODULE, '_APP')]
        if verbose:
            args.append('-v')
        if internal:
            args.append('-i')
        monkeypatch.setattr('sys.argv', args)
        output = io.StringIO()
        with contextlib.redirect_stdout(output):
            inspect_app.main()
        ins = inspect.inspect_app(_APP)
        self.check(output.getvalue().strip(), ins.to_string(verbose, internal))


def test_route_main(monkeypatch):
    called = False

    def mock():
        nonlocal called
        called = True

    monkeypatch.setattr(inspect_app, 'main', mock)
    output = io.StringIO()
    with contextlib.redirect_stderr(output):
        with pytest.raises(SystemExit):
            inspect_app.route_main()

    assert 'no longer supported' in output.getvalue()
    assert not called


_APP_SOURCE = textwrap.dedent(
    """\
    import falcon

    class _R:
        def on_get(self, req, resp):
            resp.text = 'ok'

    app = falcon.App()
    app.add_route('/test', _R())
    """
)


class TestLoadAppFromOtherDirectory:
    """Regression: ``falcon-inspect-app`` must locate the target module even
    when the module's directory is not already on ``sys.path`` (e.g. when the
    installed script is invoked from a project that is not on PYTHONPATH).
    """

    def test_plain_module_not_on_sys_path(self, tmp_path, monkeypatch):
        """A simple ``myapp:app`` in cwd must load even when cwd is absent
        from ``sys.path``."""
        app_dir = tmp_path / 'appdir'
        app_dir.mkdir()
        (app_dir / 'myapp.py').write_text(_APP_SOURCE)

        monkeypatch.chdir(app_dir)

        # Simulate an environment where cwd is NOT on sys.path (e.g. the
        # script was installed globally and the project dir was never added).
        monkeypatch.setattr(
            sys, 'path', [p for p in sys.path if str(app_dir) not in p]
        )

        parser = inspect_app.make_parser()
        args = Namespace(app_module='myapp:app', route_only=False, verbose=False)
        loaded = inspect_app.load_app(parser, args)

        assert isinstance(loaded, App)
        assert loaded._router.find('/test') is not None

    def test_dotted_module_not_on_sys_path(self, tmp_path, monkeypatch):
        """A dotted ``myproject.wsgi:app`` must load from cwd even when cwd
        is absent from ``sys.path``."""
        project = tmp_path / 'project'
        pkg = project / 'myproject'
        pkg.mkdir(parents=True)
        (pkg / '__init__.py').write_text('')
        (pkg / 'wsgi.py').write_text(_APP_SOURCE)

        monkeypatch.chdir(project)

        monkeypatch.setattr(
            sys, 'path', [p for p in sys.path if str(project) not in p]
        )

        parser = inspect_app.make_parser()
        args = Namespace(
            app_module='myproject.wsgi:app', route_only=False, verbose=False
        )
        loaded = inspect_app.load_app(parser, args)

        assert isinstance(loaded, App)
        assert loaded._router.find('/test') is not None

    def test_same_name_module_not_shadowed(self, tmp_path, monkeypatch):
        """When a same-named module exists elsewhere on ``sys.path``, the
        one resolved from cwd must take priority."""

        # The *real* app lives in cwd.
        app_dir = tmp_path / 'appdir'
        app_dir.mkdir()
        (app_dir / 'shadowed.py').write_text(_APP_SOURCE)

        # A decoy with the same name lives in a directory that is already on
        # sys.path *before* our fix runs.
        decoy_dir = tmp_path / 'decoy'
        decoy_dir.mkdir()
        (decoy_dir / 'shadowed.py').write_text(
            'foo = 42\n'
        )

        monkeypatch.chdir(app_dir)

        # Place decoy at the front of sys.path so that a naive import would
        # pick up the decoy instead of the real app.
        clean_path = [p for p in sys.path if str(app_dir) not in p]
        clean_path.insert(0, str(decoy_dir))
        monkeypatch.setattr(sys, 'path', clean_path)

        parser = inspect_app.make_parser()
        args = Namespace(
            app_module='shadowed:app', route_only=False, verbose=False
        )
        loaded = inspect_app.load_app(parser, args)
        assert isinstance(loaded, App)
        assert loaded._router.find('/test') is not None
