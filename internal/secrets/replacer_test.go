package secrets_test

import (
	"ard/internal/secrets"
	"fmt"
	"strings"
	"testing"
)

func TestReplacer_UpdateSecrets_ReplacesSecretValues(t *testing.T) {
	replacer := secrets.NewReplacer()

	secretsMap := map[string]string{
		"api_key":  "sk-live-000111222333",
		"password": "hunter2-password",
		"token":    "ghp_token_445566",
	}

	if err := replacer.UpdateSecrets(secretsMap); err != nil {
		t.Fatalf("update secrets error = %v", err)
	}

	apiKey, ok := secretsMap["api_key"]
	if !ok {
		t.Fatal("fixture missing api_key")
	}
	password, ok := secretsMap["password"]
	if !ok {
		t.Fatal("fixture missing password")
	}
	token, ok := secretsMap["token"]
	if !ok {
		t.Fatal("fixture missing token")
	}

	text := fmt.Sprintf("connect: api_key=%s password=%s token=%s", apiKey, password, token)

	replaced := replacer.Replace(text)

	for name, secret := range secretsMap {
		if strings.Contains(replaced, secret) {
			t.Errorf("secret %q leaked into replaced text: %q", name, replaced)
		}
	}
}
