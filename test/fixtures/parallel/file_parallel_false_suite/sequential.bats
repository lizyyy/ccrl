# bats file_parallel=false

setup() {
  echo "[seq] start $BATS_TEST_NAME" >>"$FILE_MARKER"
}

teardown() {
  echo "[seq] end $BATS_TEST_NAME" >>"$FILE_MARKER"
}

@test "sequential test 1" {
  # stretch the time this test runs to prevent accidental serialization by the scheduler
  sleep 3
}

@test "sequential test 2" {
  # filter only this file's entries to avoid interference from companion files
  run grep '^\[seq\]' "$FILE_MARKER"
  echo "$output"

  # assuming serialized, ordered execution we will always see the first test start and end before this runs
  [[ "${lines[0]}" == "[seq] start"* ]]
  OTHER_TEST_NAME="${lines[0]#[seq] start }"
  [[ "$OTHER_TEST_NAME" != "$BATS_TEST_NAME" ]]
  [[ "${lines[1]}" == "[seq] end $OTHER_TEST_NAME" ]]
  [[ "${lines[2]}" == "[seq] start $BATS_TEST_NAME" ]]
}
