import importlib
import os
import wsgiref.validate

import pytest

import falcon
from falcon import testing
import falcon.constants
from falcon.routing import util

FALCON_CUSTOM_HTTP_METHODS = ['FOO', 'BAR']


@pytest.fixture
def resource_things():
    return ThingsResource()


@pytest.fixture
def cleanup_constants():
    # Forcing reload to make sure we used a module import and didn't import
    # the list directly.
    importlib.reload(falcon.constants)
    orig = list(falcon.constants.COMBINED_METHODS)
    yield
    falcon.constants.COMBINED_METHODS = orig

    if 'FALCON_CUSTOM_HTTP_METHODS' in os.environ:
        del os.environ['FALCON_CUSTOM_HTTP_METHODS']


@pytest.fixture
def custom_http_client(asgi, util, request, cleanup_constants, resource_things):
    falcon.constants.COMBINED_METHODS += FALCON_CUSTOM_HTTP_METHODS

    app = util.create_app(asgi)
    app.add_route('/things', resource_things)
    return testing.TestClient(app)


class ThingsResource:
    def __init__(self):
        self.called = False

        # Test non-callable attribute
        self.on_patch = {}

    # Field names ordered differently than in uri template
    def on_foo(self, req, resp):
        self.called = True
        self.req, self.resp = req, resp
        resp.status = falcon.HTTP_204


def test_map_http_methods(custom_http_client, resource_things):
    method_map = util.map_http_methods(resource_things)

    assert 'FOO' in method_map
    assert 'BAR' not in method_map


@pytest.mark.parametrize(
    'env_str,expected',
    [
        ('foo', ['FOO']),
        ('FOO', ['FOO']),
        ('FOO,', ['FOO']),
        ('FOO,BAR', ['FOO', 'BAR']),
        ('FOO, BAR', ['FOO', 'BAR']),
        (' foo , BAR ', ['FOO', 'BAR']),
    ],
)
def test_environment_override(
    util, cleanup_constants, resource_things, env_str, expected
):
    if util.HAS_CYTHON:
        pytest.skip(reason='Reloading modules on Cython does not work')

    # Make sure we don't have anything in there
    for method in expected:
        assert method not in falcon.constants.COMBINED_METHODS

    os.environ['FALCON_CUSTOM_HTTP_METHODS'] = env_str

    # Reload module to pick up environment variable methods
    importlib.reload(falcon.constants)

    # Now it should be there
    for method in expected:
        assert method in falcon.constants.COMBINED_METHODS


def test_foo(custom_http_client, resource_things):
    """FOO is a supported method, so returns HTTP_204"""
    custom_http_client.app.add_route('/things', resource_things)

    def s():
        return custom_http_client.simulate_request(path='/things', method='FOO')

    if not custom_http_client.app._ASGI:
        with pytest.warns(wsgiref.validate.WSGIWarning):
            response = s()
    else:
        response = s()

    assert 'FOO' in falcon.constants.COMBINED_METHODS
    assert response.status == falcon.HTTP_204
    assert response.status_code == 204
    assert resource_things.called


def test_bar(custom_http_client, resource_things):
    """BAR is not supported by ResourceThing"""
    custom_http_client.app.add_route('/things', resource_things)

    def s():
        return custom_http_client.simulate_request(path='/things', method='BAR')

    if not custom_http_client.app._ASGI:
        with pytest.warns(wsgiref.validate.WSGIWarning):
            response = s()
    else:
        response = s()

    assert 'BAR' in falcon.constants.COMBINED_METHODS
    assert response.status == falcon.HTTP_405
    assert response.status_code == 405


class GetFooResource:
    """Implements one standard (GET) and one custom (FOO) responder."""

    def on_get(self, req, resp):
        resp.status = falcon.HTTP_200

    def on_foo(self, req, resp):
        resp.status = falcon.HTTP_204


