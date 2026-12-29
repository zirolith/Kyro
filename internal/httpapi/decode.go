package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/zirolith/Kyro/internal/execution"
)

// maxEncodedBodyBytes leaves room for JSON escaping while decoded fields are
// independently limited by execution.MaxSourceBytes and MaxStdinBytes.
const maxEncodedBodyBytes = 2 << 20

func requireJSONContentType(r *http.Request) bool {
	values := r.Header.Values("Content-Type")
	if len(values) != 1 {
		return false
	}
	mediaType, params, err := mime.ParseMediaType(values[0])
	if err != nil || mediaType != "application/json" {
		return false
	}
	for key, value := range params {
		if key != "charset" || !strings.EqualFold(value, "utf-8") {
			return false
		}
	}
	return true
}

func requireEmptyBody(w http.ResponseWriter, r *http.Request) *httpError {
	r.Body = http.MaxBytesReader(w, r.Body, 0)
	var one [1]byte
	n, err := r.Body.Read(one[:])
	if n > 0 {
		return &httpError{
			status:  http.StatusBadRequest,
			code:    "invalid_request",
			message: "The request body must be empty.",
		}
	}
	if err != nil && !errors.Is(err, io.EOF) {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return payloadTooLarge()
		}
		return invalidRequest("", "")
	}
	return nil
}

func payloadTooLarge() *httpError {
	return &httpError{
		status:  http.StatusRequestEntityTooLarge,
		code:    "payload_too_large",
		message: "The request body exceeds the allowed size.",
	}
}

func readSubmitRequest(w http.ResponseWriter, r *http.Request) (execution.SubmitRequest, *httpError) {
	if !requireJSONContentType(r) {
		return execution.SubmitRequest{}, &httpError{
			status:  http.StatusUnsupportedMediaType,
			code:    "unsupported_media_type",
			message: "Content-Type must be application/json.",
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxEncodedBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return execution.SubmitRequest{}, payloadTooLarge()
		}
		return execution.SubmitRequest{}, invalidRequest("", "")
	}
	if len(body) == 0 || !utf8.Valid(body) {
		return execution.SubmitRequest{}, invalidRequest("", "")
	}
	if err := validateNoDuplicateJSONKeys(body); err != nil {
		return execution.SubmitRequest{}, invalidRequest("", "")
	}

	var wire struct {
		Language json.RawMessage `json:"language"`
		Source   json.RawMessage `json:"source"`
		Stdin    json.RawMessage `json:"stdin"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return execution.SubmitRequest{}, invalidRequest("", "")
	}
	if err := ensureJSONEOF(dec); err != nil {
		return execution.SubmitRequest{}, invalidRequest("", "")
	}

	language, err := decodeRequiredString(wire.Language)
	if err != nil {
		return execution.SubmitRequest{}, invalidRequest("language", "must be a string")
	}
	source, err := decodeRequiredString(wire.Source)
	if err != nil {
		return execution.SubmitRequest{}, invalidRequest("source", "must be a string")
	}
	stdin := ""
	if len(wire.Stdin) > 0 {
		stdin, err = decodeRequiredString(wire.Stdin)
		if err != nil {
			return execution.SubmitRequest{}, invalidRequest("stdin", "must be a string")
		}
	}
	return execution.SubmitRequest{Language: language, Source: source, Stdin: stdin}, nil
}

func decodeRequiredString(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '"' {
		return "", errors.New("not a string")
	}
	var value string
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return "", err
	}
	return value, nil
}

func ensureJSONEOF(dec *json.Decoder) error {
	var extra any
	err := dec.Decode(&extra)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil {
		return errors.New("trailing JSON value")
	}
	return err
}

// validateNoDuplicateJSONKeys walks the complete JSON value and rejects
// duplicate object member names at any nesting depth.
const maxJSONDepth = 64

func validateNoDuplicateJSONKeys(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := validateJSONValue(dec, 0); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("trailing JSON value")
		}
		return err
	}
	return nil
}

func validateJSONValue(dec *json.Decoder, depth int) error {
	token, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	if depth >= maxJSONDepth {
		return errors.New("JSON nesting is too deep")
	}
	switch delim {
	case '{':
		seen := make(map[string]struct{})
		for dec.More() {
			keyToken, err := dec.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return errors.New("object key is not a string")
			}
			if _, duplicate := seen[key]; duplicate {
				return errors.New("duplicate object key")
			}
			seen[key] = struct{}{}
			if err := validateJSONValue(dec, depth+1); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		if end != json.Delim('}') {
			return errors.New("unterminated object")
		}
	case '[':
		for dec.More() {
			if err := validateJSONValue(dec, depth+1); err != nil {
				return err
			}
		}
		end, err := dec.Token()
		if err != nil {
			return err
		}
		if end != json.Delim(']') {
			return errors.New("unterminated array")
		}
	default:
		return errors.New("unexpected delimiter")
	}
	return nil
}
