#shellcheck shell=sh disable=SC2004,SC2016

% TMPBASE: "$SHELLSPEC_TMPBASE/self-check"

Describe "lib/self-check.sh"
  Include lib/self-check.sh

  # Ensure dependencies have fallback defaults for test context
  SHELLSPEC_PRINTF="${SHELLSPEC_PRINTF:-printf}"
  SHELLSPEC_FIND="${SHELLSPEC_FIND:-find}"
  SHELLSPEC_SORT="${SHELLSPEC_SORT:-sort}"

  Describe "run_self_check()"
    Context "when all checks pass (source tree)"
      Before "SHELLSPEC_SELF=$SHELLSPEC_ROOT/shellspec"
      Before "SHELLSPEC_VERSION=0.0.0-test"

      It "succeeds on a valid source tree"
        When call run_self_check
        The status should be success
        The output should include "[OK]"
        The output should include "Main script:"
        The output should include "Libexec scripts:"
        The output should include "Library files:"
        The output should include "Support-bin:"
        The output should include "Smoke test:"
        The output should include "Result:"
      End
    End

    Context "when the main script is missing"
      Before "SHELLSPEC_SELF=$SHELLSPEC_ROOT/no-such-file"
      Before "SHELLSPEC_VERSION=0.0.0-test"

      It "fails and reports the missing script"
        When call run_self_check
        The status should be failure
        The output should include "[FAIL]"
        The output should include "main script not found"
      End
    End
  End

  Describe "_self_check_main_script()"
    Context "when the main script exists and is executable"
      Before "SHELLSPEC_SELF=$SHELLSPEC_ROOT/shellspec"

      It "reports OK"
        When call _self_check_main_script
        The status should be success
        The output should include "[OK]   main script exists"
        The output should include "[OK]   main script is executable"
      End
    End

    Context "when the main script does not exist"
      Before "SHELLSPEC_SELF=$SHELLSPEC_ROOT/nonexistent"

      It "reports FAIL"
        When call _self_check_main_script
        The status should be failure
        The output should include "[FAIL] main script not found"
      End
    End
  End

  Describe "_self_check_libexec()"
    Context "when libexec scripts exist and are executable"
      Before "SHELLSPEC_LIBEXEC=$SHELLSPEC_ROOT/libexec"

      It "reports OK for each script"
        When call _self_check_libexec
        The status should be success
        The output should include "[OK]   shellspec-runner.sh"
        The output should include "[OK]   shellspec-executor.sh"
        The output should include "[OK]   shellspec-translate.sh"
      End
    End

    Context "when libexec directory is empty"
      Before "SHELLSPEC_LIBEXEC=$SHELLSPEC_WORKDIR/empty-libexec"
      Before "mkdir -p $SHELLSPEC_WORKDIR/empty-libexec"

      It "reports FAIL"
        When call _self_check_libexec
        The status should be failure
        The output should include "[FAIL] no libexec scripts found"
      End
    End
  End

  Describe "_self_check_lib()"
    Context "when lib directory has all required files"
      Before "SHELLSPEC_LIB=$SHELLSPEC_ROOT/lib"

      It "reports OK for LICENSE, support-bin.sh and file count"
        When call _self_check_lib
        The status should be success
        The output should include "[OK]   LICENSE"
        The output should include "[OK]   lib/support-bin.sh"
        The output should include "lib/ contains"
      End
    End

    Context "when LICENSE is missing"
      Before "SHELLSPEC_ROOT=$SHELLSPEC_WORKDIR/fake-root"
      Before "mkdir -p $SHELLSPEC_WORKDIR/fake-root/lib"
      Before "touch $SHELLSPEC_WORKDIR/fake-root/lib/support-bin.sh"
      Before "SHELLSPEC_LIB=$SHELLSPEC_WORKDIR/fake-root/lib"

      It "reports FAIL for LICENSE"
        When call _self_check_lib
        The status should be failure
        The output should include "[FAIL] LICENSE not found"
      End
    End

    Context "when support-bin.sh is missing"
      Before "SHELLSPEC_ROOT=$SHELLSPEC_WORKDIR/fake-root2"
      Before "mkdir -p $SHELLSPEC_WORKDIR/fake-root2/lib"
      Before "touch $SHELLSPEC_WORKDIR/fake-root2/LICENSE"
      Before "SHELLSPEC_LIB=$SHELLSPEC_WORKDIR/fake-root2/lib"

      It "reports FAIL for support-bin.sh"
        When call _self_check_lib
        The status should be failure
        The output should include "[FAIL] lib/support-bin.sh not found"
      End
    End
  End

  Describe "_self_check_support_bin()"
    Context "when support-bin.sh exists"
      Before "SHELLSPEC_SUPPORT_BIN=$SHELLSPEC_ROOT/lib/support-bin.sh"

      It "reports OK"
        When call _self_check_support_bin
        The status should be success
        The output should include "[OK]   support-bin.sh available"
      End
    End

    Context "when support-bin.sh is missing"
      Before "SHELLSPEC_SUPPORT_BIN=$SHELLSPEC_WORKDIR/no-such-file"

      It "reports FAIL"
        When call _self_check_support_bin
        The status should be failure
        The output should include "[FAIL] support-bin.sh not found"
      End
    End
  End

  Describe "_self_check_smoke_test()"
    Context "when shellspec --version works"
      Before "SHELLSPEC_SELF=$SHELLSPEC_ROOT/shellspec"
      Before "SHELLSPEC_VERSION=0.29.0-dev"
      Before "SHELLSPEC_LIB=$SHELLSPEC_ROOT/lib"

      It "reports OK"
        When call _self_check_smoke_test
        The status should be success
        The output should include "[OK]   shellspec --version"
        The output should include "[OK]   shell (sh) can source core library"
      End
    End

    Context "when shellspec --version fails"
      Before "SHELLSPEC_SELF=$SHELLSPEC_ROOT/no-such-script"
      Before "SHELLSPEC_VERSION=0.0.0-test"
      Before "SHELLSPEC_LIB=$SHELLSPEC_ROOT/lib"

      It "reports FAIL"
        When call _self_check_smoke_test
        The status should be failure
        The output should include "[FAIL]"
      End
    End
  End

  Describe "_self_check_stub()"
    Context "when running from source tree (no installed stub)"
      It "skips the stub check"
        When call _self_check_stub
        The status should be success
        The output should include "[SKIP] no stub found"
      End
    End

    Context "when a valid stub exists in an installed tree"
      fake_prefix="$SHELLSPEC_WORKDIR/stub-test prefix"
      fake_bindir="$fake_prefix/bin"
      fake_libdir="$fake_prefix/lib/shellspec"
      Before "mkdir -p \"$fake_bindir\" \"$fake_libdir\""
      Before "cp $SHELLSPEC_ROOT/stub/shellspec \"$fake_bindir/shellspec\""
      Before "chmod +x \"$fake_bindir/shellspec\""
      Before "cp $SHELLSPEC_ROOT/shellspec \"$fake_libdir/shellspec\""
      Before "chmod +x \"$fake_libdir/shellspec\""
      Before "cp -R $SHELLSPEC_ROOT/lib \"$fake_libdir/lib\""
      Before "cp -R $SHELLSPEC_ROOT/libexec \"$fake_libdir/libexec\""
      Before "SHELLSPEC_ROOT=$fake_libdir"
      Before "SHELLSPEC_SELF=$fake_libdir/shellspec"
      Before "SHELLSPEC_VERSION=0.29.0-dev"

      It "verifies stub execution"
        When call _self_check_stub
        The status should be success
        The output should include "[OK]   stub found"
        The output should include "[OK]   stub executes correctly"
      End
    End
  End
