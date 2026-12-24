package private

import "errors"

var (
	ErrCustomIntegrity = errors.New("integrity payload is a custom build")
	ErrIntegrityOutput = errors.New("invalid integrity payload")
)

// CheckIntegrity reports whether this binary carries an official integrity payload.
func CheckIntegrity() error {
	out, ok := Info().(*Output)
	if !ok || out == nil {
		return ErrIntegrityOutput
	}

	if out.Kind == "" || out.From == "" || out.Kind == "custom" || out.From == "internal" {
		return ErrCustomIntegrity
	}

	return nil
}
