package managedhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"strconv"
	"strings"
)

// verifyJSON checks unambiguous retained data before typed decoding can
// discard repeated keys. The profile bounds nesting before recursive descent.
func verifyJSON(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := checkJSONValue(decoder, 0); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("unexpected trailing JSON")
	}
	return nil
}

func checkJSONValue(decoder *json.Decoder, depth int) error {
	if depth > 100 {
		return errors.New("JSON nesting exceeds the retained-state profile")
	}
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch scalar := token.(type) {
	case json.Number:
		return verifyProjectionNumber(scalar)
	case json.Delim:
		switch scalar {
		case '{':
			err = checkJSONObject(decoder, depth)
		case '[':
			err = checkJSONArray(decoder, depth)
		}
		if err != nil {
			return err
		}
		_, err = decoder.Token()
		return err
	default:
		return nil
	}
}

func checkJSONObject(decoder *json.Decoder, depth int) error {
	fields := make(map[string]bool)
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		field, ok := key.(string)
		if !ok || fields[field] {
			return fmt.Errorf("invalid or duplicate JSON object key %q", key)
		}
		fields[field] = true
		if err := checkJSONValue(decoder, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func checkJSONArray(decoder *json.Decoder, depth int) error {
	for decoder.More() {
		if err := checkJSONValue(decoder, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// The live engine decodes untyped JSON numbers as float64. Admit a number
// only when its decimal value survives that read and write unchanged.
func verifyProjectionNumber(number json.Number) error {
	raw := string(number)
	if len(raw) > 128 {
		return errors.New("JSON number exceeds the retained-state precision profile")
	}
	if index := strings.IndexAny(raw, "eE"); index != -1 {
		exponent, err := strconv.Atoi(raw[index+1:])
		if err != nil || exponent < -400 || exponent > 400 {
			return errors.New("JSON number exponent exceeds the retained-state precision profile")
		}
	}
	decoded, err := number.Float64()
	if err != nil {
		return fmt.Errorf("invalid JSON projection number: %w", err)
	}
	original, ok := new(big.Rat).SetString(raw)
	roundTrip, roundTripOK := new(big.Rat).SetString(strconv.FormatFloat(decoded, 'g', -1, 64))
	if !ok || !roundTripOK || original.Cmp(roundTrip) != 0 {
		return fmt.Errorf("JSON number %q loses precision in the execution projection", number)
	}
	return nil
}
