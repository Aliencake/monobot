package categories

import (
	_ "embed"
	"encoding/json"
	"fmt"
)

//go:embed mcc.json
var embeddedCatalog []byte

var catalog = loadCatalog()

func loadCatalog() map[string]string {
	names := make(map[string]string)
	if err := json.Unmarshal(embeddedCatalog, &names); err != nil {
		panic(fmt.Sprintf("decode embedded MCC catalog: %v", err))
	}
	return names
}

// Code formats a numeric Monobank MCC as the catalog's zero-padded string key.
func Code(mcc int) string {
	return fmt.Sprintf("%04d", mcc)
}

// Label returns the Ukrainian catalog label or a visible fallback for an
// unknown MCC. The fallback always retains the formatted code.
func Label(mcc int) string {
	code := Code(mcc)
	if label, ok := catalog[code]; ok {
		return label
	}
	return "Інше (MCC " + code + ")"
}
