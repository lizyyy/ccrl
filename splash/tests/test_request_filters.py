# -*- coding: utf-8 -*-
import os
import shutil
import re
import json

import requests
import pytest

from splash.tests.utils import MockServers, SplashServer
from splash.tests.test_render import BaseRenderTest


class BaseFiltersTest(BaseRenderTest):
    def assertFiltersWork(self, resp, noscript, noscript2):
        """
        Check that filters work. There are two testing filters
        (see splash/tests/filters), "noscript" that filters script.js,
        and "noscript2" that filters script2.js.

        ``resp`` must be a response returned by a request to 'iframes'
        endpoint of mock server. ``noscript`` and ``noscript2`` are boolean
        variables.
        """
        if noscript:
            self.assertNotIn('SAME_DOMAIN', resp.text)
        else:
            self.assertIn('SAME_DOMAIN', resp.text)

        if noscript2:
            self.assertNotIn('OTHER_DOMAIN', resp.text)
        else:
            self.assertIn('OTHER_DOMAIN', resp.text)

    def params(self, **kwargs):
        kwargs.setdefault('url', self.mockurl('iframes'))
        return kwargs


class FiltersTestHTML(BaseFiltersTest):

    def test_filtering_works(self):
        r = self.request(self.params())
        self.assertFiltersWork(r, noscript=False, noscript2=False)

        r = self.request(self.params(filters='noscript'))
        self.assertFiltersWork(r, noscript=True, noscript2=False)

        r = self.request(self.params(filters='noscript2'))
        self.assertFiltersWork(r, noscript=False, noscript2=True)

    def test_multiple_filters(self):
        r = self.request(self.params(filters='noscript,noscript2'))
        self.assertFiltersWork(r, noscript=True, noscript2=True)

    def test_invalid_filters(self):
        r = self.request(self.params(filters='foo,noscript2'))
        self.assertStatusCode(r, 400)
        self.assertIn('foo', r.text)

    def test_dont_filter_main_request_with_domain_option(self):
        r = self.request({
            'url': self.mockurl('iframes/script.js'),
            'filters': 'noscript'
        })
        self.assertStatusCode(r, 200)
        self.assertIn('document.write', r.text)

    @pytest.mark.xfail(reason="See https://github.com/scrapinghub/splash/issues/399")
    def test_dont_filter_main_request_without_domain_option(self):
        r = self.request({
            'url': self.mockurl('iframes/script2.js'),
            'filters': 'noscript2'
        })
        self.assertStatusCode(r, 200)
        self.assertIn('document.write', r.text)


class DefaultFiltersTest(BaseFiltersTest):
    def ts_request(self, ts2, query=None, endpoint='render.html'):
        url = "http://localhost:%s/%s" % (ts2.splashserver.portnum, endpoint)
        return requests.get(url, params=self.params(**(query or {})))

    def create_default_txt(self, ts2, copy_from):
        src = os.path.join(ts2.filters_path, copy_from)
        dst = os.path.join(ts2.filters_path, 'default.txt')
        shutil.copyfile(src, dst)

    def remove_default_ini(self, ts2):
        dst = os.path.join(ts2.filters_path, 'default.txt')
        os.unlink(dst)

    def test_testing_setup(self):
        with MockServers() as ts2:
            # no filters, no default.txt
            r = self.ts_request(ts2)
            self.assertFiltersWork(r, noscript=False, noscript2=False)

            # default.txt does not exist yet
            r = self.ts_request(ts2, {'filters': 'default'})
            self.assertStatusCode(r, 400)
            self.assertIn('default', r.text)

    def test_default_works(self):

        ts2 = MockServers()

        # create default.txt. It is the same as 'noscript.txt'.
        self.create_default_txt(ts2, copy_from='noscript.txt')

        with ts2:
            try:
                r = self.ts_request(ts2, {'filters': 'default'})
                self.assertFiltersWork(r, noscript=True, noscript2=False)

                r = self.ts_request(ts2)
                self.assertFiltersWork(r, noscript=True, noscript2=False)

                r = self.ts_request(ts2, {'filters': 'noscript'})
                self.assertFiltersWork(r, noscript=True, noscript2=False)

                r = self.ts_request(ts2, {'filters': 'noscript2'})
                self.assertFiltersWork(r, noscript=False, noscript2=True)

                r = self.ts_request(ts2, {'filters': 'noscript2,default'})
                self.assertFiltersWork(r, noscript=True, noscript2=True)

                r = self.ts_request(ts2, {'filters': 'noscript,default'})
                self.assertFiltersWork(r, noscript=True, noscript2=False)

                r = self.ts_request(ts2, {'filters': 'none'})
                self.assertFiltersWork(r, noscript=False, noscript2=False)

            finally:
                self.remove_default_ini(ts2)


