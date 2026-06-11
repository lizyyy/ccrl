package models

import "time"

// ImportStatus describes whether the current user can trigger a WakaTime data import right now.
type ImportStatus struct {
	CanImport          bool      `json:"can_import"`
	ReasonCode         string    `json:"reason_code"`                    // "ok", "imports_disabled", "not_connected", "backoff", "max_rate"
	Reason             string    `json:"reason"`                         // human-readable explanation
	LastImport         time.Time `json:"last_import,omitempty"`          // last import attempt (any outcome)
	LastSuccessImport  time.Time `json:"last_successful_import,omitempty"` // last successful import
	NextPossibleImport time.Time `json:"next_possible_import,omitempty"` // when the next import will be allowed
	WaitSeconds        int64     `json:"wait_seconds"`                   // seconds until next import is allowed; 0 when CanImport=true
}
