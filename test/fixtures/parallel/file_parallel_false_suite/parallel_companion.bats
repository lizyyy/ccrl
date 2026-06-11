setup() {
  echo "start $BATS_TEST_NAME" >>"$FILE_MARKER"
}

teardown() {
  echo "end $BATS_TEST_NAME" >>"$FILE_MARKER"
}

@test "parallel companion test" {
  # This file has no file_parallel=false directive, so its tests
  # should still be eligible for parallel execution within the file.
  # The sleep makes parallel execution detectable via the marker file.
  sleep 3
}
