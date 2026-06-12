#.rst:
# UlfiusCapabilities
# ------------------
#
# Emit a machine-readable (JSON) summary of the components/capabilities that
# were actually enabled while configuring Ulfius.
#
# The summary is meant to be consumed by downstream services or packaging
# scripts (e.g. with ``jq``) so they can confirm whether JSON, outgoing
# requests (curl), TLS, websocket, etc. are really compiled in, instead of
# parsing human-oriented log output.
#
# This module is the single source of truth for the summary: it is used both
# by the main build (CMakeLists.txt) and by the verification harness, so the
# two can never drift apart.
#
# ::
#
#   ulfius_write_capabilities_summary(
#       TEMPLATE    <path to ulfius-capabilities.json.in>
#       OUTPUT_FILE <path to the JSON file to generate>)
#
# The function reads the resolved configuration from the calling scope. The
# following variables are expected to already hold their *effective* values
# (i.e. after dependent options such as WITH_WEBSOCKET have been forced off
# when a dependency is missing):
#
#   PROJECT_NAME, PROJECT_VERSION,
#   PROJECT_VERSION_MAJOR, PROJECT_VERSION_MINOR, PROJECT_VERSION_PATCH
#   WITH_JANSSON, WITH_CURL, WITH_GNUTLS,
#   WITH_WEBSOCKET, WITH_WEBSOCKET_MESSAGE_LIST, WITH_YDER
#   BUILD_SHARED, BUILD_STATIC, BUILD_UWSC
#   JANSSON_VERSION_STRING, CURL_VERSION_STRING, GNUTLS_VERSION_STRING,
#   MHD_VERSION_STRING, YDER_VERSION_STRING
#
#=============================================================================
# Copyright 2024 Ulfius contributors
#
# This program is free software; you can redistribute it and/or
# modify it under the terms of the MIT License
#
# This library is distributed in the hope that it will be useful,
# but WITHOUT ANY WARRANTY; without even the implied warranty of
# MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
#=============================================================================

# Convert a CMake boolean-ish value into a JSON boolean literal (true/false).
macro(_ulfius_cap_bool _out _value)
    if (${_value})
        set(${_out} "true")
    else ()
        set(${_out} "false")
    endif ()
endmacro()

# Convert a version string into a JSON value: a quoted string when the
# capability is enabled and the version is known, otherwise the literal null.
macro(_ulfius_cap_version _out _enabled _value)
    if (${_enabled} AND NOT "${_value}" STREQUAL "")
        set(${_out} "\"${_value}\"")
    else ()
        set(${_out} "null")
    endif ()
endmacro()

function(ulfius_write_capabilities_summary)
    set(_one_value_args TEMPLATE OUTPUT_FILE)
    cmake_parse_arguments(UCAP "" "${_one_value_args}" "" ${ARGN})

    if (NOT UCAP_TEMPLATE)
        message(FATAL_ERROR "ulfius_write_capabilities_summary: TEMPLATE is required")
    endif ()
    if (NOT EXISTS "${UCAP_TEMPLATE}")
        message(FATAL_ERROR "ulfius_write_capabilities_summary: template not found: ${UCAP_TEMPLATE}")
    endif ()
    if (NOT UCAP_OUTPUT_FILE)
        message(FATAL_ERROR "ulfius_write_capabilities_summary: OUTPUT_FILE is required")
    endif ()

    # identity / version
    set(ULFIUS_CAP_NAME "${PROJECT_NAME}")
    if (NOT ULFIUS_CAP_NAME)
        set(ULFIUS_CAP_NAME "ulfius")
    endif ()
    set(ULFIUS_CAP_VERSION "${PROJECT_VERSION}")
    math(EXPR ULFIUS_CAP_VERSION_NUMBER
         "(${PROJECT_VERSION_MAJOR} << 16) | (${PROJECT_VERSION_MINOR} << 8) | ${PROJECT_VERSION_PATCH}")

    # capability flags -> JSON booleans
    _ulfius_cap_bool(ULFIUS_CAP_JANSSON_ENABLED         "${WITH_JANSSON}")
    _ulfius_cap_bool(ULFIUS_CAP_CURL_ENABLED            "${WITH_CURL}")
    _ulfius_cap_bool(ULFIUS_CAP_GNUTLS_ENABLED          "${WITH_GNUTLS}")
    _ulfius_cap_bool(ULFIUS_CAP_WEBSOCKET_ENABLED       "${WITH_WEBSOCKET}")
    _ulfius_cap_bool(ULFIUS_CAP_WS_MESSAGE_LIST_ENABLED "${WITH_WEBSOCKET_MESSAGE_LIST}")
    _ulfius_cap_bool(ULFIUS_CAP_YDER_ENABLED            "${WITH_YDER}")

    # provider versions -> JSON string or null (null when the capability is off)
    _ulfius_cap_version(ULFIUS_CAP_JANSSON_VERSION "${WITH_JANSSON}"   "${JANSSON_VERSION_STRING}")
    _ulfius_cap_version(ULFIUS_CAP_CURL_VERSION    "${WITH_CURL}"      "${CURL_VERSION_STRING}")
    _ulfius_cap_version(ULFIUS_CAP_GNUTLS_VERSION  "${WITH_GNUTLS}"    "${GNUTLS_VERSION_STRING}")
    _ulfius_cap_version(ULFIUS_CAP_MHD_VERSION     "${WITH_WEBSOCKET}" "${MHD_VERSION_STRING}")
    _ulfius_cap_version(ULFIUS_CAP_YDER_VERSION    "${WITH_YDER}"      "${YDER_VERSION_STRING}")

    # build artifacts
    _ulfius_cap_bool(ULFIUS_CAP_BUILD_SHARED "${BUILD_SHARED}")
    _ulfius_cap_bool(ULFIUS_CAP_BUILD_STATIC "${BUILD_STATIC}")
    _ulfius_cap_bool(ULFIUS_CAP_BUILD_UWSC   "${BUILD_UWSC}")

    configure_file("${UCAP_TEMPLATE}" "${UCAP_OUTPUT_FILE}" @ONLY)
endfunction()
