package workflow

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/stretchr/testify/assert"
)

func TestAbnormal(t *testing.T) {
	fname := dtmimp.GetFuncName()
	_, err := defaultFac.execute(context.Background(), fname, fname, nil)
	assert.Error(t, err)

	err = defaultFac.register(fname, func(wf *Workflow, data []byte) ([]byte, error) { return nil, nil })
	assert.Nil(t, err)
	err = defaultFac.register(fname, nil)
	assert.Error(t, err)

	ws := &workflowServer{}
	_, err = ws.Execute(context.Background(), nil)
	assert.Contains(t, err.Error(), "call workflow.InitGrpc first")
}

func TestDecodeWorkflowResult(t *testing.T) {
	// Empty result string should return nil without error (backward compat with old data)
	decoded, err := decodeWorkflowResult("")
	assert.Nil(t, err)
	assert.Nil(t, decoded)

	// Valid base64-encoded result should decode correctly
	original := []byte("result of workflow")
	encoded := base64.StdEncoding.EncodeToString(original)
	decoded, err = decodeWorkflowResult(encoded)
	assert.Nil(t, err)
	assert.Equal(t, original, decoded)

	// base64 encoding of empty bytes produces "", which is treated as nil (backward compat)
	encodedNil := base64.StdEncoding.EncodeToString([]byte{})
	assert.Equal(t, "", encodedNil) // confirms empty bytes encode to empty string
	decoded, err = decodeWorkflowResult(encodedNil)
	assert.Nil(t, err)
	assert.Nil(t, decoded)

	// Invalid base64 should return a wrapped error with "corrupted" message
	decoded, err = decodeWorkflowResult("not-valid-base64!!!")
	assert.Error(t, err)
	assert.Nil(t, decoded)
	assert.Contains(t, err.Error(), "corrupted workflow result data")
}
