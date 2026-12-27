package pkg

import (
	"context"
	"errors"
	"testing"
)

func TestInstallUsesRunner(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name       string
		withRunner bool
		runnerErr  error
		wantCalls  int
		wantErr    error
	}{
		{name: "installed by runner", withRunner: true, wantCalls: 1},
		{name: "runner fails", withRunner: true, runnerErr: boom, wantCalls: 1, wantErr: boom},
		{name: "no runner", wantErr: ErrNoRunner},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			model := Package{Name: "unzip"}
			if test.withRunner {
				model = model.WithRunner(func(context.Context) error {
					calls++
					return test.runnerErr
				})
			}
			err := model.Install(t.Context())
			if calls != test.wantCalls {
				t.Errorf("withRunner=%t got=%d calls want=%d", test.withRunner, calls, test.wantCalls)
			}
			if !errors.Is(err, test.wantErr) {
				t.Errorf("runnerErr=%v got=%v want=%v", test.runnerErr, err, test.wantErr)
			}
		})
	}
}