class AllowedSchemesTest(BaseRenderTest):

    FILE_PATH = os.path.join(
        os.path.dirname(__file__), 'filters', 'noscript.txt'
    )
    FILE_URL = 'file://' + FILE_PATH

    def findHAREntry(self, har, url_pattern):
        """
        Searches through the existing resources in the HAR contents for
        the one that matches the request url agains the given url pattern.

        Returns the first entry that matches the url pattern.
        """
        for e in har['log']['entries']:
            if re.match(url_pattern,e['request']['url']):
                return e
        return None


    def test_file_scheme_disabled_by_default(self):
        assert os.path.isfile(self.FILE_PATH)
        r = self.request({'url': self.FILE_URL})
        self.assertStatusCode(r, 502)
        self.assertNotIn('script.js', r.text)

    def test_file_scheme_can_be_enabled(self):
        assert os.path.isfile(self.FILE_PATH)

        with SplashServer(extra_args=['--allowed-schemes=http,file']) as splash:
            url = splash.url('render.html')
            r = requests.get(url, params={'url': self.FILE_URL})

        self.assertStatusCode(r, 200)
        self.assertIn('script.js', r.text)

    def run_with_extra_args(self, extra_args): 
        with SplashServer(extra_args=extra_args) as splash:
            test_url = self.mockurl('subresources-with-caching')
            render_url = splash.url('render.har')

            # 1st page fetch
            r = requests.get(render_url, params={'url': test_url, 'response_body': 1})
            self.assertStatusCode(r, 200)
            entry11 = self.findHAREntry(r.json(),r"^.*subresources-with-caching$")
            entry12 = self.findHAREntry(r.json(),r"^.*subresources-with-caching/img.gif$")

            # 2nd page fetch
            r = requests.get(render_url, params={'url': test_url, 'response_body': 1})
            self.assertStatusCode(r, 200)
            entry21 = self.findHAREntry(r.json(),r"^.*subresources-with-caching$")
            entry22 = self.findHAREntry(r.json(),r"^.*subresources-with-caching/img.gif$")

            return [[entry11,entry12],[entry21,entry22]]

    # run just this test using
    # pytest -s --verbosity=6 ./splash/tests/test_request_filters.py -k test_disable_browser_caches
    def test_disable_browser_caches(self):
        # ---- caches enabled (default) ----
        # WebKit's memory cache serves the img.gif sub-resource on the 2nd
        # fetch, so the request never reaches QNetworkAccessManager and
        # no HAR entry is recorded for it.
        # Expected: [[html, img], [html, None]]
        ce = self.run_with_extra_args([])
        self.assertIsNotNone(ce[0][0], "1st fetch: HTML page missing from HAR")
        self.assertIsNotNone(ce[0][1], "1st fetch: img.gif missing from HAR")
        self.assertIsNotNone(ce[1][0], "2nd fetch: HTML page missing from HAR")
        self.assertIsNone(
            ce[1][1],
            "2nd fetch: img.gif should be served from WebKit cache "
            "and absent from HAR when caches are enabled",
        )

        # ---- caches disabled ----
        # QWebSettings.clearMemoryCaches() is called before each render,
        # so WebKit's memory cache is empty and every sub-resource must
        # be re-fetched through the network (and therefore recorded in HAR).
        # Expected: [[html, img], [html, img]]
        cd = self.run_with_extra_args(['--disable-browser-caches'])
        self.assertIsNotNone(cd[0][0], "1st fetch: HTML page missing from HAR")
        self.assertIsNotNone(cd[0][1], "1st fetch: img.gif missing from HAR")
        self.assertIsNotNone(cd[1][0], "2nd fetch: HTML page missing from HAR")
        self.assertIsNotNone(
            cd[1][1],
            "2nd fetch: img.gif should be re-fetched and present in HAR "
            "when --disable-browser-caches is set",
        )
        # Verify the response body is actually present (not just the entry)
        img_entry = cd[1][1]
        self.assertIn('response', img_entry)
        self.assertIn('content', img_entry['response'])
        self.assertGreater(
            img_entry['response']['content'].get('size', 0), 0,
            "2nd fetch: img.gif response body should have content",
        )

    def test_disable_browser_caches_multiple_renders(self):
        """Render the same page 3 times with --disable-browser-caches and
        verify that the sub-resource appears in HAR for every render."""
        with SplashServer(extra_args=['--disable-browser-caches']) as splash:
            test_url = self.mockurl('subresources-with-caching')
            render_url = splash.url('render.har')

            for i in range(1, 4):
                r = requests.get(render_url, params={
                    'url': test_url, 'response_body': 1,
                })
                self.assertStatusCode(r, 200)
                har = r.json()
                html_entry = self.findHAREntry(
                    har, r"^.*subresources-with-caching$"
                )
                img_entry = self.findHAREntry(
                    har, r"^.*subresources-with-caching/img.gif$"
                )
                self.assertIsNotNone(
                    html_entry,
                    f"Render {i}: HTML page missing from HAR",
                )
                self.assertIsNotNone(
                    img_entry,
                    f"Render {i}: img.gif missing from HAR "
                    f"(--disable-browser-caches should force re-fetch)",
                )
