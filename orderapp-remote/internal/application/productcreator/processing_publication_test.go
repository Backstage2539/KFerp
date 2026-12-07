package productcreator

import (
	"reflect"
	"testing"
)

func TestProcessingPublicationNodesSelectsOnlyNewProductOutputs(t *testing.T) {
	output := func(id string) Node {
		return Node{ID: id, Kind: ModuleProduct, Config: map[string]any{"data_role": "output"}}
	}
	run := Run{
		Workflow: Workflow{Version: 8, Nodes: []Node{
			output("A"), output("B"), output("reuse"), {ID: "input", Kind: ModuleProduct, Config: map[string]any{"data_role": "input"}},
		}},
		Inputs: map[string]map[string]any{
			"A":     {"action": "create", "enable_processing": true},
			"B":     {"action": "create", "enable_processing": false},
			"reuse": {"action": "reuse", "enable_processing": true},
			"input": {"action": "create", "enable_processing": true},
		},
	}
	if got := ProcessingPublicationNodes(run); !reflect.DeepEqual(got, []string{"A"}) {
		t.Fatalf("selected nodes = %v, want only the selected new output A", got)
	}
}
