package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	conf "github.com/muety/wakapi/config"
	"github.com/muety/wakapi/helpers"
	"github.com/muety/wakapi/middlewares"
	routeutils "github.com/muety/wakapi/routes/utils"
	"github.com/muety/wakapi/services"
)

type ImportStatusApiHandler struct {
	config             *conf.Config
	userSrvc           services.IUserService
	importStatusSrvc   services.IImportStatusService
}

func NewImportStatusApiHandler(userService services.IUserService, importStatusService services.IImportStatusService) *ImportStatusApiHandler {
	return &ImportStatusApiHandler{
		config:           conf.Get(),
		userSrvc:         userService,
		importStatusSrvc: importStatusService,
	}
}

func (h *ImportStatusApiHandler) RegisterRoutes(router chi.Router) {
	r := chi.NewRouter()
	r.Use(middlewares.NewAuthenticateMiddleware(h.userSrvc).Handler)
	r.Get("/status", h.Get)
	router.Mount("/import", r)
}

// @Summary Get WakaTime import status for the current user
// @ID get-import-status
// @Tags import
// @Produce json
// @Success 200 {object} models.ImportStatus
// @Failure 401 {string} string
// @Security ApiKeyAuth
// @Router /import/status [get]
func (h *ImportStatusApiHandler) Get(w http.ResponseWriter, r *http.Request) {
	user := middlewares.GetPrincipal(r)
	if user == nil {
		routeutils.RespondJSONError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	status, err := h.importStatusSrvc.GetImportStatus(user)
	if err != nil {
		conf.Log().Request(r).Error("failed to get import status", "error", err)
		routeutils.RespondJSONError(w, http.StatusInternalServerError, "failed to determine import status")
		return
	}

	helpers.RespondJSON(w, r, http.StatusOK, status)
}
