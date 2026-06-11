import io

import pytest

import falcon
from falcon import App
from falcon import status_codes
from falcon import testing
from falcon.util.sync import async_to_sync

try:
    import msgpack
except ImportError:
    msgpack = None


class CustomCookies:
    def items(self):
        return [('foo', 'bar'), ('baz', 'foo')]


def another_dummy_wsgi_app(environ, start_response):
    start_response(status_codes.HTTP_OK, [('Content-Type', 'text/plain')])

    yield b'It works!'


def test_testing_client_handles_wsgi_generator_app():
    client = testing.TestClient(another_dummy_wsgi_app)

    response = client.simulate_get('/nevermind')

    assert response.status == status_codes.HTTP_OK
    assert response.text == 'It works!'


@pytest.mark.parametrize(
    'items',
    [
        (),
        (b'1',),
        (b'1', b'2'),
        (b'Hello, ', b'World', b'!\n'),
    ],
)
def test_closed_wsgi_iterable(items):
    assert tuple(testing.closed_wsgi_iterable(items)) == items


@pytest.mark.parametrize(
    'version, valid',
    [
        ('1', True),
        ('1.0', True),
        ('1.1', True),
        ('2', True),
        ('2.0', True),
        ('', False),
        ('0', False),
        ('1.2', False),
        ('2.1', False),
        ('3', False),
        ('3.1', False),
        ('11', False),
        ('22', False),
    ],
)
def test_simulate_request_http_version(version, valid):
    app = App()

    if valid:
        testing.simulate_request(app, http_version=version)
    else:
        with pytest.raises(ValueError):
            testing.simulate_request(app, http_version=version)


def test_simulate_request_content_type():
    class Foo:
        def on_post(self, req, resp):
            resp.text = req.content_type

    app = App()
    app.add_route('/', Foo())

    headers = {'Content-Type': falcon.MEDIA_TEXT}

    result = testing.simulate_post(app, '/', headers=headers)
    assert result.text == falcon.MEDIA_TEXT

    result = testing.simulate_post(app, '/', content_type=falcon.MEDIA_HTML)
    assert result.text == falcon.MEDIA_HTML

    result = testing.simulate_post(
        app, '/', content_type=falcon.MEDIA_HTML, headers=headers
    )
    assert result.text == falcon.MEDIA_HTML

    result = testing.simulate_post(app, '/', json={})
    assert result.text == falcon.MEDIA_JSON

    result = testing.simulate_post(app, '/', json={}, content_type=falcon.MEDIA_HTML)
    assert result.text == falcon.MEDIA_HTML

    result = testing.simulate_post(app, '/', json={}, headers=headers)
    assert result.text == falcon.MEDIA_TEXT

    result = testing.simulate_post(
        app, '/', json={}, headers=headers, content_type=falcon.MEDIA_HTML
    )
    assert result.text == falcon.MEDIA_HTML


@pytest.mark.skipif(msgpack is None, reason='msgpack is not installed')
@pytest.mark.parametrize(
    'json_doc, msgpack_doc, expected_content_type',
    [
        ({}, None, falcon.MEDIA_JSON),
        (None, {}, falcon.MEDIA_MSGPACK),
        ({}, {}, falcon.MEDIA_MSGPACK),
    ],
)
@pytest.mark.parametrize(
    'content_type, headers',
    [
        (None, None),
        (falcon.MEDIA_HTML, None),
        (None, {'Content-Type': falcon.MEDIA_TEXT}),
        (falcon.MEDIA_HTML, {'Content-Type': falcon.MEDIA_TEXT}),
    ],
)
def test_simulate_request_msgpack_content_type(
    json_doc, msgpack_doc, expected_content_type, content_type, headers
):
    class Foo:
        def on_post(self, req, resp):
            resp.text = req.content_type

    app = App()
    app.add_route('/', Foo())

    # NOTE(vytas): An explicit Content-Type (via content_type kwarg or the
    #   headers mapping) always takes precedence over the implicit defaults
    #   that json/msgpack would otherwise apply.
    if content_type is not None:
        expected_content_type = content_type
    elif headers is not None:
        expected_content_type = headers['Content-Type']

    result = testing.simulate_post(
        app,
        '/',
        json=json_doc,
        msgpack=msgpack_doc,
        content_type=content_type,
        headers=headers,
    )
    assert result.text == expected_content_type


