#!/usr/bin/env python
# Copyright 2013 by Rackspace Hosting, Inc.
#
# Licensed under the Apache License, Version 2.0 (the 'License');
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#    http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an 'AS IS' BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
"""Script that prints out the routes of an App instance."""

import argparse
import importlib
import os
import sys

import falcon
from falcon.inspect import inspect_app
from falcon.inspect import inspect_routes
from falcon.inspect import StringVisitor


def _ensure_module_importable(module_name):
    """Ensure the directory containing *module_name* is on ``sys.path``.

    When the CLI is invoked from a directory whose ``sys.path`` entry has
    been dropped (e.g. an installed console-script), ``importlib`` would
    otherwise fail to find the module or – worse – silently import a
    same-named module from another location on ``sys.path``.

    The helper resolves *module_name* (which may be dotted, e.g.
    ``myapp.somemodule``) to a filesystem path relative to the current
    working directory and inserts that directory at the **front** of
    ``sys.path`` so it takes priority.
    """
    cwd = os.getcwd()
    parts = module_name.split('.')
    # Convert every component of the dotted name to a path segment so that
    # ``myproject.wsgi`` maps to ``<cwd>/myproject/wsgi.py`` (or
    # ``<cwd>/myproject/wsgi/__init__.py``).
    as_path = os.path.join(cwd, *parts)

    pkg_init = as_path + os.sep + '__init__.py'
    mod_file = as_path + '.py'

    if os.path.isfile(pkg_init) or os.path.isfile(mod_file):
        dir_to_add = os.path.abspath(cwd)
        if dir_to_add not in sys.path:
            sys.path.insert(0, dir_to_add)


def make_parser():
    """Create the parser or the application."""
    parser = argparse.ArgumentParser(
        description='Example: falcon-inspect-app myprogram:app'
    )
    parser.add_argument(
        '-r',
        '--route_only',
        action='store_true',
        help='Prints only the information regarding the routes',
    )
    parser.add_argument(
        '-v',
        '--verbose',
        action='store_true',
        help='More verbose output',
    )
    parser.add_argument(
        '-i',
        '--internal',
        action='store_true',
        help='Print also internal falcon route methods and error handlers',
    )
    parser.add_argument(
        'app_module',
        help='The module and app to inspect. Example: myapp.somemodule:api',
    )
    return parser


def load_app(parser, args):
    try:
        module, instance = args.app_module.split(':', 1)
    except ValueError:
        parser.error(
            'The app_module must include a colon between the module and instance'
        )
    _ensure_module_importable(module)
    try:
        app = getattr(importlib.import_module(module), instance)
    except AttributeError:
        parser.error('{!r} not found in module {!r}'.format(instance, module))
    except ImportError:
        parser.error('Module {!r} could not be imported'.format(module))

    if not isinstance(app, falcon.App):
        if callable(app):
            app = app()
            if not isinstance(app, falcon.App):
                parser.error(
                    '{} did not return a falcon.App instance'.format(args.app_module)
                )
        else:
            parser.error(
                'The instance must be of falcon.App or be '
                'a callable without args that returns falcon.App'
            )
    return app


# TODO(vytas): Remove this placeholder altogether in Falcon 5.0.
def route_main():
    sys.stderr.write(
        'The "falcon-print-routes" command is no longer supported. \n\n'
        'Please use "falcon-inspect-app" instead.\n\n'
    )
    sys.exit(2)


def main():
    parser = make_parser()
    args = parser.parse_args()
    app = load_app(parser, args)
    if args.route_only:
        routes = inspect_routes(app)
        visitor = StringVisitor(args.verbose, args.internal)
        for route in routes:
            print(visitor.process(route))
    else:
        print(inspect_app(app).to_string(args.verbose, args.internal))


if __name__ == '__main__':  # pragma: no cover
    main()
