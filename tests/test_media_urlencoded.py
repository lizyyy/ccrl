import io

import pytest

import falcon
from falcon import media
from falcon import testing


def test_deserialize_empty_form():
    handler = media.URLEncodedFormHandler()
    stream = io.BytesIO(b'')
    assert handler.deserialize(stream, falcon.MEDIA_URLENCODED, 0) == {}


def test_deserialize_invalid_unicode():
    handler = media.URLEncodedFormHandler()
    stream = io.BytesIO('spade=♠'.encode())
    with pytest.raises(falcon.MediaMalformedError) as err:
        handler.deserialize(stream, falcon.MEDIA_URLENCODED, 9)
    assert isinstance(err.value.__cause__, UnicodeDecodeError)


def test_deserialize_valid_percent_encoded_utf8():
    """Valid percent-encoded UTF-8 (e.g. emoji) must be decoded correctly."""
    handler = media.URLEncodedFormHandler()
    # %F0%9F%8D%94 is the hamburger emoji 🍔
    body = b'food=hamburger+%28%F0%9F%8D%94%29&sauce=BBQ'
    stream = io.BytesIO(body)
    result = handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert result == {'food': 'hamburger (\U0001f354)', 'sauce': 'BBQ'}


def test_deserialize_invalid_percent_encoded_utf8():
    """Percent-encoded bytes that are NOT valid UTF-8 must raise
    MediaMalformedError (strict mode)."""
    handler = media.URLEncodedFormHandler()
    # %FF is never valid UTF-8 (0xFF is an illegal byte)
    body = b'name=%FF%FE'
    stream = io.BytesIO(body)
    with pytest.raises(falcon.MediaMalformedError) as err:
        handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert isinstance(err.value.__cause__, UnicodeDecodeError)


def test_deserialize_incomplete_percent_encoded_utf8():
    """Incomplete multi-byte UTF-8 via percent-encoding must raise
    MediaMalformedError."""
    handler = media.URLEncodedFormHandler()
    # %F0%9F is the start of a 4-byte UTF-8 sequence but incomplete
    body = b'emoji=%F0%9F'
    stream = io.BytesIO(body)
    with pytest.raises(falcon.MediaMalformedError) as err:
        handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert isinstance(err.value.__cause__, UnicodeDecodeError)


def test_deserialize_raw_non_ascii_still_rejected():
    """Raw non-ASCII bytes (not percent-encoded) must still be rejected."""
    handler = media.URLEncodedFormHandler()
    body = 'café=au_lait'.encode()
    stream = io.BytesIO(body)
    with pytest.raises(falcon.MediaMalformedError) as err:
        handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert isinstance(err.value.__cause__, UnicodeDecodeError)


def test_deserialize_malformed_percent_sequences():
    """Malformed percent sequences (e.g. %2G, trailing %) that result in
    non-UTF-8 bytes must raise MediaMalformedError."""
    handler = media.URLEncodedFormHandler()
    # %C3 is a valid hex pair but 0xC3 alone is incomplete UTF-8 (start of
    # 2-byte sequence without continuation byte)
    body = b'x=%C3'
    stream = io.BytesIO(body)
    with pytest.raises(falcon.MediaMalformedError) as err:
        handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert isinstance(err.value.__cause__, UnicodeDecodeError)


def test_deserialize_malformed_percent_preserved_when_ascii():
    """Malformed percent sequences whose literal bytes are valid ASCII/UTF-8
    should still parse (the % is preserved literally)."""
    handler = media.URLEncodedFormHandler()
    # %2G is not a valid hex pair -> preserved literally as "%2G"
    body = b'flag=%2G'
    stream = io.BytesIO(body)
    result = handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert result == {'flag': '%2G'}


def test_deserialize_many_percent_encoded_utf8():
    """Many percent-encoded bytes (>8 tokens, exercising the alternate join
    path) must also be handled correctly."""
    handler = media.URLEncodedFormHandler()
    # 5 emoji = 20 percent-encoded bytes, well over the 8-token threshold
    body = b'emojis=%F0%9F%8D%94%F0%9F%8D%94%F0%9F%8D%94%F0%9F%8D%94%F0%9F%8D%94'
    stream = io.BytesIO(body)
    result = handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert result == {'emojis': '\U0001f354' * 5}


