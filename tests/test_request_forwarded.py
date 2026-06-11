import pytest


def test_no_forwarded_headers(asgi, util):
    req = util.create_req(
        asgi, host='example.com', path='/languages', root_path='backoffice'
    )

    assert req.forwarded is None
    assert req.forwarded_uri == req.uri
    assert req.forwarded_uri == 'http://example.com/backoffice/languages'
    assert req.forwarded_prefix == 'http://example.com/backoffice'


def test_no_forwarded_headers_with_port(asgi, util):
    req = util.create_req(
        asgi, host='example.com', port=8000, path='/languages', root_path='backoffice'
    )

    assert req.forwarded is None
    assert req.forwarded_uri == req.uri
    assert req.forwarded_uri == 'http://example.com:8000/backoffice/languages'
    assert req.forwarded_prefix == 'http://example.com:8000/backoffice'


def test_x_forwarded_host(asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy.suchtesting.com',
        path='/languages',
        headers={'X-Forwarded-Host': 'something.org'},
    )

    assert req.forwarded is None
    assert req.forwarded_host == 'something.org'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'http://something.org/languages'
    assert req.forwarded_prefix == 'http://something.org'
    assert req.forwarded_prefix == 'http://something.org'  # Check cached value


def test_x_forwarded_host_with_port(asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy.suchtesting.com',
        path='/languages',
        headers={'X-Forwarded-Host': 'something.org:8000'},
    )

    assert req.forwarded is None
    assert req.forwarded_host == 'something.org:8000'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'http://something.org:8000/languages'
    assert req.forwarded_prefix == 'http://something.org:8000'
    assert req.forwarded_prefix == 'http://something.org:8000'  # Check cached value


def test_x_forwarded_proto(asgi, util):
    req = util.create_req(
        asgi,
        host='example.org',
        path='/languages',
        headers={'X-Forwarded-Proto': 'HTTPS'},
    )

    assert req.forwarded is None
    assert req.forwarded_scheme == 'https'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'https://example.org/languages'
    assert req.forwarded_prefix == 'https://example.org'


def test_forwarded_host(asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy02.suchtesting.com',
        path='/languages',
        headers={'Forwarded': 'host=something.org , host=suchproxy01.suchtesting.com'},
    )

    assert req.forwarded is not None
    for f in req.forwarded:
        assert f.src is None
        assert f.dest is None
        assert f.scheme is None

    assert req.forwarded[0].host == 'something.org'
    assert req.forwarded[1].host == 'suchproxy01.suchtesting.com'

    assert req.forwarded_host == 'something.org'
    assert req.forwarded_scheme == 'http'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'http://something.org/languages'
    assert req.forwarded_prefix == 'http://something.org'


def test_forwarded_invalid(asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy02.suchtesting.com',
        path='/languages',
        headers={'Forwarded': 'invalid'},
    )

    assert req.forwarded == []

    assert req.forwarded_host == 'suchproxy02.suchtesting.com'
    assert req.forwarded_scheme == 'http'
    assert req.forwarded_uri == req.uri
    assert req.forwarded_prefix == 'http://suchproxy02.suchtesting.com'


def test_forwarded_multiple_params(asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy02.suchtesting.com',
        path='/languages',
        headers={
            'Forwarded': (
                'host=something.org;proto=hTTps;ignore=me;for=108.166.30.185, '
                'by=203.0.113.43;host=suchproxy01.suchtesting.com;proto=httP'
            )
        },
    )

    assert req.forwarded is not None

    assert req.forwarded[0].host == 'something.org'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[0].src == '108.166.30.185'
    assert req.forwarded[0].dest is None

    assert req.forwarded[1].host == 'suchproxy01.suchtesting.com'
    assert req.forwarded[1].scheme == 'http'
    assert req.forwarded[1].src is None
    assert req.forwarded[1].dest == '203.0.113.43'

    assert req.forwarded_scheme == 'https'
    assert req.forwarded_host == 'something.org'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'https://something.org/languages'
    assert req.forwarded_prefix == 'https://something.org'


def test_forwarded_missing_first_hop_host(asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy02.suchtesting.com',
        path='/languages',
        root_path='doge',
        headers={'Forwarded': 'for=108.166.30.185,host=suchproxy01.suchtesting.com'},
    )

    assert req.forwarded[0].host is None
    assert req.forwarded[0].src == '108.166.30.185'

    assert req.forwarded[1].host == 'suchproxy01.suchtesting.com'
    assert req.forwarded[1].src is None

    # NOTE: The first hop only declares "for", so the forwarded host must be
    # taken from the next hop in the chain that declares one, rather than
    # short-circuiting to the origin Host (suchproxy02). The second hop omits
    # "proto", so the scheme still falls back to the request scheme.
    assert req.forwarded_scheme == 'http'
    assert req.forwarded_host == 'suchproxy01.suchtesting.com'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'http://suchproxy01.suchtesting.com/doge/languages'
    assert req.forwarded_prefix == 'http://suchproxy01.suchtesting.com/doge'


