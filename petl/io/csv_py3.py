# -*- coding: utf-8 -*-
import io
import csv
import logging
from contextlib import contextmanager


from petl.util.base import Table, data


logger = logging.getLogger(__name__)
warning = logger.warning
info = logger.info
debug = logger.debug


@contextmanager
def _open_text(source, mode, encoding, errors, write=False):
    """Open a source buffer and wrap it with TextIOWrapper for CSV I/O.

    Handles the common open -> TextIOWrapper -> flush (write only) -> detach
    lifecycle so callers don't need to repeat it.
    """
    with source.open(mode) as buf:
        csvfile = io.TextIOWrapper(buf, encoding=encoding,
                                   errors=errors, newline='')
        try:
            yield csvfile
        finally:
            if write:
                csvfile.flush()
            csvfile.detach()


def fromcsv_impl(source, **kwargs):
    return CSVView(source, **kwargs)


class CSVView(Table):

    def __init__(self, source, encoding, errors, header, **csvargs):
        self.source = source
        self.encoding = encoding
        self.errors = errors
        self.csvargs = csvargs
        self.header = header

    def __iter__(self):
        if self.header is not None:
            yield tuple(self.header)
        with _open_text(self.source, 'rb', self.encoding, self.errors) as csvfile:
            reader = csv.reader(csvfile, **self.csvargs)
            for row in reader:
                yield tuple(row)


def tocsv_impl(table, source, **kwargs):
    _writecsv(table, source=source, mode='wb', **kwargs)


def appendcsv_impl(table, source, **kwargs):
    _writecsv(table, source=source, mode='ab', **kwargs)


def _writecsv(table, source, mode, write_header, encoding, errors, **csvargs):
    rows = table if write_header else data(table)
    with _open_text(source, mode, encoding, errors, write=True) as csvfile:
        writer = csv.writer(csvfile, **csvargs)
        for row in rows:
            writer.writerow(row)


def teecsv_impl(table, source, **kwargs):
    return TeeCSVView(table, source=source, **kwargs)


class TeeCSVView(Table):

    def __init__(self, table, source=None, encoding=None,
                 errors='strict', write_header=True, **csvargs):
        self.table = table
        self.source = source
        self.write_header = write_header
        self.encoding = encoding
        self.errors = errors
        self.csvargs = csvargs

    def __iter__(self):
        with _open_text(self.source, 'wb', self.encoding, self.errors,
                        write=True) as csvfile:
            writer = csv.writer(csvfile, **self.csvargs)
            it = iter(self.table)
            try:
                hdr = next(it)
            except StopIteration:
                return
            if self.write_header:
                writer.writerow(hdr)
            yield tuple(hdr)
            for row in it:
                writer.writerow(row)
                yield tuple(row)
