package middleware

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

func DecodeAgentID(authHeader string) (string, error) {
	if authHeader == "" {
		return "", fmt.Errorf("missing authorization header")
	}

	if !strings.HasPrefix(authHeader, "Bearer ") {
		return "", fmt.Errorf("invalid authorization header format")
	}

	tokenValue := strings.TrimPrefix(authHeader, "Bearer ")
	if tokenValue == "" {
		return "", fmt.Errorf("empty bearer token")
	}

	decoded, err := base64.StdEncoding.DecodeString(tokenValue)
	if err != nil {
		return "", fmt.Errorf("invalid base64 token")
	}

	var claims struct {
		AgentID string `json:"agent_id"`
	}
	if err := json.Unmarshal(decoded, &claims); err != nil {
		return "", fmt.Errorf("invalid token payload")
	}

	if claims.AgentID == "" {
		return "", fmt.Errorf("missing agent_id in token")
	}

	return claims.AgentID, nil
}
