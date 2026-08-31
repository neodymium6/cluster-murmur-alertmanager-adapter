package adapter

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

const (
	maxJSONDepth  = 12
	maxJSONTokens = 20_000
)

func decodeExactJSON(data []byte, target any) error {
	if err := validateJSONTokens(data); err != nil {
		return err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return errors.New("invalid JSON document")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON data")
	}
	return nil
}

func validateJSONTokens(data []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	count := 0
	if err := consumeJSONValue(decoder, 0, &count); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing JSON token")
	}
	return nil
}

func consumeJSONValue(decoder *json.Decoder, depth int, count *int) error {
	if depth > maxJSONDepth || *count >= maxJSONTokens {
		return errors.New("JSON bounds exceeded")
	}
	token, err := decoder.Token()
	if err != nil {
		return errors.New("invalid JSON token")
	}
	*count++

	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}

	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return errors.New("invalid JSON object key")
			}
			*count++
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("invalid JSON object key")
			}
			if _, exists := seen[key]; exists {
				return errors.New("duplicate JSON object key")
			}
			seen[key] = struct{}{}
			if err := consumeJSONValue(decoder, depth+1, count); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') {
			return errors.New("invalid JSON object")
		}
		*count++
		return nil
	case '[':
		for decoder.More() {
			if err := consumeJSONValue(decoder, depth+1, count); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim(']') {
			return errors.New("invalid JSON array")
		}
		*count++
		return nil
	default:
		return errors.New("unexpected JSON delimiter")
	}
}
