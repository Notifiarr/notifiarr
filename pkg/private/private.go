package private

import "sync"

//nolint:gochecknoglobals
var (
	kind = "custom"
	from = "internal"

	infoMu           sync.Mutex
	refreshIntegrity func()
	bindPayload      func(any)
)

type Output struct {
	Kind string `json:"kind"`
	From string `json:"from"`
}

func Bind(v any) {
	infoMu.Lock()
	defer infoMu.Unlock()

	if bindPayload != nil {
		bindPayload(v)
	}
}

func Info() any {
	infoMu.Lock()
	defer infoMu.Unlock()

	if refreshIntegrity != nil {
		refreshIntegrity()
	}

	return &Output{Kind: kind, From: from}
}

func MD5() string {
	return kind
}
