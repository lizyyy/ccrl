import itertools
from falcon.util import uri as U
from falcon.util.uri import parse_query_string as pqs
# report which impl is active
active = 'cython' if (U._cy_uri is not None and pqs is U._cy_uri.parse_query_string) else 'python'

vals = ['', 'a', ',', '%2C', '%2c', 'a%2Cb', ',%2C', '%2C,', 'a,', ',a']
cases = []
# single field
for v in vals:
    cases.append('q=' + v)
# two repeated fields
for v1, v2 in itertools.product(vals, repeat=2):
    cases.append('q=%s&q=%s' % (v1, v2))

lines = [f'IMPL={active}']
for qs in cases:
    for kb in (False, True):
        r = pqs(qs, keep_blank=kb, csv=True)
        lines.append(f'{qs!r}|kb={int(kb)} -> {r!r}')
import sys
open(sys.argv[1], 'w').write('\n'.join(lines))
print(active, 'wrote', len(cases), 'cases ->', sys.argv[1])
