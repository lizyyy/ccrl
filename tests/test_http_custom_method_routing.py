import importlib
import os
import warnings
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

    response = custom_http_client.simulate_request(path='/things', method='FOO')

    assert 'FOO' in falcon.constants.COMBINED_METHODS
    assert response.status == falcon.HTTP_204
    assert response.status_code == 204
    assert resource_things.called


def test_bar(custom_http_client, resource_things):
    """BAR is not supported by ResourceThing, so returns 405."""
    custom_http_client.app.add_route('/things', resource_things)

    response = custom_http_client.simulate_request(path='/things', method='BAR')

    assert 'BAR' in falcon.constants.COMBINED_METHODS
    assert response.status == falcon.HTTP_405
    assert response.status_code == 405


def test_custom_method_no_wsgi_warning(custom_http_client, resource_things):
    """Custom methods in COMBINED_METHODS should not trigger WSGIWarning."""
    custom_http_client.app.add_route('/things', resource_things)

    if custom_http_client.app._ASGI:
        pytest.skip('WSGI validation only applies to WSGI apps')

    with warnings.catch_warnings(record=True) as caught:
        warnings.simplefilter('always')
        custom_http_client.simulate_request(path='/things', method='FOO')
        custom_http_client.simulate_request(path='/things', method='BAR')

    wsgi_warnings = [
        w for w in caught
        if issubclass(w.category, wsgiref.validate.WSGIWarning)
        and 'REQUEST_METHOD' in str(w.message)
    ]
    assert len(wsgi_warnings) == 0, (
        f'Expected no WSGIWarning for custom methods in COMBINED_METHODS, '
        f'but got: {[str(w.message) for w in wsgi_warnings]}'
    )


def test_options_allow_header_includes_options(custom_http_client, resource_things):
    """The auto-generated OPTIONS responder should include OPTIONS in Allow."""
    custom_http_client.app.add_route('/things', resource_things)

    response = custom_http_client.simulate_options('/things')
    assert response.status == falcon.HTTP_200

    allow = response.headers.get('Allow', '')
    allow_methods = {m.strip() for m in allow.split(',')}

    # OPTIONS should be included in the Allow header
    assert 'OPTIONS' in allow_methods
    # FOO is implemented
    assert 'FOO' in allow_methods


def test_allow_header_consistency_between_options_and_405(
    custom_http_client, resource_things
):
    """OPTIONS Allow header and 405 Allow header must be consistent."""
    custom_http_client.app.add_route('/things', resource_things)

    # Get Allow from OPTIONS response
    options_resp = custom_http_client.simulate_options('/things')
    options_allow = options_resp.headers.get('Allow', '')

    # Get Allow from 405 response (BAR is registered but not implemented)
    bar_resp = custom_http_client.simulate_request(path='/things', method='BAR')
    assert bar_resp.status == falcon.HTTP_405
    bar_allow = bar_resp.headers.get('Allow', '')

    # Both should advertise the same set of allowed methods
    options_methods = {m.strip() for m in options_allow.split(',')}
    bar_methods = {m.strip() for m in bar_allow.split(',')}

    assert options_methods == bar_methods, (
        f'OPTIONS Allow ({options_allow}) does not match '
        f'405 Allow ({bar_allow})'
    )


def test_allow_header_consistency_with_standard_methods(cleanup_constants):
    """Allow headers should be consistent for resources with only standard methods."""
    class StandardResource:
        def on_get(self, req, resp):
            resp.status = falcon.HTTP_200

        def on_post(self, req, resp):
            resp.status = falcon.HTTP_201

    app = falcon.App()
    app.add_route('/items', StandardResource())
    client = testing.TestClient(app)

    options_resp = client.simulate_options('/items')
    put_resp = client.simulate_put('/items')

    options_allow = {m.strip() for m in options_resp.headers['Allow'].split(',')}
    put_allow = {m.strip() for m in put_resp.headers['Allow'].split(',')}

    assert options_allow == put_allow
    assert 'GET' in options_allow
    assert 'POST' in options_allow
    assert 'OPTIONS' in options_allow


def test_custom_method_allow_consistency_multiple_resources(
    custom_http_client, resource_things, cleanup_constants
):
    """Allow headers should be consistent across multiple resources with custom methods."""
    class AnotherResource:
        def on_get(self, req, resp):
            resp.status = falcon.HTTP_200

        def on_bar(self, req, resp):
            resp.status = falcon.HTTP_200

    custom_http_client.app.add_route('/things', resource_things)
    custom_http_client.app.add_route('/other', AnotherResource())

    for path in ['/things', '/other']:
        options_resp = custom_http_client.simulate_options(path)
        options_allow = {m.strip() for m in options_resp.headers['Allow'].split(',')}

        # Send a method not implemented by this resource
        method = 'BAR' if path == '/things' else 'FOO'
        method_resp = custom_http_client.simulate_request(path=path, method=method)
        assert method_resp.status == falcon.HTTP_405
        method_allow = {m.strip() for m in method_resp.headers['Allow'].split(',')}

        assert options_allow == method_allow, (
            f'For {path}: OPTIONS Allow ({options_allow}) != '
            f'405 Allow ({method_allow})'
        )