@pytest.mark.skipif(msgpack is None, reason='msgpack is not installed')
@pytest.mark.parametrize(
    'media',
    [
        True,
        42,
        3.14,
        'Hello, World!',
        b'binary string',
        [1, 2, 3, 'four'],
        {'key': 'value'},
        {'nested': {'list': [1, 2, 3], 'unicode': 'caf\xe9 \U0001f600'}},
    ],
)
def test_simulate_request_msgpack_body(asgi, util, media):
    captured = {}

    if asgi:

        class Resource:
            async def on_post(self, req, resp):
                captured['body'] = await req.stream.read()

    else:

        class Resource:
            def on_post(self, req, resp):
                captured['body'] = req.bounded_stream.read()

    app = util.create_app(asgi)
    app.add_route('/', Resource())

    result = testing.simulate_post(app, '/', msgpack=media)

    assert result.status_code == 200
    assert captured['body'] == msgpack.packb(media, use_bin_type=True)
    assert msgpack.unpackb(captured['body'], raw=False) == media


@pytest.mark.skipif(msgpack is None, reason='msgpack is not installed')
def test_simulate_request_msgpack_overrides_body(asgi, util):
    captured = {}

    if asgi:

        class Resource:
            async def on_post(self, req, resp):
                captured['body'] = await req.stream.read()

    else:

        class Resource:
            def on_post(self, req, resp):
                captured['body'] = req.bounded_stream.read()

    app = util.create_app(asgi)
    app.add_route('/', Resource())

    testing.simulate_post(app, '/', body='ignored', msgpack={'real': True})

    assert captured['body'] == msgpack.packb({'real': True}, use_bin_type=True)


@pytest.mark.parametrize('mode', ['wsgi', 'asgi'])
def test_simulate_body_json_content_type_priority(util, mode):
    """Regression: explicit content_type must win over json/msgpack defaults.

    When body, json, msgpack and a custom Content-Type are all provided
    simultaneously, the body should come from the highest-priority body source
    (msgpack > json > body) while the Content-Type should respect the
    explicitly specified value (content_type / headers['Content-Type']).
    """
    captured = {}

    asgi = mode == 'asgi'

    if asgi:

        class Resource:
            async def on_post(self, req, resp):
                captured['body'] = await req.stream.read()
                captured['content_type'] = req.content_type

    else:

        class Resource:
            def on_post(self, req, resp):
                captured['body'] = req.bounded_stream.read()
                captured['content_type'] = req.content_type

    app = util.create_app(asgi)
    app.add_route('/', Resource())

    # -- json + explicit content_type (kwarg) --
    testing.simulate_post(
        app, '/', json={'key': 'value'}, content_type='text/plain'
    )
    assert captured['body'] == b'{"key": "value"}'
    assert captured['content_type'] == 'text/plain'

    # -- json + explicit Content-Type in headers --
    testing.simulate_post(
        app,
        '/',
        json={'key': 'value'},
        headers={'Content-Type': 'text/html'},
    )
    assert captured['body'] == b'{"key": "value"}'
    assert captured['content_type'] == 'text/html'

    # -- json + both content_type kwarg and headers Content-Type --
    testing.simulate_post(
        app,
        '/',
        json={'key': 'value'},
        content_type='text/plain',
        headers={'Content-Type': 'text/html'},
    )
    assert captured['body'] == b'{"key": "value"}'
    # content_type kwarg takes precedence over headers
    assert captured['content_type'] == 'text/plain'

    # -- json without explicit content_type: json default applies --
    testing.simulate_post(app, '/', json={'key': 'value'})
    assert captured['body'] == b'{"key": "value"}'
    assert captured['content_type'] == falcon.MEDIA_JSON


