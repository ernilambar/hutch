package exit

import (
	"errors"
	"fmt"
	"testing"
)

func TestCode(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, OK},
		{"plain", errors.New("boom"), Usage},
		{"typed", Errorf(Closed, "merged"), Closed},
		{"wrapped", fmt.Errorf("ctx: %w", Wrap(Failure, errors.New("gh"))), Failure},
		{"no hint", NoHintErrorf(Usage, "bad config"), Usage},
		{"no hint wrapped", WrapNoHint(Usage, errors.New("bad config")), Usage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Code(tt.err); got != tt.want {
				t.Errorf("Code() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestSuppressHint(t *testing.T) {
	if SuppressHint(nil) {
		t.Error("SuppressHint(nil) = true, want false")
	}
	if SuppressHint(Errorf(Usage, "usage")) {
		t.Error("SuppressHint(ordinary usage) = true, want false")
	}
	if !SuppressHint(NoHintErrorf(Usage, "config")) {
		t.Error("SuppressHint(no-hint usage) = false, want true")
	}
	if !SuppressHint(fmt.Errorf("ctx: %w", WrapNoHint(Usage, errors.New("config")))) {
		t.Error("SuppressHint(wrapped no-hint usage) = false, want true")
	}
}
