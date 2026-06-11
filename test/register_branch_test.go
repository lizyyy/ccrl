package test

import (
	"context"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/client/dtmgrpc"
	"github.com/dtm-labs/dtm/client/dtmgrpc/dtmgpb"
	"github.com/dtm-labs/dtm/client/workflow"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/dtm-labs/dtm/test/busi"
	"github.com/go-resty/resty/v2"
	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/emptypb"
)

// --- HTTP abnormal field tests ---

func TestRegisterBranchEmptyGid(t *testing.T) {
	resp, err := dtmcli.GetRestyClient().R().SetBody(map[string]string{
		"gid":        "",
		"branch_id":  "01",
		"trans_type": "tcc",
	}).Post(dtmutil.DefaultHTTPServer + "/registerBranch")
	assert.Nil(t, err)
	assert.Equal(t, 409, resp.StatusCode())
	assert.Contains(t, resp.String(), "gid must not be empty")
}

func TestRegisterBranchEmptyBranchID(t *testing.T) {
	resp, err := dtmcli.GetRestyClient().R().SetBody(map[string]string{
		"gid":        "test-gid",
		"branch_id":  "",
		"trans_type": "tcc",
	}).Post(dtmutil.DefaultHTTPServer + "/registerBranch")
	assert.Nil(t, err)
	assert.Equal(t, 409, resp.StatusCode())
	assert.Contains(t, resp.String(), "branch_id must not be empty")
}

func TestRegisterBranchEmptyTransType(t *testing.T) {
	resp, err := dtmcli.GetRestyClient().R().SetBody(map[string]string{
		"gid":        "test-gid",
		"branch_id":  "01",
		"trans_type": "",
	}).Post(dtmutil.DefaultHTTPServer + "/registerBranch")
	assert.Nil(t, err)
	assert.Equal(t, 409, resp.StatusCode())
	assert.Contains(t, resp.String(), "trans_type must not be empty")
}

// --- JSON-RPC abnormal field tests ---

func TestRegisterBranchJrpcEmptyGid(t *testing.T) {
	resp, err := dtmcli.GetRestyClient().R().SetBody(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "registerBranch",
		"params": map[string]string{
			"gid":        "",
			"branch_id":  "01",
			"trans_type": "tcc",
		},
		"id": "no-use",
	}).Post(dtmutil.DefaultJrpcServer)
	assert.Nil(t, err)
	assert.Contains(t, resp.String(), "-32901")
	assert.Contains(t, resp.String(), "gid must not be empty")
}

func TestRegisterBranchJrpcEmptyBranchID(t *testing.T) {
	resp, err := dtmcli.GetRestyClient().R().SetBody(map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  "registerBranch",
		"params": map[string]string{
			"gid":        "test-gid",
			"branch_id":  "",
			"trans_type": "tcc",
		},
		"id": "no-use",
	}).Post(dtmutil.DefaultJrpcServer)
	assert.Nil(t, err)
	assert.Contains(t, resp.String(), "-32901")
	assert.Contains(t, resp.String(), "branch_id must not be empty")
}

// --- gRPC abnormal field tests ---

func TestRegisterBranchGrpcEmptyGid(t *testing.T) {
	_, err := busi.DtmClient.RegisterBranch(context.Background(), &dtmgpb.DtmBranchRequest{
		Gid:       "",
		BranchID:  "01",
		TransType: "tcc",
		Data:      map[string]string{},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "gid must not be empty")
}

func TestRegisterBranchGrpcEmptyBranchID(t *testing.T) {
	_, err := busi.DtmClient.RegisterBranch(context.Background(), &dtmgpb.DtmBranchRequest{
		Gid:       "test-gid",
		BranchID:  "",
		TransType: "tcc",
		Data:      map[string]string{},
	})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "branch_id must not be empty")
}

// --- Normal TCC path via HTTP ---

