package modelcaps

import _ "embed"

// capsJSON is the slim upstream capability table. Refresh with:
//
//	bash scripts/sync-model-caps.sh [tag]
//
//go:embed caps.json
var capsJSON []byte
