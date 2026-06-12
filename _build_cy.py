from setuptools import setup, Extension
from Cython.Build import cythonize
setup(
    name="_cyuri_probe",
    ext_modules=cythonize(
        [Extension("falcon.cyutil.uri", ["falcon/cyutil/uri.pyx"])],
        language_level=3,
    ),
    script_args=["build_ext", "--inplace"],
)
