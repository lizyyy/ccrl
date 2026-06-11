from argparse import Namespace
import contextlib
import io
import sys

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

    def test_load_app_across_working_directories(self, tmp_path, monkeypatch):
        # Regression test: when falcon-inspect-app is invoked from a directory
        # other than the one that was current when this CLI module was first
        # imported, the ``module:app`` target must still be resolved relative to
        # the *current* working directory. In addition, a module living in that
        # directory must take precedence over an installed module of the same
        # name (previously ``sys.path.append(os.getcwd())`` placed the cwd last,
        # so a same-named module earlier on sys.path would shadow it).
        module_name = 'falcon_inspect_app_regression'

        # A decoy module of the same name, placed earlier on sys.path to
        # emulate an unrelated installed package. With the old behaviour this
        # decoy would win and load_app would fail.
        decoy_dir = tmp_path / 'decoy'
        decoy_dir.mkdir()
        (decoy_dir / f'{module_name}.py').write_text('app = object()\n')
        monkeypatch.syspath_prepend(str(decoy_dir))

        # The real application, discoverable only via the current working dir.
        app_dir = tmp_path / 'app_dir'
        app_dir.mkdir()
        (app_dir / f'{module_name}.py').write_text(
            'import falcon\n'
            'class _Resource:\n'
            '    def on_get(self, req, resp):\n'
            '        pass\n'
            'app = falcon.App()\n'
            "app.add_route('/regression', _Resource())\n"
        )
        monkeypatch.chdir(app_dir)
        monkeypatch.delitem(sys.modules, module_name, raising=False)

        parser = inspect_app.make_parser()
        args = Namespace(
            app_module=f'{module_name}:app', route_only=False, verbose=False
        )
        try:
            app = inspect_app.load_app(parser, args)
            assert isinstance(app, App)
            assert app._router.find('/regression') is not None
        finally:
            sys.modules.pop(module_name, None)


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
