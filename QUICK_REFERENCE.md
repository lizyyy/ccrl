# Quick Reference: File Upload Metadata Feature

## What Changed?

When handling multipart/form-data uploads WITHOUT `file_upload_callback`, applications can now access three metadata fields instead of just one:

**Before:**
- `<key>_filename` ✅ (available)
- Content-type ❌ (not available)
- Transfer-encoding ❌ (not available)

**After:**
- `<key>_filename` ✅
- `<key>_content_type` ✅ **NEW**
- `<key>_transfer_encoding` ✅ **NEW**

## Quick Example

```c
// For a file uploaded with field name "document"
const char * content = u_map_get(request->map_post_body, "document");
const char * filename = u_map_get(request->map_post_body, "document_filename");
const char * content_type = u_map_get(request->map_post_body, "document_content_type");  // NEW!
const char * encoding = u_map_get(request->map_post_body, "document_transfer_encoding");  // NEW!

if (filename != NULL) {
  printf("Uploaded: %s (%s, %zd bytes)\n",
         filename,
         content_type ? content_type : "unknown type",
         u_map_get_length(request->map_post_body, "document"));
}
```

## Test with curl

```bash
# Upload a file with explicit content-type
curl -X POST http://localhost:8080/upload \
  -F "file=@document.pdf;type=application/pdf"

# The server will see:
# - file: <binary content>
# - file_filename: "document.pdf"
# - file_content_type: "application/pdf"
# - file_transfer_encoding: "binary"
```

## Key Points

1. **Backward Compatible**: Existing code works unchanged
2. **Optional**: Metadata keys only present when provided by client
3. **First-Occurrence**: For duplicate fields, first metadata is preserved
4. **UTF-8 Safe**: Respects `check_utf8` setting
5. **No Callback Needed**: Works without `file_upload_callback`

## Files Changed

- `src/ulfius.c`: Core implementation (+15 lines)
- `include/ulfius.h`: Documentation (1 line)
- `test/framework.c`: Test coverage (+150 lines)

## Test Results

```
✅ All 29 tests pass (100% success)
✅ New test: test_ulfius_file_upload_metadata
   - Basic metadata extraction
   - Duplicate field handling
   - UTF-8 validation
```

## When to Use

**Use this feature when:**
- You need file metadata (content-type, encoding)
- You're using the simple non-callback approach
- Files fit in memory (not streaming)

**Use `file_upload_callback` when:**
- You need streaming/chunked processing
- Files are very large
- You need custom upload handling

## Migration

No migration needed! The feature is automatic:

```c
// Old code (still works)
const char * filename = u_map_get(request->map_post_body, "file_filename");

// New code (optional)
const char * filename = u_map_get(request->map_post_body, "file_filename");
const char * content_type = u_map_get(request->map_post_body, "file_content_type");
```

## More Information

- See `FILE_UPLOAD_METADATA_CHANGES.md` for detailed documentation
- See `example_programs/file_upload_example/` for complete example
- See `test/framework.c` for test cases
