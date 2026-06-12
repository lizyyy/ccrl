"""Brute-force compare pure-Python parse_query_string vs a faithful emulation
of the Cython control flow, to find where they diverge."""
import itertools, random
from falcon.util.uri import parse_query_string as py_pqs, decode

SPECIAL = set(b'%&+,=')

def cy_handle_csv(result, keep_blank, key, value: bytes):
    old_value = result.get(key)
    if b',' in value:
        additional = [decode(el.decode()) for el in value.split(b',')
                      if keep_blank or el]
        if old_value is None:
            result[key] = additional
        elif isinstance(old_value, list):
            old_value.extend(additional)
        else:
            additional.insert(0, old_value)
            result[key] = additional
    else:
        dec = decode(value.decode())
        if old_value is None:
            result[key] = dec
        elif isinstance(old_value, list):
            old_value.append(dec)
        else:
            result[key] = [old_value, dec]

EMPTY = ''

def cy_emulate(qs: str, keep_blank=False, csv=False):
    data = qs.encode('utf-8')
    length = len(data)
    start = 0
    enc_key = -1
    enc_val = -1
    partition = -1
    result = {}

    def commit(end):
        nonlocal start, enc_key, enc_val, partition
        if partition >= 0:
            key = decode(data[start:partition].decode())
            if csv and enc_val >= 0:
                cy_handle_csv(result, keep_blank, key, data[partition+1:end])
                return True
            value = decode(data[partition+1:end].decode())
        else:
            key = decode(data[start:end].decode())
            value = EMPTY
        if value is not EMPTY or keep_blank:
            ov = result.get(key)
            if ov is None:
                result[key] = value
            elif isinstance(ov, list):
                ov.append(value)
            else:
                result[key] = [ov, value]
        return False

    for pos in range(length):
        c = data[pos]
        if c not in SPECIAL:
            continue
        if c == ord('&'):
            if pos > start:
                commit(pos)
            start = pos + 1
            enc_key = enc_val = partition = -1
            continue
        if c == ord('='):
            if partition < 0:
                partition = pos
            continue
        # c in %+,
        if partition < 0:
            if enc_key < 0:
                enc_key = pos
        else:
            if enc_val < 0:
                enc_val = pos
    if length > start:
        commit(length)
    return result


def rand_qs(rng):
    toks = []
    n = rng.randint(1, 5)
    for _ in range(n):
        key = rng.choice(['foo', 'bar'])
        vparts = []
        for _ in range(rng.randint(0, 4)):
            vparts.append(rng.choice(['', 'a', 'b', '%2C', '%2c', 'x%2Cy', '+', 'p+q']))
        toks.append(key + '=' + ','.join(vparts))
        if rng.random() < 0.2:
            toks.append(key)  # bare key, no '='
    return '&'.join(toks)

def main():
    rng = random.Random(12345)
    mismatches = []
    seen = set()
    for i in range(200000):
        qs = rand_qs(rng)
        for kb, csv in itertools.product([False, True], [True]):
            key = (qs, kb, csv)
            if key in seen:
                continue
            seen.add(key)
            a = py_pqs(qs, keep_blank=kb, csv=csv)
            b = cy_emulate(qs, keep_blank=kb, csv=csv)
            if a != b:
                mismatches.append((qs, kb, csv, a, b))
    print('total unique cases:', len(seen))
    print('mismatches:', len(mismatches))
    for m in mismatches[:25]:
        qs, kb, csv, a, b = m
        print(f'  qs={qs!r} kb={kb} csv={csv}\n     py={a}\n     cy={b}')

if __name__ == '__main__':
    main()
