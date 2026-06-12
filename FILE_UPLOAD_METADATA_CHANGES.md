# File Upload Metadata Enhancement

## Summary

This change exposes file metadata (content-type and transfer-encoding) in `map_post_body` when handling multipart/form-data uploads without using the `file_upload_callback` mechanism.

## Problem

Previously, when applications did NOT use `file_upload_callback`, only the filename was exposed via the companion key `<key>_filename` in `map_post_body`. The content-type and transfer-encoding metadata provided by libmicrohttpd were silently discarded, forcing applications that needed this metadata to implement the more complex `file_upload_callback` mechanism.

## Solution

The non-callback path in `mhd_iterate_post_data()` now stores two additional companion keys for file uploads:

- `<key>_content_type`: The MIME type of the uploaded file (e.g., "text/plain", "image/png")
- `<key>_transfer_encoding`: The transfer encoding used (e.g., "binary", "base64")

These companion keys follow the same pattern as the existing `<key>_filename` key:
- Only added when `filename != NULL` (i.e., it's a file upload field)
- Only the first occurrence is stored (subsequent chunks don't overwrite)
- Stored as regular string values in `map_post_body`
- Fully backward compatible - existing code continues to work unchanged

## Changes

### 1. Core Implementation (`src/ulfius.c`)

Modified `mhd_iterate_post_data()` function (lines 337-437):

```c
// Added new variables
char * filename_param = NULL, * content_type_param = NULL, * transfer_encoding_param = NULL, * data_concat = NULL;

// Store content-type metadata
if (content_type != NULL) {
  content_type_param = msprintf("%s_content_type", key);
  if (!u_map_has_key((struct _u_map *)con_info->request->map_post_body, content_type_param) &&
      u_map_put((struct _u_map *)con_info->request->map_post_body, content_type_param, content_type) != U_OK) {
    y_log_message(Y_LOG_LEVEL_ERROR, "Ulfius - Error u_map_put content_type value");
  }
}

// Store transfer-encoding metadata
if (transfer_encoding != NULL) {
  transfer_encoding_param = msprintf("%s_transfer_encoding", key);
  if (!u_map_has_key((struct _u_map *)con_info->request->map_post_body, transfer_encoding_param) &&
      u_map_put((struct _u_map *)con_info->request->map_post_body, transfer_encoding_param, transfer_encoding) != U_OK) {
    y_log_message(Y_LOG_LEVEL_ERROR, "Ulfius - Error u_map_put transfer_encoding value");
  }
}

// Cleanup
o_free(content_type_param);
o_free(transfer_encoding_param);
```

### 2. API Documentation (`include/ulfius.h`)

Updated the documentation for `map_post_body` field in `struct _u_request` (line 255):

```c
struct _u_map * map_post_body; /* !< map containing the post body variables (if available),
                                  for file uploads in multipart/form-data without file_upload_callback,
                                  companion keys are added: <key>_filename for the filename,
                                  <key>_content_type for the MIME type, and
                                  <key>_transfer_encoding for the transfer encoding */
```

### 3. Test Coverage (`test/framework.c`)

Added comprehensive test `test_ulfius_file_upload_metadata` with three scenarios:

1. **Basic file upload with metadata**: Verifies that content-type is correctly stored
2. **Duplicate file fields**: Ensures first occurrence metadata is preserved (no overwrite)
3. **UTF-8 validation**: Confirms that binary data is rejected when `check_utf8` is enabled, while text files are accepted

Added three callback functions:
- `callback_function_file_metadata`: Tests basic metadata extraction
- `callback_function_duplicate_file_fields`: Tests duplicate field handling
- `callback_function_file_utf8_check`: Tests UTF-8 validation behavior

### 4. Example Program

Created `example_programs/file_upload_example/file_upload_example.c` demonstrating:
- How to iterate through post body parameters
- How to detect file uploads using companion keys
- How to extract and display all metadata
- How to distinguish file fields from regular form fields

## Usage Example

```c
int callback_upload(const struct _u_request * request,
                    struct _u_response * response,
                    void * user_data) {
  // For a file uploaded with key "avatar"
  const char * file_content = u_map_get(request->map_post_body, "avatar");
  const char * filename = u_map_get(request->map_post_body, "avatar_filename");
  const char * content_type = u_map_get(request->map_post_body, "avatar_content_type");
  const char * transfer_encoding = u_map_get(request->map_post_body, "avatar_transfer_encoding");

  if (filename != NULL) {
    printf("Uploaded file: %s\n", filename);
    printf("MIME type: %s\n", content_type ? content_type : "unknown");
    printf("Encoding: %s\n", transfer_encoding ? transfer_encoding : "unknown");
    printf("Size: %zd bytes\n", u_map_get_length(request->map_post_body, "avatar"));
  }

  return U_CALLBACK_CONTINUE;
}
```

## Backward Compatibility

This change is **100% backward compatible**:
- Existing applications continue to work without modification
- The new companion keys are only added when metadata is available
- The `<key>_filename` behavior remains unchanged
- Applications can ignore the new keys if not needed
- No changes to the public API or struct definitions

## Testing

All existing tests pass (29/29), including the new comprehensive test:

```
Running suite(s): Ulfius framework function tests
100%: Checks: 29, Failures: 0, Errors: 0
```

The new test `test_ulfius_file_upload_metadata` covers:
- ✓ File upload with explicit content-type
- ✓ Duplicate file fields (same key name)
- ✓ UTF-8 validation with file uploads
- ✓ Metadata extraction from map_post_body
- ✓ First-occurrence preservation (no overwrite)

## Benefits

1. **Simplified API**: Applications can access file metadata without implementing streaming callbacks
2. **Consistency**: All file metadata (filename, content-type, transfer-encoding) now available in one place
3. **Better UX**: More intuitive for simple file upload scenarios
4. **No Breaking Changes**: Fully backward compatible with existing code
5. **Well Tested**: Comprehensive test coverage including edge cases

## Files Modified

- `src/ulfius.c`: Core implementation (15 lines added)
- `include/ulfius.h`: Documentation update (1 line modified)
- `test/framework.c`: Test coverage (150 lines added)
- `example_programs/file_upload_example/file_upload_example.c`: New example program (150 lines)

## Migration Guide

### Before (only filename available)

```c
const char * filename = u_map_get(request->map_post_body, "file_filename");
// No way to get content-type without file_upload_callback
```

### After (all metadata available)

```c
const char * filename = u_map_get(request->map_post_body, "file_filename");
const char * content_type = u_map_get(request->map_post_body, "file_content_type");
const char * transfer_encoding = u_map_get(request->map_post_body, "file_transfer_encoding");
```

No code changes required - the new keys are automatically populated!
