package workflow

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/client/dtmgrpc/dtmgpb"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/encoding/protojson"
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

func serveDtmReply(status, result, rollbackReason string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := &dtmgpb.DtmProgressesReply{
			Transaction: &dtmgpb.DtmTransaction{
				Gid:            "test-gid",
				Status:         status,
				Result:         result,
				RollbackReason: rollbackReason,
			},
		}
		data, _ := protojson.Marshal(reply)
		w.Header().Set("Content-Type", "application/json")
		w.Write(data)
	}))
}

func newTestWorkflow(dtmURL string) *Workflow {
	wf := &Workflow{
		TransBase: dtmimp.NewTransBase("test-gid", "workflow", dtmURL, ""),
		workflowImp: workflowImp{
			currentOp: dtmimp.OpAction,
		},
	}
	wf.Protocol = dtmimp.ProtocolHTTP
	wf.Options.GRPCError2DtmError = GrpcError2DtmError
	return wf
}

func TestReentrySucceedEmptyResult(t *testing.T) {
	srv := serveDtmReply(dtmcli.StatusSucceed, "", "")
	defer srv.Close()

	wf := newTestWorkflow(srv.URL)
	res, err := wf.process(func(wf *Workflow, data []byte) ([]byte, error) {
		t.Fatal("handler should not be called for already-succeeded transaction")
		return nil, nil
	}, nil)
	assert.NoError(t, err)
	assert.Nil(t, res)
}

func TestReentrySucceedNormalResult(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("workflow-result"))
	srv := serveDtmReply(dtmcli.StatusSucceed, encoded, "")
	defer srv.Close()

	wf := newTestWorkflow(srv.URL)
	res, err := wf.process(func(wf *Workflow, data []byte) ([]byte, error) {
		t.Fatal("handler should not be called for already-succeeded transaction")
		return nil, nil
	}, nil)
	assert.NoError(t, err)
	assert.Equal(t, []byte("workflow-result"), res)
}

func TestReentrySucceedCorruptedResult(t *testing.T) {
	srv := serveDtmReply(dtmcli.StatusSucceed, "!!!invalid-base64!!!", "")
	defer srv.Close()

	wf := newTestWorkflow(srv.URL)
	res, err := wf.process(func(wf *Workflow, data []byte) ([]byte, error) {
		t.Fatal("handler should not be called for already-succeeded transaction")
		return nil, nil
	}, nil)
	assert.Error(t, err)
	assert.Nil(t, res)
	assert.Contains(t, err.Error(), "corrupted result")
	assert.Contains(t, err.Error(), "test-gid")
}

func TestReentryFailed(t *testing.T) {
	srv := serveDtmReply(dtmcli.StatusFailed, "", "business error")
	defer srv.Close()

	wf := newTestWorkflow(srv.URL)
	res, err := wf.process(func(wf *Workflow, data []byte) ([]byte, error) {
		t.Fatal("handler should not be called for already-failed transaction")
		return nil, nil
	}, nil)
	assert.Error(t, err)
	assert.Nil(t, res)
	assert.ErrorIs(t, err, dtmcli.ErrFailure)
}