def test_forwarded_quote_escaping(asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy02.suchtesting.com',
        path='/languages',
        root_path='doge',
        headers={'Forwarded': 'for="1\\.2\\.3\\.4";some="extra,\\"info\\""'},
    )

    assert req.forwarded[0].host is None
    assert req.forwarded[0].src == '1.2.3.4'


@pytest.mark.parametrize(
    'forwarded, expected_dest',
    [
        ('for=1.2.3.4;by="', None),
        ('for=1.2.3.4;by=4\\.3.2.1thing=blah', '4'),
        ('for=1.2.3.4;by="\\4.3.2.1"thing=blah', '4.3.2.1'),
        ('for=1.2.3.4;by="4.3.2.\\1"thing="blah"', '4.3.2.1'),
        ('for=1.2.3.4;by="4.3.\\2\\.1" thing="blah"', '4.3.2.1'),
    ],
)
def test_escape_malformed_requests(forwarded, expected_dest, asgi, util):
    req = util.create_req(
        asgi,
        host='suchproxy02.suchtesting.com',
        path='/languages',
        root_path='doge',
        headers={'Forwarded': forwarded},
    )

    assert len(req.forwarded) == 1
    assert req.forwarded[0].src == '1.2.3.4'
    assert req.forwarded[0].dest == expected_dest


def test_forwarded_first_hop_quoted_host_with_port(asgi, util):
    # NOTE: Per RFC 7239, a host that includes a port must be transmitted as a
    # quoted-string. The first hop (closest to the client) carries the original
    # host:port and a second hop follows. The quoted value must be unquoted and
    # used verbatim, including the port, for both WSGI and ASGI.
    req = util.create_req(
        asgi,
        host='origin.internal',
        path='/languages',
        root_path='app',
        headers={
            'Forwarded': (
                'host="example.com:8080";proto=https, host=internal.example.com'
            )
        },
    )

    assert req.forwarded[0].host == 'example.com:8080'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[1].host == 'internal.example.com'

    assert req.forwarded_host == 'example.com:8080'
    assert req.forwarded_scheme == 'https'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'https://example.com:8080/app/languages'
    assert req.forwarded_prefix == 'https://example.com:8080/app'


def test_forwarded_quoted_host_with_escaped_chars(asgi, util):
    # NOTE: Quoted-pair escape sequences inside the "host" quoted-string must
    # be un-escaped before the value is exposed via forwarded_host.
    req = util.create_req(
        asgi,
        host='origin.internal',
        path='/languages',
        headers={'Forwarded': 'host="ex\\"ample.com:8080", host=internal'},
    )

    assert req.forwarded[0].host == 'ex"ample.com:8080'
    assert req.forwarded[1].host == 'internal'

    assert req.forwarded_host == 'ex"ample.com:8080'
    assert req.forwarded_uri == 'http://ex"ample.com:8080/languages'


def test_forwarded_skips_hops_without_host_and_proto(asgi, util):
    # NOTE: Regression test. The first hop only records "for", so both the
    # forwarded host and scheme must be taken from the next hop that declares
    # them, instead of short-circuiting to the origin Host/scheme.
    req = util.create_req(
        asgi,
        host='origin.internal',
        path='/languages',
        root_path='app',
        headers={'Forwarded': 'for=1.2.3.4, host=real.example.com;proto=https'},
    )

    assert req.forwarded[0].host is None
    assert req.forwarded[0].scheme is None
    assert req.forwarded[0].src == '1.2.3.4'

    assert req.forwarded[1].host == 'real.example.com'
    assert req.forwarded[1].scheme == 'https'

    assert req.forwarded_host == 'real.example.com'
    assert req.forwarded_scheme == 'https'
    assert req.forwarded_uri != req.uri
    assert req.forwarded_uri == 'https://real.example.com/app/languages'
    assert req.forwarded_prefix == 'https://real.example.com/app'


def test_forwarded_no_host_or_proto_in_any_hop(asgi, util):
    # NOTE: When no hop declares "host"/"proto" (only "for"), the values must
    # fall back to the origin Host and the request scheme.
    req = util.create_req(
        asgi,
        host='origin.internal',
        path='/languages',
        root_path='app',
        headers={'Forwarded': 'for=1.2.3.4, for=5.6.7.8'},
    )

    assert req.forwarded_host == 'origin.internal'
    assert req.forwarded_scheme == 'http'
    assert req.forwarded_uri == req.uri
    assert req.forwarded_uri == 'http://origin.internal/app/languages'
    assert req.forwarded_prefix == 'http://origin.internal/app'
