package restful

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
)

type keyvalue struct {
	readCalled  bool
	writeCalled bool
}

func (kv *keyvalue) Read(req *Request, v interface{}) error {
	//t := reflect.TypeOf(v)
	//rv := reflect.ValueOf(v)
	kv.readCalled = true
	return nil
}

func (kv *keyvalue) Write(resp *Response, status int, v interface{}) error {
	t := reflect.TypeOf(v)
	rv := reflect.ValueOf(v)
	for ix := 0; ix < t.NumField(); ix++ {
		sf := t.Field(ix)
		io.WriteString(resp, sf.Name)
		io.WriteString(resp, "=")
		io.WriteString(resp, fmt.Sprintf("%v\n", rv.Field(ix).Interface()))
	}
	kv.writeCalled = true
	return nil
}

// go test -v -test.run TestKeyValueEncoding ...restful
func TestKeyValueEncoding(t *testing.T) {
	type Book struct {
		Title         string
		Author        string
		PublishedYear int
	}
	kv := new(keyvalue)
	RegisterEntityAccessor("application/kv", kv)
	b := Book{"Singing for Dummies", "john doe", 2015}

	// Write
	httpWriter := httptest.NewRecorder()
	//								Accept									Produces
	resp := Response{ResponseWriter: httpWriter, requestAccept: "application/kv,*/*;q=0.8", routeProduces: []string{"application/kv"}, prettyPrint: true}
	resp.WriteEntity(b)
	t.Log(string(httpWriter.Body.Bytes()))
	if !kv.writeCalled {
		t.Error("Write never called")
	}

	// Read
	bodyReader := bytes.NewReader(httpWriter.Body.Bytes())
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", "application/kv; charset=UTF-8")
	request := NewRequest(httpRequest)
	var bb Book
	request.ReadEntity(&bb)
	if !kv.readCalled {
		t.Error("Read never called")
	}
}

// TestUnregisterEntityAccessor verifies that a registered accessor can be removed.
func TestUnregisterEntityAccessor(t *testing.T) {
	kv := new(keyvalue)
	mime := "application/x-test-unreg"

	// Register and verify it's accessible
	RegisterEntityAccessor(mime, kv)
	_, ok := entityAccessRegistry.accessorAt(mime)
	if !ok {
		t.Fatal("expected accessor to be registered")
	}

	// Unregister and verify it's gone
	UnregisterEntityAccessor(mime)
	_, ok = entityAccessRegistry.accessorAt(mime)
	if ok {
		t.Fatal("expected accessor to be unregistered")
	}
}

// TestUnregisterNonExistent verifies that unregistering a MIME type that was never
// registered does not panic or cause errors.
func TestUnregisterNonExistent(t *testing.T) {
	// Should not panic
	UnregisterEntityAccessor("application/x-never-registered")
}

// TestUnregisterDoesNotAffectOthers verifies that unregistering one MIME type
// does not affect other registered accessors.
func TestUnregisterDoesNotAffectOthers(t *testing.T) {
	defer RestoreDefaultEntityAccessors()

	kv1 := new(keyvalue)
	kv2 := new(keyvalue)
	RegisterEntityAccessor("application/x-test-a", kv1)
	RegisterEntityAccessor("application/x-test-b", kv2)

	UnregisterEntityAccessor("application/x-test-a")

	_, okA := entityAccessRegistry.accessorAt("application/x-test-a")
	_, okB := entityAccessRegistry.accessorAt("application/x-test-b")
	if okA {
		t.Error("accessor A should have been removed")
	}
	if !okB {
		t.Error("accessor B should still be registered")
	}

	// Cleanup
	UnregisterEntityAccessor("application/x-test-b")
}

// TestRestoreDefaultEntityAccessors verifies that the built-in JSON and XML
// accessors are re-registered after being overridden or removed.
func TestRestoreDefaultEntityAccessors(t *testing.T) {
	// Override JSON with a custom accessor
	custom := new(keyvalue)
	RegisterEntityAccessor(MIME_JSON, custom)

	// Verify it's the custom one
	w, ok := entityAccessRegistry.accessorAt(MIME_JSON)
	if !ok {
		t.Fatal("JSON accessor missing")
	}
	if _, isCustom := w.(*keyvalue); !isCustom {
		t.Fatal("expected custom keyvalue accessor")
	}

	// Remove JSON entirely
	UnregisterEntityAccessor(MIME_JSON)
	_, ok = entityAccessRegistry.accessorAt(MIME_JSON)
	if ok {
		t.Fatal("JSON accessor should have been removed")
	}

	// Restore defaults
	RestoreDefaultEntityAccessors()

	// Verify JSON is back and is the built-in type
	w, ok = entityAccessRegistry.accessorAt(MIME_JSON)
	if !ok {
		t.Fatal("JSON accessor should have been restored")
	}
	if _, isBuiltin := w.(entityJSONAccess); !isBuiltin {
		t.Errorf("expected entityJSONAccess, got %T", w)
	}

	// Verify XML is still the built-in type
	w, ok = entityAccessRegistry.accessorAt(MIME_XML)
	if !ok {
		t.Fatal("XML accessor should be present")
	}
	if _, isBuiltin := w.(entityXMLAccess); !isBuiltin {
		t.Errorf("expected entityXMLAccess, got %T", w)
	}
}

