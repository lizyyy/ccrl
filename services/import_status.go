package services

import (
	"fmt"
	"time"

	"github.com/muety/wakapi/config"
	"github.com/muety/wakapi/models"
)

type ImportStatusService struct {
	config       *config.Config
	keyValueSrvc IKeyValueService
}

func NewImportStatusService(keyValueService IKeyValueService) *ImportStatusService {
	return &ImportStatusService{
		config:       config.Get(),
		keyValueSrvc: keyValueService,
	}
}

// GetImportStatus returns whether the given user can trigger a WakaTime data import right now,
// based on the global import toggle, the user's WakaTime credentials, and the per-user
// backoff / max-rate windows stored in the key-value store.
// It intentionally does NOT expose the user's WakaTime API key.
func (srv *ImportStatusService) GetImportStatus(user *models.User) (*models.ImportStatus, error) {
	status := &models.ImportStatus{}

	// 1. Global toggle
	if !srv.config.App.ImportEnabled {
		status.ReasonCode = "imports_disabled"
		status.Reason = "imports are disabled on this server"
		return status, nil
	}

	// 2. User has WakaTime credentials
	if user.WakatimeApiKey == "" {
		status.ReasonCode = "not_connected"
		status.Reason = "not connected to WakaTime"
		return status, nil
	}

	// Build KV keys (same format as in routes/settings.go actionImportWakatime)
	kvKeyLastImport := fmt.Sprintf("%s_%s", config.KeyLastImport, user.ID)
	kvKeyLastImportSuccess := fmt.Sprintf("%s_%s", config.KeyLastImportSuccess, user.ID)

	// Parse stored timestamps (empty string → zero time → checks will pass)
	lastImport, _ := time.Parse(time.RFC822, srv.keyValueSrvc.MustGetString(kvKeyLastImport).Value)
	lastImportSuccess, _ := time.Parse(time.RFC822, srv.keyValueSrvc.MustGetString(kvKeyLastImportSuccess).Value)

	status.LastImport = lastImport
	status.LastSuccessImport = lastImportSuccess

	now := time.Now()

	// In dev mode, backoff and max-rate checks are skipped (matching routes/settings.go behavior).
	if !config.IsDev(srv.config.Env) {
		// 3. Backoff check – minimum interval between import *attempts*
		backoffDuration := time.Duration(srv.config.App.ImportBackoffMin) * time.Minute
		if elapsed := now.Sub(lastImport); elapsed < backoffDuration {
			nextPossible := lastImport.Add(backoffDuration)
			waitSeconds := int64(nextPossible.Sub(now).Seconds())
			if waitSeconds < 0 {
				waitSeconds = 0
			}

			status.ReasonCode = "backoff"
			status.Reason = fmt.Sprintf("you are only allowed to request an import every %d minutes", srv.config.App.ImportBackoffMin)
			status.NextPossibleImport = nextPossible
			status.WaitSeconds = waitSeconds
			return status, nil
		}

		// 4. Max-rate check – minimum interval between *successful* imports
		maxRateDuration := time.Duration(srv.config.App.ImportMaxRate) * time.Hour
		if elapsed := now.Sub(lastImportSuccess); elapsed < maxRateDuration {
			nextPossible := lastImportSuccess.Add(maxRateDuration)
			waitSeconds := int64(nextPossible.Sub(now).Seconds())
			if waitSeconds < 0 {
				waitSeconds = 0
			}

			status.ReasonCode = "max_rate"
			status.Reason = fmt.Sprintf("last import ran less than %d hours ago, please wait", srv.config.App.ImportMaxRate)
			status.NextPossibleImport = nextPossible
			status.WaitSeconds = waitSeconds
			return status, nil
		}
	}

	// 5. All good
	status.CanImport = true
	status.ReasonCode = "ok"
	status.Reason = "import is allowed"
	return status, nil
}
