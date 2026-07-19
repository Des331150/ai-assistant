package secrets

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
)

func encryptWithPublicKey(t *testing.T, content string, recipients ...age.Recipient) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, recipients...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, content); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encryptWithPassphrase(t *testing.T, content, passphrase string) []byte {
	t.Helper()
	r, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, content); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func generateIdentity(t *testing.T) *age.X25519Identity {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDecryptKeyFileSuccess(t *testing.T) {
	id := generateIdentity(t)
	passphrase := "test-passphrase"
	keyContent := id.String()

	encrypted := encryptWithPassphrase(t, keyContent, passphrase)

	identity, err := DecryptKeyFile(bytes.NewReader(encrypted), passphrase)
	if err != nil {
		t.Fatal(err)
	}

	if identity == nil {
		t.Fatal("expected non-nil identity")
	}
}

func TestDecryptKeyFileWrongPassphrase(t *testing.T) {
	id := generateIdentity(t)
	encrypted := encryptWithPassphrase(t, id.String(), "correct-passphrase")

	_, err := DecryptKeyFile(bytes.NewReader(encrypted), "wrong-passphrase")
	if err == nil {
		t.Fatal("expected error for wrong passphrase, got nil")
	}
}

func TestDecryptEnvFileSuccess(t *testing.T) {
	id := generateIdentity(t)
	envContent := "DATABASE_URL=postgres://localhost:5432/test\nOPENROUTER_API_KEY=sk-test-key\n"

	encrypted := encryptWithPublicKey(t, envContent, id.Recipient())

	plaintext, err := DecryptEnvFile(bytes.NewReader(encrypted), id)
	if err != nil {
		t.Fatal(err)
	}

	if string(plaintext) != envContent {
		t.Errorf("decrypted content mismatch:\ngot:  %q\nwant: %q", string(plaintext), envContent)
	}
}

func TestDecryptEnvFileWrongIdentity(t *testing.T) {
	id1 := generateIdentity(t)
	id2 := generateIdentity(t)
	envContent := "KEY=value\n"

	encrypted := encryptWithPublicKey(t, envContent, id1.Recipient())

	_, err := DecryptEnvFile(bytes.NewReader(encrypted), id2)
	if err == nil {
		t.Fatal("expected error for wrong identity, got nil")
	}
}

func TestFullRoundTrip(t *testing.T) {
	passphrase := "integration-pass"
	id := generateIdentity(t)
	envContent := "MY_SECRET=super-secret-value\n"

	keyEncrypted := encryptWithPassphrase(t, id.String(), passphrase)
	envEncrypted := encryptWithPublicKey(t, envContent, id.Recipient())

	identity, err := DecryptKeyFile(bytes.NewReader(keyEncrypted), passphrase)
	if err != nil {
		t.Fatal(err)
	}

	plaintext, err := DecryptEnvFile(bytes.NewReader(envEncrypted), identity)
	if err != nil {
		t.Fatal(err)
	}

	if string(plaintext) != envContent {
		t.Errorf("decrypted content mismatch:\ngot:  %q\nwant: %q", string(plaintext), envContent)
	}
}

func TestLoadEnvSetsEnvVars(t *testing.T) {
	envContent := "DATABASE_URL=postgres://localhost:5432/test\nOPENROUTER_API_KEY=sk-test-key\n"

	os.Clearenv()
	loadEnv(envContent)

	if got := os.Getenv("DATABASE_URL"); got != "postgres://localhost:5432/test" {
		t.Errorf("DATABASE_URL = %q, want %q", got, "postgres://localhost:5432/test")
	}
	if got := os.Getenv("OPENROUTER_API_KEY"); got != "sk-test-key" {
		t.Errorf("OPENROUTER_API_KEY = %q, want %q", got, "sk-test-key")
	}
}

func TestLoadEnvPreservesExisting(t *testing.T) {
	os.Clearenv()
	os.Setenv("EXISTING", "stays")
	envContent := "NEW_KEY=new_value\n"

	loadEnv(envContent)

	if got := os.Getenv("EXISTING"); got != "stays" {
		t.Errorf("EXISTING = %q, want %q", got, "stays")
	}
	if got := os.Getenv("NEW_KEY"); got != "new_value" {
		t.Errorf("NEW_KEY = %q, want %q", got, "new_value")
	}
}

func TestDecryptEnvFileEmptyContent(t *testing.T) {
	id := generateIdentity(t)
	encrypted := encryptWithPublicKey(t, "", id.Recipient())

	plaintext, err := DecryptEnvFile(bytes.NewReader(encrypted), id)
	if err != nil {
		t.Fatal(err)
	}

	if len(plaintext) != 0 {
		t.Errorf("expected empty content, got %q", string(plaintext))
	}
}

func TestLoadEncryptedEnvFileNotFound(t *testing.T) {
	tmpDir, err := os.MkdirTemp(`C:\Users\Lenovo\AppData\Local\Temp`, "secrets-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	err = LoadEncryptedEnv(
		filepath.Join(tmpDir, "nonexistent.env.age"),
		filepath.Join(tmpDir, "nonexistent.key.age"),
	)
	if err == nil {
		t.Fatal("expected error for nonexistent files, got nil")
	}
}

func TestLoadEncryptedEnvValidFiles(t *testing.T) {
	passphrase := "integration-pass"
	id := generateIdentity(t)
	envContent := "MY_SECRET=super-secret-value\n"

	keyEncrypted := encryptWithPassphrase(t, id.String(), passphrase)
	envEncrypted := encryptWithPublicKey(t, envContent, id.Recipient())

	tmpDir, err := os.MkdirTemp(`C:\Users\Lenovo\AppData\Local\Temp`, "secrets-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	keyFile := filepath.Join(tmpDir, "key.age")
	envFile := filepath.Join(tmpDir, ".env.age")

	if err := os.WriteFile(keyFile, keyEncrypted, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envFile, envEncrypted, 0644); err != nil {
		t.Fatal(err)
	}

	os.Clearenv()
	os.Setenv("AGE_PASSPHRASE", passphrase)

	err = LoadEncryptedEnv(envFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}

	if got := os.Getenv("MY_SECRET"); got != "super-secret-value" {
		t.Errorf("MY_SECRET = %q, want %q", got, "super-secret-value")
	}
}

func TestLoadEnvSkipsCommentsAndEmptyLines(t *testing.T) {
	envContent := "\n# comment\nKEY=value\n\nANOTHER=val2\n"

	os.Clearenv()
	loadEnv(envContent)

	if got := os.Getenv("KEY"); got != "value" {
		t.Errorf("KEY = %q, want %q", got, "value")
	}
	if got := os.Getenv("ANOTHER"); got != "val2" {
		t.Errorf("ANOTHER = %q, want %q", got, "val2")
	}
}

func TestLoadEnvIgnoresLinesWithoutEquals(t *testing.T) {
	envContent := "KEY=value\nINVALID_LINE\nANOTHER=val2\n"

	os.Clearenv()
	loadEnv(envContent)

	if got := os.Getenv("KEY"); got != "value" {
		t.Errorf("KEY = %q, want %q", got, "value")
	}
	if got := os.Getenv("INVALID_LINE"); got != "" {
		t.Errorf("INVALID_LINE should be empty, got %q", got)
	}
	if got := os.Getenv("ANOTHER"); got != "val2" {
		t.Errorf("ANOTHER = %q, want %q", got, "val2")
	}
}

// Verify that encryptWithPublicKey and encryptWithPassphrase produce
// encrypted output (gibberish, not plaintext).
func TestEncryptedOutputIsGibberish(t *testing.T) {
	id := generateIdentity(t)
	content := "openai_key=sk-abc123\n"

	envEncrypted := encryptWithPublicKey(t, content, id.Recipient())
	envStr := string(envEncrypted)

	if strings.Contains(envStr, "openai_key") {
		t.Error("encrypted output contains plaintext 'openai_key'")
	}
	if strings.Contains(envStr, "sk-abc123") {
		t.Error("encrypted output contains plaintext 'sk-abc123'")
	}
	if len(envStr) < 10 {
		t.Error("encrypted output too short to be genuine encryption")
	}

	passphrase := "test-pass"
	keyContent := id.String()
	keyEncrypted := encryptWithPassphrase(t, keyContent, passphrase)
	keyStr := string(keyEncrypted)

	if strings.Contains(keyStr, "AGE-SECRET-KEY-") {
		t.Error("encrypted key output contains plaintext secret key")
	}
	if len(keyStr) < 10 {
		t.Error("encrypted key output too short to be genuine encryption")
	}
}
