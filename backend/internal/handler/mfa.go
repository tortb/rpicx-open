package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/rpicx-open/backend/internal/auth"
	"github.com/rpicx-open/backend/internal/middleware"
)

type MFAHandler struct{ service *auth.MFAService }

func NewMFAHandler(service *auth.MFAService) *MFAHandler { return &MFAHandler{service: service} }

func (h *MFAHandler) Setup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	setup, err := h.service.BeginSetup(userID, "")
	if err != nil {
		writeMFAError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, setup)
}
func (h *MFAHandler) Enable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	if err := h.service.Enable(userID, strings.TrimSpace(input.Code)); err != nil {
		writeMFAError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *MFAHandler) Disable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	if err := h.service.Disable(userID, strings.TrimSpace(input.Code)); err != nil {
		writeMFAError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *MFAHandler) Recovery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	if err := h.service.VerifyRecovery(userID, strings.TrimSpace(input.Code)); err != nil {
		writeMFAError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *MFAHandler) Status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	factor, err := h.service.GetFactor(userID)
	enabled := err == nil && factor != nil && factor.Enabled
	writeJSON(w, http.StatusOK, map[string]interface{}{"enabled": enabled})
}

// RegenerateRecoveryCodes 在已绑定 MFA 的前提下，使用当前 TOTP 验证码重新生成一组恢复码。
// 该操作会使旧恢复码全部失效，属于敏感操作，需要二次确认（提供当前验证码）。
func (h *MFAHandler) RegenerateRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	userID, ok := middleware.UserID(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(w, r, &input); err != nil {
		return
	}
	codes, err := h.service.RegenerateRecoveryCodes(userID, strings.TrimSpace(input.Code))
	if err != nil {
		writeMFAError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"recovery_codes": codes})
}

func writeMFAError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, auth.ErrMFANotEnabled) {
		status = http.StatusNotFound
	}
	writeError(w, status, err.Error())
}
