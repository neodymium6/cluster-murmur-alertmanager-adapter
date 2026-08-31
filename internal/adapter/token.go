package adapter

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"
)

const maxTokenBytes = 4096

func ReadToken(path string) ([]byte, error) {
	token, err := readBoundedFile(path, maxTokenBytes)
	if err != nil || len(token) < 32 || len(token) > maxTokenBytes ||
		strings.TrimSpace(string(token)) != string(token) || strings.ContainsAny(string(token), "\r\n\x00") {
		return nil, errors.New("invalid token file")
	}
	return token, nil
}

type tokenAuthenticator struct {
	digest [sha256.Size]byte
}

func newTokenAuthenticator(token []byte) (tokenAuthenticator, error) {
	if len(token) < 32 || len(token) > maxTokenBytes {
		return tokenAuthenticator{}, errors.New("invalid token")
	}
	return tokenAuthenticator{digest: sha256.Sum256(token)}, nil
}

func (authenticator tokenAuthenticator) matches(token string) bool {
	digest := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(authenticator.digest[:], digest[:]) == 1
}
