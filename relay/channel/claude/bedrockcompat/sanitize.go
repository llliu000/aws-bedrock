package bedrockcompat

import (
	"fmt"

	"github.com/MoeForge/moego/ojson"
)

// SanitizeRequestBody removes only fields that belong to the Bedrock request
// envelope. Claude Messages fields are intentionally left untouched.
func SanitizeRequestBody(jsonData []byte) ([]byte, error) {
	if !ojson.ValidBytes(jsonData) {
		return nil, fmt.Errorf("invalid JSON request body")
	}
	doc := ojson.NewDoc(jsonData)
	for _, key := range []string{"anthropic_version", "anthropic_beta"} {
		for doc.Get(key).Exists() {
			if err := doc.Delete(key); err != nil {
				return nil, fmt.Errorf("remove %s: %w", key, err)
			}
		}
	}
	return doc.Bytes(), nil
}
