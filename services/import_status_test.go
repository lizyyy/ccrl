package services

import (
	"testing"
	"time"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/mocks"
	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

type ImportStatusServiceTestSuite struct {
	suite.Suite
	kvMock *mocks.KeyValueServiceMock
	sut    *ImportStatusService
	cfg    *config.Config
}

func TestImportStatusServiceTestSuite(t *testing.T) {
	suite.Run(t, new(ImportStatusServiceTestSuite))
}

func (s *ImportStatusServiceTestSuite) SetupTest() {
	s.kvMock = new(mocks.KeyValueServiceMock)
	s.cfg = config.Empty()
	s.cfg.Env = "production"
	s.cfg.App.ImportEnabled = true
	s.cfg.App.ImportBackoffMin = 5
	s.cfg.App.ImportMaxRate = 24
	config.Set(s.cfg)

	s.sut = NewImportStatusService(s.kvMock)
}

func (s *ImportStatusServiceTestSuite) TestImportsDisabled() {
	s.cfg.App.ImportEnabled = false

	user := &models.User{ID: "u1", WakatimeApiKey: "secret"}
	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	assert.False(s.T(), status.CanImport)
	assert.Equal(s.T(), "imports_disabled", status.ReasonCode)
	assert.NotEmpty(s.T(), status.Reason)
	assert.Zero(s.T(), status.WaitSeconds)
}

func (s *ImportStatusServiceTestSuite) TestNotConnected() {
	user := &models.User{ID: "u1", WakatimeApiKey: ""}
	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	assert.False(s.T(), status.CanImport)
	assert.Equal(s.T(), "not_connected", status.ReasonCode)
}

func (s *ImportStatusServiceTestSuite) TestBackoffActive() {
	user := &models.User{ID: "u1", WakatimeApiKey: "secret"}

	// Last import attempt was 2 minutes ago (backoff is 5 min)
	lastImportTime := time.Now().Add(-2 * time.Minute)
	s.kvMock.On("MustGetString", "last_import_u1").Return(&models.KeyStringValue{
		Key:   "last_import_u1",
		Value: lastImportTime.Format(time.RFC822),
	})
	s.kvMock.On("MustGetString", "last_successful_import_u1").Return(&models.KeyStringValue{
		Key:   "last_successful_import_u1",
		Value: "",
	})

	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	assert.False(s.T(), status.CanImport)
	assert.Equal(s.T(), "backoff", status.ReasonCode)
	assert.True(s.T(), status.WaitSeconds > 0)
	assert.True(s.T(), status.WaitSeconds <= 180) // ~3 minutes remaining
	assert.False(s.T(), status.NextPossibleImport.IsZero())
}

func (s *ImportStatusServiceTestSuite) TestMaxRateActive() {
	user := &models.User{ID: "u1", WakatimeApiKey: "secret"}

	// Last import attempt was long ago (backoff passed), but last successful import was 2 hours ago (max_rate is 24h)
	lastImportTime := time.Now().Add(-10 * time.Minute)
	lastSuccessTime := time.Now().Add(-2 * time.Hour)

	s.kvMock.On("MustGetString", "last_import_u1").Return(&models.KeyStringValue{
		Key:   "last_import_u1",
		Value: lastImportTime.Format(time.RFC822),
	})
	s.kvMock.On("MustGetString", "last_successful_import_u1").Return(&models.KeyStringValue{
		Key:   "last_successful_import_u1",
		Value: lastSuccessTime.Format(time.RFC822),
	})

	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	assert.False(s.T(), status.CanImport)
	assert.Equal(s.T(), "max_rate", status.ReasonCode)
	assert.True(s.T(), status.WaitSeconds > 0)
	assert.True(s.T(), status.WaitSeconds <= 22*3600) // ~22 hours remaining
	assert.False(s.T(), status.NextPossibleImport.IsZero())
}

func (s *ImportStatusServiceTestSuite) TestCanImport_AllClear() {
	user := &models.User{ID: "u1", WakatimeApiKey: "secret"}

	// Both timestamps are long ago – all rate limits have passed
	longAgo := time.Now().Add(-48 * time.Hour)

	s.kvMock.On("MustGetString", "last_import_u1").Return(&models.KeyStringValue{
		Key:   "last_import_u1",
		Value: longAgo.Format(time.RFC822),
	})
	s.kvMock.On("MustGetString", "last_successful_import_u1").Return(&models.KeyStringValue{
		Key:   "last_successful_import_u1",
		Value: longAgo.Format(time.RFC822),
	})

	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	assert.True(s.T(), status.CanImport)
	assert.Equal(s.T(), "ok", status.ReasonCode)
	assert.Zero(s.T(), status.WaitSeconds)
	assert.True(s.T(), status.NextPossibleImport.IsZero())
}

func (s *ImportStatusServiceTestSuite) TestCanImport_NeverImportedBefore() {
	user := &models.User{ID: "u1", WakatimeApiKey: "secret"}

	// No previous imports – KV returns empty strings
	s.kvMock.On("MustGetString", "last_import_u1").Return(&models.KeyStringValue{
		Key:   "last_import_u1",
		Value: "",
	})
	s.kvMock.On("MustGetString", "last_successful_import_u1").Return(&models.KeyStringValue{
		Key:   "last_successful_import_u1",
		Value: "",
	})

	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	assert.True(s.T(), status.CanImport)
	assert.Equal(s.T(), "ok", status.ReasonCode)
}

func (s *ImportStatusServiceTestSuite) TestDevMode_SkipsRateChecks() {
	s.cfg.Env = "dev"

	user := &models.User{ID: "u1", WakatimeApiKey: "secret"}

	// Last import was just now – would be blocked in production
	justNow := time.Now()
	s.kvMock.On("MustGetString", "last_import_u1").Return(&models.KeyStringValue{
		Key:   "last_import_u1",
		Value: justNow.Format(time.RFC822),
	})
	s.kvMock.On("MustGetString", "last_successful_import_u1").Return(&models.KeyStringValue{
		Key:   "last_successful_import_u1",
		Value: justNow.Format(time.RFC822),
	})

	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	assert.True(s.T(), status.CanImport)
	assert.Equal(s.T(), "ok", status.ReasonCode)
}

func (s *ImportStatusServiceTestSuite) TestDoesNotExposeApiKey() {
	user := &models.User{ID: "u1", WakatimeApiKey: "super-secret-key-12345"}

	s.kvMock.On("MustGetString", "last_import_u1").Return(&models.KeyStringValue{Key: "last_import_u1", Value: ""})
	s.kvMock.On("MustGetString", "last_successful_import_u1").Return(&models.KeyStringValue{Key: "last_successful_import_u1", Value: ""})

	status, err := s.sut.GetImportStatus(user)

	s.NoError(err)
	// The ImportStatus struct has no field for API keys, so we just verify the struct content doesn't accidentally contain it
	assert.NotContains(s.T(), status.Reason, "super-secret-key-12345")
}
