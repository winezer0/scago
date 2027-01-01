package npmworkspace_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/winezer0/scago/inventory"
	"github.com/winezer0/scago/npmworkspace"
)

func ExampleAnalyze() {
	directory := filepath.Join("..", "testdata", "npm_projects", "lock-graph")
	result, scanErr := npmworkspace.Analyze(context.Background(), directory, npmworkspace.Options{})
	// Serialize the complete Result before handling the separate scan error.
	// A partial result may still contain useful components and declarations.
	data, err := json.Marshal(result)
	if err != nil {
		fmt.Println("serialization failed:", err)
		return
	}
	var restored inventory.Result
	if err := json.Unmarshal(data, &restored); err != nil {
		fmt.Println("readback failed:", err)
		return
	}
	fmt.Println(restored.Status)
	fmt.Println("scan error:", scanErr != nil)
	// Output:
	// complete
	// scan error: false
}
