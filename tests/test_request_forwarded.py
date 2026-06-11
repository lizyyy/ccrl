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

    assert req.forwarded_scheme == 'http'
    assert req.forwarded_host == 'suchproxy02.suchtesting.com'
    assert req.forwarded_uri == req.uri
    assert req.forwarded_uri == 'http://suchproxy02.suchtesting.com/doge/languages'
    assert req.forwarded_prefix == 'http://suchproxy02.suchtesting.com/doge'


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


# ---------------------------------------------------------------------------
# Regression tests for proxy-chain parsing bugs
# ---------------------------------------------------------------------------


def test_forwarded_host_with_port_quoted_and_second_hop(asgi, util):
    """First hop's host has a port inside a quoted-string, with a second hop."""
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={
            'Forwarded': 'host="example.com:8080";proto=https, host=proxy1.internal'
        },
    )

    assert len(req.forwarded) == 2
    assert req.forwarded[0].host == 'example.com:8080'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[1].host == 'proxy1.internal'

    # forwarded_host / forwarded_scheme should use the first hop
    assert req.forwarded_host == 'example.com:8080'
    assert req.forwarded_scheme == 'https'
    assert req.forwarded_uri == 'https://example.com:8080/api'
    assert req.forwarded_prefix == 'https://example.com:8080'


def test_forwarded_host_with_escaped_quotes_and_port(asgi, util):
    """First hop's host contains literal quote chars (escaped), plus a port."""
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={
            'Forwarded': (
                'host="foo\\"bar.com:8080";proto=https, host=proxy1.internal'
            )
        },
    )

    assert len(req.forwarded) == 2
    assert req.forwarded[0].host == 'foo"bar.com:8080'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[1].host == 'proxy1.internal'

    assert req.forwarded_host == 'foo"bar.com:8080'
    assert req.forwarded_scheme == 'https'
    assert req.forwarded_uri == 'https://foo"bar.com:8080/api'


def test_forwarded_port_outside_quotes_recovers_proto(asgi, util):
    """When the port sits outside a quoted host (malformed), proto must
    still be recovered from the same forwarded-element rather than being
    silently discarded.
    """
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={
            'Forwarded': 'host="example.com":8080;proto=https, host=proxy1.internal'
        },
    )

    # The host value is "example.com" (port after the closing quote is
    # malformed and discarded), but proto=https must still be recovered.
    assert req.forwarded[0].host == 'example.com'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[1].host == 'proxy1.internal'

    assert req.forwarded_scheme == 'https'
    assert req.forwarded_host == 'example.com'


def test_forwarded_unquoted_host_port_recovers_proto(asgi, util):
    """When an unquoted host value contains a colon (malformed token),
    the parser must still recover subsequent pairs like proto from the
    same forwarded-element.
    """
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={
            'Forwarded': 'host=example.com:8080;proto=https, host=proxy1.internal'
        },
    )

    assert req.forwarded[0].host == 'example.com'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[1].host == 'proxy1.internal'

    assert req.forwarded_scheme == 'https'


def test_forwarded_empty_host_value_preserves_hop_order(asgi, util):
    """An empty host value (host=) must not cause the second hop to be
    treated as the first hop (wrong-hop bug).
    """
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={'Forwarded': 'host=,host=proxy1.internal'},
    )

    # Two hops: first is malformed (empty), second is valid
    assert len(req.forwarded) == 2
    assert req.forwarded[0].host is None
    assert req.forwarded[1].host == 'proxy1.internal'

    # forwarded_host falls back to self.netloc for the malformed first hop,
    # NOT to the second hop's host.
    assert req.forwarded_host == 'proxy2.internal'


def test_forwarded_garbage_between_pairs_recovers(asgi, util):
    """Malformed content between valid pairs (separated by ;) must not
    discard the valid pairs that follow.
    """
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={
            'Forwarded': 'for=1.2.3.4;bad@syntax;host=example.com'
        },
    )

    assert len(req.forwarded) == 1
    assert req.forwarded[0].src == '1.2.3.4'
    assert req.forwarded[0].host == 'example.com'

    assert req.forwarded_host == 'example.com'


def test_forwarded_quoted_host_with_comma_and_port(asgi, util):
    """A quoted host value containing a comma (valid per RFC 7239) and
    a port, with a second hop after it.
    """
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={
            'Forwarded': 'host="foo,bar.com:8080";proto=https, host=proxy1.internal'
        },
    )

    assert len(req.forwarded) == 2
    assert req.forwarded[0].host == 'foo,bar.com:8080'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[1].host == 'proxy1.internal'

    assert req.forwarded_host == 'foo,bar.com:8080'
    assert req.forwarded_uri == 'https://foo,bar.com:8080/api'


def test_forwarded_ipv6_host_with_port(asgi, util):
    """IPv6 address in brackets with a port, quoted as required."""
    req = util.create_req(
        asgi,
        host='proxy2.internal',
        path='/api',
        headers={
            'Forwarded': 'host="[::1]:8080";proto=https, host=proxy1.internal'
        },
    )

    assert len(req.forwarded) == 2
    assert req.forwarded[0].host == '[::1]:8080'
    assert req.forwarded[0].scheme == 'https'
    assert req.forwarded[1].host == 'proxy1.internal'

    assert req.forwarded_host == '[::1]:8080'
    assert req.forwarded_scheme == 'https'
