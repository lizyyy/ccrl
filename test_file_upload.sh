#!/bin/bash
# Test script for file upload metadata feature
# This script demonstrates the new content-type and transfer-encoding metadata

echo "=== Ulfius File Upload Metadata Test ==="
echo ""

# Create test files
echo "This is a plain text file" > test1.txt
echo '{"json": "data", "number": 42}' > test2.json
dd if=/dev/urandom of=test3.bin bs=1024 count=1 2>/dev/null

echo "Created test files:"
ls -lh test*.txt test*.json test*.bin 2>/dev/null
echo ""

# Compile example program if it doesn't exist
if [ ! -f example_programs/file_upload_example/file_upload_example ]; then
  echo "Compiling example program..."
  cd example_programs/file_upload_example
  gcc -o file_upload_example file_upload_example.c -I../../include -L../../src -lulfius -lorcania -lyder 2>&1
  if [ $? -eq 0 ]; then
    echo "Compilation successful"
  else
    echo "Compilation failed, trying with pkg-config..."
    gcc -o file_upload_example file_upload_example.c -I../../include $(pkg-config --cflags liborcania libyder) -L../../src -lulfius $(pkg-config --libs liborcania libyder) 2>&1
  fi
  cd ../..
fi

echo ""
echo "Test scenarios:"
echo "1. Upload text file with explicit content-type"
echo "   curl -X POST http://localhost:8080/upload -F \"file=@test1.txt;type=text/plain\""
echo ""
echo "2. Upload JSON file"
echo "   curl -X POST http://localhost:8080/upload -F \"data=@test2.json;type=application/json\""
echo ""
echo "3. Upload binary file"
echo "   curl -X POST http://localhost:8080/upload -F \"binary=@test3.bin;type=application/octet-stream\""
echo ""
echo "4. Upload multiple files with different keys"
echo "   curl -X POST http://localhost:8080/upload \\"
echo "     -F \"avatar=@test1.txt;type=text/plain\" \\"
echo "     -F \"document=@test2.json;type=application/json\" \\"
echo "     -F \"description=My files\""
echo ""
echo "5. Upload multiple files with same key (duplicate fields)"
echo "   curl -X POST http://localhost:8080/upload \\"
echo "     -F \"files=@test1.txt;type=text/plain\" \\"
echo "     -F \"files=@test2.json;type=application/json\""
echo ""

# Clean up function
cleanup() {
  echo ""
  echo "Cleaning up test files..."
  rm -f test1.txt test2.json test3.bin
}

trap cleanup EXIT

echo "To test manually:"
echo "1. Start the example server in another terminal:"
echo "   DYLD_LIBRARY_PATH=src ./example_programs/file_upload_example/file_upload_example"
echo ""
echo "2. Run the curl commands above"
echo ""
echo "3. Observe the metadata output in the server terminal"
echo ""

# Uncomment to run automated tests (requires server to be running)
# echo "Running automated tests..."
# curl -s -X POST http://localhost:8080/upload -F "file=@test1.txt;type=text/plain"
# echo ""
# curl -s -X POST http://localhost:8080/upload -F "data=@test2.json;type=application/json"
# echo ""
