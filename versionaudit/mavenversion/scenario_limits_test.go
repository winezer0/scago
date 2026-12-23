package mavenversion

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

func TestScenarioLimitDoesNotPublishTruncatedResults(t *testing.T) {
	values, conditions, err := Explore(context.Background(), []JDKTarget{ProductionJDKs()}, func(ctx context.Context) (int, error) {
		s := ScenarioFrom(ctx)
		for i := 0; i < 8; i++ {
			s.Choose(fmt.Sprintf("file:%d", i))
		}
		return 1, nil
	})
	if !errors.Is(err, ErrScenarioLimit) || values != nil || conditions != nil {
		t.Fatalf("values=%v conditions=%v err=%v", values, conditions, err)
	}
}

func TestInvalidLegacyPatchAndOverflow(t *testing.T) {
	for _, input := range []string{"8.0.402", "9223372036854775807", "999999999999999999999999", "17.9223372036854775807"} {
		if _, err := Targets(input, ""); err == nil {
			t.Errorf("accepted %s", input)
		}
	}
}
