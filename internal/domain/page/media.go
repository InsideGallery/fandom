package page

import (
	"errors"
	"fmt"
)

const MaxMediaSize = 10 << 20

var (
	AllowedMediaContentTypes = map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
	}

	AllowedMediaExtensions = map[string]string{
		".jpeg": "image/jpeg",
		".jpg":  "image/jpeg",
		".png":  "image/png",
		".webp": "image/webp",
	}

	ErrMediaFileTooLarge   = fmt.Errorf("media file exceeds %d MB limit", MaxMediaSize>>20)
	ErrMediaTypeNotAllowed = errors.New("media type must be image/jpeg, image/png, or image/webp")
)
