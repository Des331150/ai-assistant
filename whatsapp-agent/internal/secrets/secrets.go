package secrets

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"

	"filippo.io/age"
)

func DecryptKeyFile(r io.Reader, passphrase string) (age.Identity, error) {
	scryptID, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, fmt.Errorf("create scrypt identity: %w", err)
	}

	decrypted, err := age.Decrypt(r, scryptID)
	if err != nil {
		return nil, fmt.Errorf("decrypt key file: %w", err)
	}
	if closer, ok := decrypted.(io.Closer); ok {
		defer closer.Close()
	}

	keyBytes, err := io.ReadAll(decrypted)
	if err != nil {
		return nil, fmt.Errorf("read decrypted key: %w", err)
	}

	identity, err := age.ParseX25519Identity(strings.TrimSpace(string(keyBytes)))
	if err != nil {
		return nil, fmt.Errorf("parse key identity: %w", err)
	}

	return identity, nil
}

func DecryptEnvFile(r io.Reader, identity age.Identity) ([]byte, error) {
	decrypted, err := age.Decrypt(r, identity)
	if err != nil {
		return nil, fmt.Errorf("decrypt env file: %w", err)
	}
	if closer, ok := decrypted.(io.Closer); ok {
		defer closer.Close()
	}

	plaintext, err := io.ReadAll(decrypted)
	if err != nil {
		return nil, fmt.Errorf("read decrypted: %w", err)
	}

	return plaintext, nil
}

func loadEnv(content string) {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if key == "" {
			continue
		}
		os.Setenv(key, val)
	}
}

func LoadEncryptedEnv(envFilename, keyFilename string) error {
	keyData, err := os.ReadFile(keyFilename)
	if err != nil {
		return fmt.Errorf("read key file %s: %w", keyFilename, err)
	}

	envData, err := os.ReadFile(envFilename)
	if err != nil {
		return fmt.Errorf("read env file %s: %w", envFilename, err)
	}

	passphrase, err := promptPassphrase()
	if err != nil {
		return fmt.Errorf("passphrase prompt: %w", err)
	}

	identity, err := DecryptKeyFile(bytes.NewReader(keyData), passphrase)
	if err != nil {
		return fmt.Errorf("decrypt identity: %w", err)
	}

	plaintext, err := DecryptEnvFile(bytes.NewReader(envData), identity)
	if err != nil {
		return fmt.Errorf("decrypt env: %w", err)
	}

	loadEnv(string(plaintext))
	return nil
}

func promptPassphrase() (string, error) {
	if p := os.Getenv("AGE_PASSPHRASE"); p != "" {
		return p, nil
	}

	fmt.Fprint(os.Stderr, "Enter age passphrase: ")
	var passphrase string
	_, err := fmt.Scanln(&passphrase)
	if err != nil {
		return "", fmt.Errorf("read passphrase: %w", err)
	}
	return strings.TrimSpace(passphrase), nil
}
