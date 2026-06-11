# shellcheck shell=sh disable=SC2016,SC2286,SC2287,SC2288

Describe "core/modifiers/basename.sh"
  BeforeRun set_subject modifier_mock

  Describe "basename modifier"
    Example 'example'
      The basename of path "/tmp/foo/bar.txt" should equal "bar.txt"
      The path "/tmp/foo/bar.txt" basename should equal "bar.txt"
    End

    It 'extracts the basename from an absolute path'
      subject() { %- "/tmp/foo/bar.txt"; }
      preserve() { %preserve SHELLSPEC_META:META; }
      AfterRun preserve

      When run shellspec_modifier_basename _modifier_
      The stdout should equal 'bar.txt'
      The variable META should eq 'text'
    End

    It 'extracts the basename from a relative path without slashes'
      subject() { %- "foo.txt"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal 'foo.txt'
    End

    It 'handles a path with spaces'
      subject() { %- "/tmp/my dir/my file.txt"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal 'my file.txt'
    End

    It 'strips trailing slashes before extracting basename'
      subject() { %- "/tmp/foo/bar/"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal 'bar'
    End

    It 'strips multiple trailing slashes'
      subject() { %- "/tmp/foo/bar///"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal 'bar'
    End

    It 'returns / for the root path'
      subject() { %- "/"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal '/'
    End

    It 'returns / for multiple slashes'
      subject() { %- "///"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal '/'
    End

    It 'works for a non-existent path'
      subject() { %- "/no/such/path/exists.txt"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal 'exists.txt'
    End

    It 'handles a dotfile basename'
      subject() { %- "/home/user/.hidden"; }
      When run shellspec_modifier_basename _modifier_
      The stdout should equal '.hidden'
    End

    It 'unsets subject when subject is not set'
      subject() { false; }
      When run shellspec_modifier_basename _modifier_
      The status should be failure
    End

    It 'outputs error if next modifier is missing'
      subject() { %- "/tmp/foo"; }
      When run shellspec_modifier_basename
      The stderr should equal SYNTAX_ERROR_DISPATCH_FAILED
    End
  End
End
