# UlfiusVerifyCapabilities.cmake
#
# Standalone CMake script to verify Ulfius capability summary.
#
# Usage:
#   cmake -DBUILD_DIR=<build-dir> -DEXPECTED="gnutls;websocket;curl" \
#         -P cmake-modules/UlfiusVerifyCapabilities.cmake
#
# Reads ulfius-capabilities.json from BUILD_DIR and exits with a fatal
# error if any capability listed in EXPECTED is not enabled.

cmake_minimum_required(VERSION 3.14)

if(NOT DEFINED BUILD_DIR)
    message(FATAL_ERROR "BUILD_DIR is not set. Pass -DBUILD_DIR=<path-to-build-dir>")
endif()

if(NOT DEFINED EXPECTED)
    message(FATAL_ERROR "EXPECTED is not set. Pass -DEXPECTED=\"feature1;feature2;...\"")
endif()

set(_json_file "${BUILD_DIR}/ulfius-capabilities.json")

if(NOT EXISTS "${_json_file}")
    message(FATAL_ERROR "Capabilities file not found: ${_json_file}")
endif()

file(READ "${_json_file}" _json_content)

set(_failures "")

foreach(_cap IN LISTS EXPECTED)
    # Match "feature": { "enabled": true/false
    # Handle both pretty-printed and compact JSON
    string(REGEX MATCH
        "\"${_cap}\"[ \t\n\r]*:[ \t\n\r]*\\{[ \t\n\r]*\"enabled\"[ \t\n\r]*:[ \t\n\r]*(true|false)"
        _match "${_json_content}")

    if(NOT _match)
        list(APPEND _failures "${_cap}(not found in JSON)")
        continue()
    endif()

    if(CMAKE_MATCH_1 STREQUAL "false")
        list(APPEND _failures "${_cap}(disabled)")
    endif()
endforeach()

# Also check for unexpected capabilities that should be disabled
if(DEFINED EXPECTED_DISABLED)
    foreach(_cap IN LISTS EXPECTED_DISABLED)
        string(REGEX MATCH
            "\"${_cap}\"[ \t\n\r]*:[ \t\n\r]*\\{[ \t\n\r]*\"enabled\"[ \t\n\r]*:[ \t\n\r]*(true|false)"
            _match "${_json_content}")

        if(_match AND CMAKE_MATCH_1 STREQUAL "true")
            list(APPEND _failures "${_cap}(should be disabled but is enabled)")
        endif()
    endforeach()
endif()

if(_failures)
    string(REPLACE ";" ", " _fail_str "${_failures}")
    message(FATAL_ERROR
        "Ulfius capability verification FAILED.\n"
        "  File:     ${_json_file}\n"
        "  Expected: ${EXPECTED}\n"
        "  Failures: ${_fail_str}")
endif()

string(REPLACE ";" ", " _expected_str "${EXPECTED}")
message(STATUS "Ulfius capabilities OK: all expected features enabled [${_expected_str}]")