End

Describe "shellspec --self-check"
  Skip if "readonly malfunction" readonly_malfunction

  Describe "on the source tree"
    It "exits successfully and reports all checks passed"
      When run script ./shellspec --self-check
      The status should be success
      The output should include "ShellSpec self-check"
      The output should include "Result:"
      The output should not include "FAILED"
    End
  End

  Describe "with spaces in the install path"
    space_prefix="$TMPBASE/with space in path"

    setup_install() {
      mkdir -p "$TMPBASE"
      make install PREFIX="$space_prefix" >/dev/null 2>&1
    }

    cleanup_install() {
      rm -rf "$TMPBASE"
    }

    BeforeAll setup_install
    AfterAll cleanup_install

    It "installs and passes self-check from a path with spaces"
      Skip if "make not available" not command -v make
      When run script "$space_prefix/bin/shellspec" --self-check
      The status should be success
      The output should include "ShellSpec self-check"
      The output should include "Result:"
      The output should not include "FAILED"
      The output should include "[OK]   stub found"
      The output should include "[OK]   stub executes correctly"
    End

    It "the installed shellspec can report its version"
      Skip if "make not available" not command -v make
      When run script "$space_prefix/bin/shellspec" --version
      The status should be success
      The output should eq "0.29.0-dev"
    End
  End

  Describe "Makefile install-check target"
    It "runs the self-check via make install-check"
      Skip if "make not available" not command -v make
      When run make install-check
      The status should be success
      The output should include "ShellSpec self-check"
      The output should include "Installing to:"
      The output should include "Result:"
      The output should not include "FAILED"
    End
  End
End