@pytest.mark.skipif(msgpack is None, reason='msgpack is not installed')
@pytest.mark.parametrize('mode', ['wsgi', 'asgi'])
def test_simulate_msgpack_content_type_priority(util, mode):
    """Regression: explicit content_type must win over msgpack default."""
    captured = {}

    asgi = mode == 'asgi'

    if asgi:

        class Resource:
            async def on_post(self, req, resp):
                captured['body'] = await req.stream.read()
                captured['content_type'] = req.content_type

    else:

        class Resource:
            def on_post(self, req, resp):
                captured['body'] = req.bounded_stream.read()
                captured['content_type'] = req.content_type

    app = util.create_app(asgi)
    app.add_route('/', Resource())

    expected_body = msgpack.packb({'real': True}, use_bin_type=True)

    # -- msgpack + explicit content_type (kwarg) --
    testing.simulate_post(
        app, '/', msgpack={'real': True}, content_type='text/plain'
    )
    assert captured['body'] == expected_body
    assert captured['content_type'] == 'text/plain'

    # -- msgpack + explicit Content-Type in headers --
    testing.simulate_post(
        app,
        '/',
        msgpack={'real': True},
        headers={'Content-Type': 'text/html'},
    )
    assert captured['body'] == expected_body
    assert captured['content_type'] == 'text/html'

    # -- msgpack without explicit content_type: msgpack default applies --
    testing.simulate_post(app, '/', msgpack={'real': True})
    assert captured['body'] == expected_body
    assert captured['content_type'] == falcon.MEDIA_MSGPACK


@pytest.mark.skipif(msgpack is None, reason='msgpack is not installed')
@pytest.mark.parametrize('mode', ['wsgi', 'asgi'])
def test_simulate_all_body_params_with_content_type(util, mode):
    """Regression: all four body/content-type params at once.

    When body, json, msgpack, and content_type are all provided simultaneously,
    the body should come from msgpack (highest priority) and the Content-Type
    should come from the explicit content_type kwarg.
    """
    captured = {}

    asgi = mode == 'asgi'

    if asgi:

        class Resource:
            async def on_post(self, req, resp):
                captured['body'] = await req.stream.read()
                captured['content_type'] = req.content_type
                captured['x_custom'] = req.get_header('X-Custom')

    else:

        class Resource:
            def on_post(self, req, resp):
                captured['body'] = req.bounded_stream.read()
                captured['content_type'] = req.content_type
                captured['x_custom'] = req.get_header('X-Custom')

    app = util.create_app(asgi)
    app.add_route('/', Resource())

    expected_body = msgpack.packb({'real': True}, use_bin_type=True)

    # All four params at once
    testing.simulate_post(
        app,
        '/',
        body='raw body ignored',
        json={'also': 'ignored'},
        msgpack={'real': True},
        content_type='application/x-custom',
        headers={'X-Custom': 'preserved', 'Content-Type': 'text/also-ignored'},
    )
    assert captured['body'] == expected_body
    # content_type kwarg wins over headers['Content-Type']
    assert captured['content_type'] == 'application/x-custom'
    # Other headers are preserved
    assert captured['x_custom'] == 'preserved'


@pytest.mark.parametrize('mode', ['wsgi', 'asgi'])
def test_simulate_body_with_explicit_content_type(util, mode):
    """When only body and content_type are provided, both should be used as-is."""
    captured = {}

    asgi = mode == 'asgi'

    if asgi:

        class Resource:
            async def on_post(self, req, resp):
                captured['body'] = await req.stream.read()
                captured['content_type'] = req.content_type

    else:

        class Resource:
            def on_post(self, req, resp):
                captured['body'] = req.bounded_stream.read()
                captured['content_type'] = req.content_type

    app = util.create_app(asgi)
    app.add_route('/', Resource())

    testing.simulate_post(
        app, '/', body=b'raw bytes', content_type='application/octet-stream'
    )
    assert captured['body'] == b'raw bytes'
    assert captured['content_type'] == 'application/octet-stream'