func TestRegisterBranchTccNormal(t *testing.T) {
	req := busi.GenReqHTTP(30, false, false)
	gid := dtmimp.GetFuncName()
	err := dtmcli.TccGlobalTransaction(dtmutil.DefaultHTTPServer, gid, func(tcc *dtmcli.Tcc) (*resty.Response, error) {
		_, err := tcc.CallBranch(req, Busi+"/TransOut", Busi+"/TransOutConfirm", Busi+"/TransOutRevert")
		assert.Nil(t, err)
		return tcc.CallBranch(req, Busi+"/TransIn", Busi+"/TransInConfirm", Busi+"/TransInRevert")
	})
	assert.Nil(t, err)
	waitTransProcessed(gid)
	assert.Equal(t, StatusSucceed, getTransStatus(gid))
	assert.Equal(t, []string{StatusPrepared, StatusSucceed, StatusPrepared, StatusSucceed}, getBranchesStatus(gid))
}

// --- Normal TCC path via gRPC ---

func TestRegisterBranchTccGrpcNormal(t *testing.T) {
	req := busi.GenReqGrpc(30, false, false)
	gid := dtmimp.GetFuncName()
	err := dtmgrpc.TccGlobalTransaction(dtmutil.DefaultGrpcServer, gid, func(tcc *dtmgrpc.TccGrpc) error {
		r := &emptypb.Empty{}
		err := tcc.CallBranch(req, busi.BusiGrpc+"/busi.Busi/TransOut", busi.BusiGrpc+"/busi.Busi/TransOutConfirm", busi.BusiGrpc+"/busi.Busi/TransOutRevert", r)
		assert.Nil(t, err)
		return tcc.CallBranch(req, busi.BusiGrpc+"/busi.Busi/TransIn", busi.BusiGrpc+"/busi.Busi/TransInConfirm", busi.BusiGrpc+"/busi.Busi/TransInRevert", r)
	})
	assert.Nil(t, err)
	waitTransProcessed(gid)
	assert.Equal(t, StatusSucceed, getTransStatus(gid))
	assert.Equal(t, []string{StatusPrepared, StatusSucceed, StatusPrepared, StatusSucceed}, getBranchesStatus(gid))
}

// --- Normal Workflow path via HTTP ---

func TestRegisterBranchWorkflowNormal(t *testing.T) {
	workflow.SetProtocolForTest(dtmimp.ProtocolHTTP)
	req := busi.GenReqHTTP(30, false, false)
	gid := dtmimp.GetFuncName()

	workflow.Register(gid, func(wf *workflow.Workflow, data []byte) error {
		var req busi.ReqHTTP
		dtmimp.MustUnmarshal(data, &req)
		_, err := wf.NewBranch().NewRequest().SetBody(req).Post(Busi + "/TransOut")
		if err != nil {
			return err
		}
		_, err = wf.NewBranch().NewRequest().SetBody(req).Post(Busi + "/TransIn")
		return err
	})

	err := workflow.Execute(gid, gid, dtmimp.MustMarshal(req))
	assert.Nil(t, err)
	assert.Equal(t, StatusSucceed, getTransStatus(gid))
}

// --- Old SDK compatible routes ---

func TestRegisterBranchOldSdkRoute(t *testing.T) {
	// registerTccBranch should behave identically to registerBranch
	resp, err := dtmcli.GetRestyClient().R().SetBody(map[string]string{
		"gid":        "",
		"branch_id":  "01",
		"trans_type": "tcc",
	}).Post(dtmutil.DefaultHTTPServer + "/registerTccBranch")
	assert.Nil(t, err)
	assert.Equal(t, 409, resp.StatusCode())
	assert.Contains(t, resp.String(), "gid must not be empty")

	// registerXaBranch should behave identically to registerBranch
	resp, err = dtmcli.GetRestyClient().R().SetBody(map[string]string{
		"gid":        "",
		"branch_id":  "01",
		"trans_type": "xa",
	}).Post(dtmutil.DefaultHTTPServer + "/registerXaBranch")
	assert.Nil(t, err)
	assert.Equal(t, 409, resp.StatusCode())
	assert.Contains(t, resp.String(), "gid must not be empty")

	// registerTccBranch with valid fields but non-existent gid should reach svcRegisterBranch
	resp, err = dtmcli.GetRestyClient().R().SetBody(map[string]string{
		"gid":        "non-existent-gid",
		"branch_id":  "01",
		"trans_type": "tcc",
		"cancel":     "http://localhost/cancel",
		"confirm":    "http://localhost/confirm",
	}).Post(dtmutil.DefaultHTTPServer + "/registerTccBranch")
	assert.Nil(t, err)
	assert.Contains(t, resp.String(), "no trans with gid")
}
