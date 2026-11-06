package testdata

import (
	"errors"
)

type AuthType string

const (
	AuthTypeStreamingSigned          AuthType = "StreamingSigned"
	AuthTypeStreamingUnsignedTrailer AuthType = "StreamingUnsignedTrailer"
	AuthTypeAnonymous                AuthType = "Anonymous"
)

// ValidateUploadRequest mimics the MinIO object extraction handler vulnerable to CVE-2026-40344.
//
// Root Cause:
// In PutObjectExtractHandler, a switch was added to support streaming unsigned trailers.
// However, the branch for AuthTypeStreamingUnsignedTrailer performed no validation and fell
// through silently into normal archive extraction without checking cryptographic signatures.
//
// Blindspot identifies this as a Potential Silent Fallthrough: one branch computes/validates,
// while the alternate branch falls through silently without verification.
func ValidateUploadRequest(auth AuthType, size int64) (bool, error) {
	if size <= 0 {
		return false, errors.New("size must be positive")
	}

	isValid := false

	// BLINDSPOT (CVE-2026-40344):
	// AuthTypeStreamingSigned sets isValid = true after validation.
	// But AuthTypeStreamingUnsignedTrailer falls through into normal execution without explicit validation!
	if auth == AuthTypeStreamingSigned {
		isValid = true
	} else if auth == AuthTypeStreamingUnsignedTrailer {
		// Vulnerable fallthrough: falls through without setting isValid or returning error!
	}

	return isValid, nil
}