@pytest.mark.parametrize('mode', ['wsgi', 'asgi', 'asgi-stream'])
def test_content_type(util, mode):
    class Responder:
        def on_get(self, req, resp):
            resp.content_type = req.content_type

    app = util.create_app('asgi' in mode)
    app.add_route('/', Responder())

    if 'stream' in mode:

        async def go():
            async with testing.ASGIConductor(app) as ac:
                async with ac.simulate_get_stream(
                    '/', content_type='my-content-type'
                ) as r:
                    assert r.content_type == 'my-content-type'
            return 1

        assert async_to_sync(go) == 1
    else:
        client = testing.TestClient(app)
        res = client.simulate_get('/', content_type='foo-content')
        assert res.content_type == 'foo-content'


@pytest.mark.parametrize('cookies', [{'foo': 'bar', 'baz': 'foo'}, CustomCookies()])
def test_create_environ_cookies(cookies):
    environ = testing.create_environ(cookies=cookies)

    assert environ['HTTP_COOKIE'] in ('foo=bar; baz=foo', 'baz=foo; foo=bar')


def test_create_environ_cookies_options_method():
    environ = testing.create_environ(method='OPTIONS', cookies={'foo': 'bar'})

    assert 'HTTP_COOKIE' not in environ


def test_cookies_jar():
    class Foo:
        def on_get(self, req, resp):
            # NOTE(myusko): In the future we shouldn't change the cookie
            #             a test depends on the input.
            # NOTE(kgriffs): This is the only test that uses a single
            #   cookie (vs. multiple) as input; if this input ever changes,
            #   a separate test will need to be added to explicitly verify
            #   this use case.
            resp.set_cookie('has_permission', 'true')

        def on_post(self, req, resp):
            if req.cookies['has_permission'] == 'true':
                resp.status = falcon.HTTP_200
            else:
                resp.status = falcon.HTTP_403

    app = App()
    app.add_route('/jars', Foo())

    client = testing.TestClient(app)

    response_one = client.simulate_get('/jars')
    response_two = client.simulate_post('/jars', cookies=response_one.cookies)

    assert response_two.status == falcon.HTTP_200


def test_create_environ_default_ua():
    default_ua = 'falcon-client/' + falcon.__version__

    environ = testing.create_environ()
    assert environ['HTTP_USER_AGENT'] == default_ua

    req = falcon.request.Request(environ)
    assert req.user_agent == default_ua


def test_create_environ_default_ua_override():
    ua = 'curl/7.64.1'

    environ = testing.create_environ(headers={'user-agent': ua})
    assert environ['HTTP_USER_AGENT'] == ua

    req = falcon.request.Request(environ)
    assert req.user_agent == ua


def test_create_environ_preserve_raw_uri():
    uri = '/cache/http%3A%2F%2Ffalconframework.org/status'
    environ = testing.create_environ(path=uri)
    assert environ['PATH_INFO'] == '/cache/http://falconframework.org/status'
    assert environ['RAW_URI'] == uri


def test_missing_header_is_none():
    req = testing.create_req()
    assert req.auth is None


@pytest.mark.parametrize(
    'method', ['DELETE', 'GET', 'HEAD', 'LOCK', 'OPTIONS', 'PATCH', 'POST', 'PUT']
)
def test_client_simulate_aliases(asgi, method, util):
    def capture_method(req, resp):
        resp.content_type = falcon.MEDIA_TEXT
        resp.text = req.method

    app = util.create_app(asgi)
    app.add_sink(capture_method)

    client = testing.TestClient(app)
    if method == 'LOCK':
        result = client.request(method, '/')
    else:
        simulate_alias = getattr(client, method.lower())
        result = simulate_alias('/')

    assert result.status_code == 200
    expected = '' if method == 'HEAD' else method
    assert result.text == expected


def test_deprecated_httpnow():
    with pytest.warns(
        falcon.util.DeprecatedWarning, match='Use `falcon.util.http_now` instead.'
    ):
        now = testing.httpnow()
    assert now


def test_deprecated_redirected():
    with pytest.warns(
        falcon.util.DeprecatedWarning,
        match='Please use contextlib.redirect_stdout and '
        'contextlib.redirect_stderr instead.',
    ):
        output = io.StringIO()
        with testing.redirected(stdout=output):
            print('test output')
    assert output.getvalue() == 'test output\n'
