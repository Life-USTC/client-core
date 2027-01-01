package portal_test

import (
	"fmt"
	"testing"

	"github.com/Life-USTC/client-core/school/portal"
)

func ExampleLookup() {
	op, ok := portal.Lookup("academic.curriculum")
	if !ok {
		return
	}
	schema, err := op.Schema()
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(schema.Name, schema.Input.Required)
	// Output: academic.curriculum [semesterId]
}

func TestOperationDirectory(t *testing.T) {
	ops := portal.Operations()
	if len(ops) == 0 {
		t.Fatal("empty operation directory")
	}
	for i, op := range ops {
		if op.Name == "" || (i > 0 && ops[i-1].Name >= op.Name) {
			t.Errorf("operation names must be unique and sorted, got %q at %d", op.Name, i)
		}
		t.Run(op.Name, func(t *testing.T) {
			found, ok := portal.Lookup(op.Name)
			if !ok || found.Name != op.Name {
				t.Fatalf("lookup returned %q, %v", found.Name, ok)
			}
			contract, err := found.Schema()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := contract.Input.Resolve(nil); err != nil {
				t.Errorf("input schema: %v", err)
			}
			if _, err := contract.Output.Resolve(nil); err != nil {
				t.Errorf("output schema: %v", err)
			}
		})
	}
	for _, feature := range portal.Features() {
		for _, name := range feature.Operations {
			if _, ok := portal.Lookup(name); !ok {
				t.Errorf("%s/%s refers to unknown operation %q", feature.Section, feature.Name, name)
			}
		}
	}
}

func TestOperationsReturnsIndependentCopy(t *testing.T) {
	ops := portal.Operations()
	first := ops[0].Name
	ops[0].Name = ""
	if _, ok := portal.Lookup(first); !ok || portal.Operations()[0].Name != first {
		t.Fatal("editing the returned slice changed the registry")
	}
}
