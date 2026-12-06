package apt

import (
	"reflect"
	"testing"

	"lazy-apt/internal/domain"
)

func TestOperationArguments(t *testing.T) {
	adapter := NewOperations(nil)
	cases := []struct {
		op   domain.Operation
		want []string
	}{
		{domain.OpInstall, []string{"install", "demo"}},
		{domain.OpUpgrade, []string{"install", "--only-upgrade", "demo"}},
		{domain.OpRemove, []string{"remove", "demo"}},
		{domain.OpPurge, []string{"purge", "demo"}},
		{domain.OpUpdate, []string{"update"}},
	}
	for _, tc := range cases {
		got, err := adapter.Arguments(tc.op, "demo")
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.op, got, tc.want)
		}
	}
	if _, err := adapter.Arguments(domain.OpRemove, "--purge"); err == nil {
		t.Fatal("expected invalid package name error")
	}
}
