import itertools, sys
sys.path.insert(0, '/tmp/falcon_ref')
import importlib
ref = importlib.import_module('falcon.util.uri')
pqs = ref.parse_query_string
print('ref file:', ref.__file__)
vals = ['', 'a', ',', '%2C', '%2c', 'a%2Cb', ',%2C', '%2C,', 'a,', ',a']
cases = []
for v in vals: cases.append('q=' + v)
for v1, v2 in itertools.product(vals, repeat=2): cases.append('q=%s&q=%s' % (v1, v2))
lines = []
for qs in cases:
    for kb in (False, True):
        try:
            r = pqs(qs, keep_blank=kb, csv=True)
        except TypeError:
            r = pqs(qs, keep_blank=kb)
        lines.append(f'{qs!r}|kb={int(kb)} -> {r!r}')
open('out_ref.txt','w').write('\n'.join(lines))
print('wrote', len(cases), 'cases')