// TestRestoreDefaultsAfterOverride verifies the full lifecycle:
// default -> override -> restore -> default behavior works correctly.
func TestRestoreDefaultsAfterOverride(t *testing.T) {
	type Payload struct {
		Name string `json:"name" xml:"name"`
	}

	// Override JSON with a custom accessor that tracks calls
	custom := new(keyvalue)
	RegisterEntityAccessor(MIME_JSON, custom)

	// Restore to defaults
	RestoreDefaultEntityAccessors()

	// Verify that actual JSON encoding works with the restored accessor
	httpWriter := httptest.NewRecorder()
	resp := Response{
		ResponseWriter: httpWriter,
		requestAccept:  MIME_JSON,
		routeProduces:  []string{MIME_JSON},
	}
	p := Payload{Name: "test"}
	resp.WriteEntity(p)

	if custom.writeCalled {
		t.Error("custom accessor should not have been called after restore")
	}

	var decoded Payload
	if err := json.Unmarshal(httpWriter.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("failed to decode JSON response: %v", err)
	}
	if decoded.Name != "test" {
		t.Errorf("expected Name=test, got %s", decoded.Name)
	}
}

// TestConcurrentRegisterUnregister verifies thread safety of concurrent
// Register, Unregister, and lookup operations.
func TestConcurrentRegisterUnregister(t *testing.T) {
	defer RestoreDefaultEntityAccessors()

	const goroutines = 50
	const iterations = 100
	var wg sync.WaitGroup

	// Pre-register some accessors
	for i := 0; i < goroutines; i++ {
		mime := fmt.Sprintf("application/x-concurrent-%d", i)
		RegisterEntityAccessor(mime, new(keyvalue))
	}

	wg.Add(goroutines * 3)

	// Writers: register
	for i := 0; i < goroutines; i++ {
		go func(id int) {
			defer wg.Done()
			mime := fmt.Sprintf("application/x-concurrent-%d", id)
			for j := 0; j < iterations; j++ {
				RegisterEntityAccessor(mime, new(keyvalue))
			}
		}(i)
	}

	// Writers: unregister
	for i := 0; i < goroutines; i++ {
		go func(id int) {
			defer wg.Done()
			mime := fmt.Sprintf("application/x-concurrent-%d", id)
			for j := 0; j < iterations; j++ {
				UnregisterEntityAccessor(mime)
			}
		}(i)
	}

	// Readers: lookup
	for i := 0; i < goroutines; i++ {
		go func(id int) {
			defer wg.Done()
			mime := fmt.Sprintf("application/x-concurrent-%d", id)
			for j := 0; j < iterations; j++ {
				entityAccessRegistry.accessorAt(mime)
			}
		}(i)
	}

	wg.Wait()

	// No panics or data races = success. Clean up.
	for i := 0; i < goroutines; i++ {
		UnregisterEntityAccessor(fmt.Sprintf("application/x-concurrent-%d", i))
	}
}

// TestUnregisterCleanupInTestPattern demonstrates the intended test cleanup
// pattern: register custom accessor, defer unregister, verify isolation.
func TestUnregisterCleanupInTestPattern(t *testing.T) {
	type Message struct {
		Text string `json:"text"`
	}

	// Simulate a test that registers a custom accessor and cleans up
	t.Run("subtest with custom accessor", func(t *testing.T) {
		customMime := "application/x-test-cleanup"
		kv := new(keyvalue)
		RegisterEntityAccessor(customMime, kv)
		defer UnregisterEntityAccessor(customMime)

		_, ok := entityAccessRegistry.accessorAt(customMime)
		if !ok {
			t.Fatal("custom accessor should be accessible within subtest")
		}
	})

	// After subtest, the custom accessor should be gone
	_, ok := entityAccessRegistry.accessorAt("application/x-test-cleanup")
	if ok {
		t.Error("custom accessor should have been cleaned up by defer")
	}

	// Built-in JSON should still work
	bodyReader := bytes.NewReader([]byte(`{"text":"hello"}`))
	httpRequest, _ := http.NewRequest("GET", "/test", bodyReader)
	httpRequest.Header.Set("Content-Type", MIME_JSON)
	request := NewRequest(httpRequest)
	var msg Message
	if err := request.ReadEntity(&msg); err != nil {
		t.Fatalf("JSON read should still work: %v", err)
	}
	if msg.Text != "hello" {
		t.Errorf("expected Text=hello, got %s", msg.Text)
	}
}
