package private

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

var (
	ErrCustomIntegrity = errors.New("integrity payload is a custom build")
	ErrIntegrityOutput = errors.New("invalid integrity payload")
)

// PrintIntegrity writes the website integrity payload as JSON.
func PrintIntegrity() error {
	out, ok := Info().(*Output)
	if !ok || out == nil {
		return ErrIntegrityOutput
	}

	err := json.NewEncoder(os.Stdout).Encode(out)
	if err != nil {
		return fmt.Errorf("encoding integrity payload: %w", err)
	}

	if out.Kind == "" || out.From == "" || out.Kind == "custom" || out.From == "internal" {
		return ErrCustomIntegrity
	}

	return nil
}
