package testdata

import "errors"

type AuthToken struct {
	UserID      string
	Role        string
	ExpiresAt   int64
	Permissions []string
}

type AuthResult struct {
	Allowed bool
	UserID  string
	Reason  string
}

func parseToken(raw string) (*AuthToken, error)   { return nil, nil }
func checkRevocation(userID string) (bool, error) { return false, nil }

func AuthorizeRequest(rawToken string, requiredPerm string, now int64) (*AuthResult, error) {
	if rawToken == "" {
		return &AuthResult{Allowed: false, Reason: "missing token"}, nil
	}

	token, err := parseToken(rawToken)
	if err != nil {
		return nil, errors.New("invalid token")
	}

	if token.ExpiresAt < now {
		return &AuthResult{Allowed: false, Reason: "token expired"}, nil
	}

	revoked, err := checkRevocation(token.UserID)
	if err != nil {
		return nil, errors.New("revocation check failed")
	}
	if revoked {
		return &AuthResult{Allowed: false, UserID: token.UserID, Reason: "token revoked"}, nil
	}

	if token.Role == "admin" {
		return &AuthResult{Allowed: true, UserID: token.UserID, Reason: "admin access"}, nil
	}

	if token.Role == "service" {
		for _, perm := range token.Permissions {
			if perm == requiredPerm {
				return &AuthResult{Allowed: true, UserID: token.UserID, Reason: "permission granted"}, nil
			}
		}
		return &AuthResult{Allowed: false, UserID: token.UserID, Reason: "insufficient permissions"}, nil
	}

	return &AuthResult{Allowed: false, UserID: token.UserID, Reason: "unknown role"}, nil
}