def test_custom_method_allow_consistency(custom_http_client):
    """A custom method is reflected consistently across the routing chain.

    The same custom method must show up in (a) actual request dispatch,
    (b) the default OPTIONS ``Allow`` header, and (c) the ``Allow`` header of
    a 405 response, so that what the server advertises matches what it
    actually accepts.
    """
    custom_http_client.app.add_route('/gf', GetFooResource())
    is_wsgi = not custom_http_client.app._ASGI

    def simulate(method):
        # Non-standard methods trigger a wsgiref WSGIWarning under WSGI only.
        if is_wsgi:
            with pytest.warns(wsgiref.validate.WSGIWarning):
                return custom_http_client.simulate_request(path='/gf', method=method)
        return custom_http_client.simulate_request(path='/gf', method=method)

    # (a) The custom method is actually routed to its responder.
    assert simulate('FOO').status_code == 204

    # (b) The default OPTIONS responder advertises the custom method.
    #     OPTIONS itself is intentionally excluded from its own Allow header.
    resp_options = custom_http_client.simulate_request(path='/gf', method='OPTIONS')
    allow_options = {m.strip() for m in resp_options.headers['Allow'].split(', ')}
    assert allow_options == {'GET', 'FOO'}

    # (c) A 405 for a registered-but-unimplemented method advertises the same
    #     supported methods (plus OPTIONS, which 405 does include).
    resp_405 = simulate('BAR')
    assert resp_405.status_code == 405
    allow_405 = {m.strip() for m in resp_405.headers['Allow'].split(', ')}
    assert allow_405 == {'GET', 'FOO', 'OPTIONS'}
    assert allow_405 == allow_options | {'OPTIONS'}


def test_is_decorable_responder_name(util, cleanup_constants):
    """Responder-name decorability is resolved against runtime methods."""
    if util.HAS_CYTHON:
        pytest.skip(reason='Reloading modules on Cython does not work')

    import falcon.hooks

    falcon.constants.COMBINED_METHODS += ['FOO']

    # A custom method registered at runtime is now recognized.
    assert falcon.hooks._is_decorable_responder_name('on_foo')
    assert falcon.hooks._is_decorable_responder_name('on_foo_suffix')

    # Standard methods continue to be recognized.
    assert falcon.hooks._is_decorable_responder_name('on_get')
    assert falcon.hooks._is_decorable_responder_name('on_get_collection')

    # Names that do not map to a supported method are not decorable.
    assert not falcon.hooks._is_decorable_responder_name('on_bar')
    assert not falcon.hooks._is_decorable_responder_name('on_notamethod')

    # on_request is handled by a separate path, not as a regular responder.
    assert not falcon.hooks._is_decorable_responder_name('on_request')


def test_custom_method_class_level_hooks(util, cleanup_constants):
    """Class-level hooks are applied to custom-method responders.

    Regression test: the responder-name pattern used to be frozen at import
    time, so class-level ``@before``/``@after`` hooks silently skipped custom
    methods registered at runtime while still wrapping standard methods.
    """
    if util.HAS_CYTHON:
        pytest.skip(reason='Reloading modules on Cython does not work')

    falcon.constants.COMBINED_METHODS += ['FOO']

    before_calls = []
    after_calls = []

    @falcon.before(lambda req, resp, resource, params: before_calls.append(req.method))
    @falcon.after(lambda req, resp, resource: after_calls.append(req.method))
    class HookedResource:
        def on_get(self, req, resp):
            resp.status = falcon.HTTP_200

        def on_foo(self, req, resp):
            resp.status = falcon.HTTP_204

    app = falcon.App()
    app.add_route('/hooked', HookedResource())
    client = testing.TestClient(app)

    client.simulate_get('/hooked')
    with pytest.warns(wsgiref.validate.WSGIWarning):
        custom = client.simulate_request(path='/hooked', method='FOO')

    assert custom.status_code == 204
    # The custom method is wrapped just like the standard method.
    assert before_calls == ['GET', 'FOO']
    assert after_calls == ['GET', 'FOO']
