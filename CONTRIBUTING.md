## Adding a new Ruby version

Use one of the scripts `script/update-*` to add a new Ruby version.

### JRuby: Java version gate

When adding a new JRuby version with `script/update-jruby`, the script automatically writes a `require_java <version>` line into the definition file. The minimum Java version is determined by JRuby's major version number:

- JRuby major version **>= 10** → `require_java 21`
- JRuby major version **< 10** → `require_java 8`

This logic lives in `script/update-jruby` (lines 21–24). Older definitions (JRuby ≤ 9.1.17) use the deprecated `require_java7` wrapper, which is kept in `bin/ruby-build` for backward compatibility.

**How `require_java` works** (`bin/ruby-build`):

1. Runs `$JAVA_HOME/bin/java -version` if `JAVA_HOME` is set, otherwise `java -version` from `PATH`.
2. Parses the output for `java version "X.Y.Z"` (Oracle) or `openjdk version "X.Y.Z"` (OpenJDK).
3. Handles both old-style (`1.8.0_31` → major = 8) and new-style (`21.0.1` → major = 21) version strings.
4. Aborts the build with an `ERROR` message if the detected version is below the required minimum.

**Tests** (`test/build.bats`):

The `require_java` logic is covered by 8 test cases that verify: missing Java, outdated Java, old-style version strings (`1.7.x`, `1.8.x`), new-style version strings (`9`, `10.x`, `11.x`, `17`), OpenJDK output format, and noisy output from `JAVA_TOOL_OPTIONS`. If you change the Java version thresholds or the version-parsing logic, update these tests accordingly.

## Updating OpenSSL

Use `script/update-openssl`.
