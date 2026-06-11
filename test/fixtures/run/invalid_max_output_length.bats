@test "run --max-output-length abc echo hi" {
  run --max-output-length abc echo hi
}

@test "run --max-output-length= echo hi" {
  run --max-output-length= echo hi
}
