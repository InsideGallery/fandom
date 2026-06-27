package page

import "errors"

var (
	ErrInvalidInput          = errors.New("invalid page input")
	ErrPageAlreadyExists     = errors.New("page already exists")
	ErrPageNotFound          = errors.New("page not found")
	ErrRevisionNotFound      = errors.New("page revision not found")
	ErrRevisionConflict      = errors.New("page revision conflict")
	ErrRevisionAlreadyExists = errors.New("page revision already exists")
)
