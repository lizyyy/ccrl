/**
 * Example demonstrating file upload metadata extraction without file_upload_callback
 *
 * This example shows how to access file metadata (filename, content-type,
 * transfer-encoding) from multipart/form-data uploads when NOT using the
 * file_upload_callback mechanism.
 *
 * Build:
 *   gcc -o file_upload_example file_upload_example.c -lulfius -lorcania -lyder
 *
 * Test with curl:
 *   curl -X POST http://localhost:8080/upload \
 *     -F "file1=@test.txt;type=text/plain" \
 *     -F "file2=@image.png;type=image/png" \
 *     -F "description=My files"
 */

#include <stdio.h>
#include <string.h>
#include <ulfius.h>

#define PORT 8080

/**
 * Callback function to handle file uploads
 */
int callback_upload(const struct _u_request * request,
                    struct _u_response * response,
                    void * user_data) {
  (void)user_data;

  printf("=== File Upload Request ===\n");

  // Iterate through all post body parameters
  const char ** keys = u_map_enum_keys(request->map_post_body);
  if (keys != NULL) {
    for (int i = 0; keys[i] != NULL; i++) {
      const char * key = keys[i];

      // Skip metadata keys (they end with _filename, _content_type, or _transfer_encoding)
      if (strstr(key, "_filename") != NULL ||
          strstr(key, "_content_type") != NULL ||
          strstr(key, "_transfer_encoding") != NULL) {
        continue;
      }

      // Get the value (file content or regular field)
      const char * value = u_map_get(request->map_post_body, key);
      ssize_t length = u_map_get_length(request->map_post_body, key);

      // Check if this is a file upload by looking for companion keys
      char filename_key[256], content_type_key[256], transfer_encoding_key[256];
      snprintf(filename_key, sizeof(filename_key), "%s_filename", key);
      snprintf(content_type_key, sizeof(content_type_key), "%s_content_type", key);
      snprintf(transfer_encoding_key, sizeof(transfer_encoding_key), "%s_transfer_encoding", key);

      const char * filename = u_map_get(request->map_post_body, filename_key);

      if (filename != NULL) {
        // This is a file upload
        const char * content_type = u_map_get(request->map_post_body, content_type_key);
        const char * transfer_encoding = u_map_get(request->map_post_body, transfer_encoding_key);

        printf("\nFile field: %s\n", key);
        printf("  Filename:          %s\n", filename);
        printf("  Content-Type:      %s\n", content_type ? content_type : "(not specified)");
        printf("  Transfer-Encoding: %s\n", transfer_encoding ? transfer_encoding : "(not specified)");
        printf("  Size:              %zd bytes\n", length);

        // Print first 100 bytes of content as preview
        if (length > 0 && value != NULL) {
          printf("  Content preview:   ");
          for (ssize_t j = 0; j < length && j < 100; j++) {
            if (value[j] >= 32 && value[j] < 127) {
              putchar(value[j]);
            } else {
              putchar('.');
            }
          }
          if (length > 100) {
            printf("...");
          }
          printf("\n");
        }
      } else {
        // This is a regular form field
        printf("\nForm field: %s\n", key);
        printf("  Value: %.*s\n", (int)length, value ? value : "");
      }
    }
  }

  printf("\n===========================\n");

  ulfius_set_string_body_response(response, 200, "Upload successful\n");
  return U_CALLBACK_CONTINUE;
}

int main(void) {
  struct _u_instance u_instance;

  // Initialize instance
  if (ulfius_init_instance(&u_instance, PORT, NULL, NULL) != U_OK) {
    fprintf(stderr, "Error: failed to initialize instance\n");
    return 1;
  }

  // Add endpoint for file uploads
  if (ulfius_add_endpoint_by_val(&u_instance, "POST", "upload", NULL, 0,
                                  &callback_upload, NULL) != U_OK) {
    fprintf(stderr, "Error: failed to add endpoint\n");
    ulfius_clean_instance(&u_instance);
    return 1;
  }

  // Start framework
  if (ulfius_start_framework(&u_instance) != U_OK) {
    fprintf(stderr, "Error: failed to start framework\n");
    ulfius_clean_instance(&u_instance);
    return 1;
  }

  printf("Server started on port %d\n", PORT);
  printf("Upload files with: curl -X POST http://localhost:%d/upload -F \"file=@filename\"\n", PORT);
  printf("Press Ctrl+C to stop\n\n");

  // Wait for user interrupt
  while (u_instance.status == U_STATUS_RUNNING) {
    sleep(1);
  }

  // Cleanup
  ulfius_stop_framework(&u_instance);
  ulfius_clean_instance(&u_instance);

  return 0;
}
