package npmworkspace_test

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/winezer0/scago/npmworkspace"
)

func ExampleAnalyze() {
	directory := filepath.Join("..", "testdata", "npm_projects", "lock-graph")
	result, err := npmworkspace.Analyze(context.Background(), directory, npmworkspace.Options{})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Status)
	// Output: complete
}