def test_deserialize_many_invalid_percent_encoded_utf8():
    """Many invalid percent-encoded bytes must raise MediaMalformedError
    (exercising the alternate join path with strict errors)."""
    handler = media.URLEncodedFormHandler()
    # 10 invalid bytes -> well over 8-token threshold
    body = b'x=%FF%FF%FF%FF%FF%FF%FF%FF%FF%FF'
    stream = io.BytesIO(body)
    with pytest.raises(falcon.MediaMalformedError):
        handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))


@pytest.mark.parametrize(
    'data,expected',
    [
        ({'hello': 'world'}, b'hello=world'),
        ({'number': [1, 2]}, b'number=1&number=2'),
    ],
)
def test_urlencoded_form_handler_serialize(data, expected):
    handler = media.URLEncodedFormHandler()
    assert handler.serialize(data, falcon.MEDIA_URLENCODED) == expected

    value = falcon.async_to_sync(handler.serialize_async, data, falcon.MEDIA_URLENCODED)
    assert value == expected


class MediaMirror:
    def on_post(self, req, resp):
        resp.media = req.get_media()


class MediaMirrorAsync:
    async def on_post(self, req, resp):
        resp.media = await req.get_media()


@pytest.fixture
def client(asgi, util):
    app = util.create_app(asgi)
    app.add_route('/media', MediaMirrorAsync() if asgi else MediaMirror())
    return testing.TestClient(app)


def test_empty_form(client):
    resp = client.simulate_post(
        '/media', headers={'Content-Type': 'application/x-www-form-urlencoded'}
    )

    assert resp.content == b'{}'


@pytest.mark.parametrize(
    'body,expected',
    [
        ('a=1&b=&c=3', {'a': '1', 'b': '', 'c': '3'}),
        ('param=undefined', {'param': 'undefined'}),
        ('color=green&color=black', {'color': ['green', 'black']}),
        (
            'food=hamburger+%28%F0%9F%8D%94%29&sauce=BBQ',
            {'food': 'hamburger (\U0001f354)', 'sauce': 'BBQ'},
        ),
        ('flag%1&flag%2&flag%1&flag%2', {'flag%1': ['', ''], 'flag%2': ['', '']}),
    ],
)
def test_urlencoded_form(client, body, expected):
    resp = client.simulate_post(
        '/media',
        body=body,
        headers={'Content-Type': 'application/x-www-form-urlencoded'},
    )
    assert resp.json == expected


@pytest.mark.parametrize(
    'body_bytes',
    [
        b'name=%FF%FE',              # invalid UTF-8 byte via percent-encoding
        b'emoji=%F0%9F',             # incomplete 4-byte UTF-8 sequence
        b'x=%C3',                    # incomplete 2-byte UTF-8 sequence
        'café=au_lait'.encode(),     # raw non-ASCII bytes
    ],
)
def test_urlencoded_form_rejects_invalid(client, body_bytes):
    """WSGI/ASGI integration: invalid payloads must return 400."""
    resp = client.simulate_post(
        '/media',
        body=body_bytes,
        headers={'Content-Type': 'application/x-www-form-urlencoded'},
    )
    assert resp.status == falcon.HTTP_400


def test_urlencoded_form_valid_emoji(client):
    """WSGI/ASGI integration: valid percent-encoded emoji must succeed."""
    body = b'food=hamburger+%28%F0%9F%8D%94%29&sauce=BBQ'
    resp = client.simulate_post(
        '/media',
        body=body,
        headers={'Content-Type': 'application/x-www-form-urlencoded'},
    )
    assert resp.status == falcon.HTTP_200
    assert resp.json == {'food': 'hamburger (\U0001f354)', 'sauce': 'BBQ'}


def test_urlencoded_form_csv_invalid_utf8():
    """CSV mode with invalid percent-encoded UTF-8 must also raise."""
    handler = media.URLEncodedFormHandler(csv=True)
    body = b'colors=red,%FF,blue'
    stream = io.BytesIO(body)
    with pytest.raises(falcon.MediaMalformedError) as err:
        handler.deserialize(stream, falcon.MEDIA_URLENCODED, len(body))
    assert isinstance(err.value.__cause__, UnicodeDecodeError)

