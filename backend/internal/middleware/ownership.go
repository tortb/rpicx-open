package middleware

import (
	"errors"

	"github.com/google/uuid"
)

// ErrForbidden 资源不属于当前用户。
var ErrForbidden = errors.New("forbidden")

// EnsureOwner 校验资源所有者与当前用户一致（IDOR 防护）。
func EnsureOwner(userID, ownerID uuid.UUID) error {
	if userID == uuid.Nil || ownerID == uuid.Nil || userID != ownerID {
		return ErrForbidden
	}
	return nil
}
