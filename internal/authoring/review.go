package authoring

func reviewGraph(timeout string) graphSpec {
	return graphSpec{
		Inputs:  map[string]string{"request": "string"},
		Initial: "prepare",
		Steps: []nodeSpec{
			{ID: "prepare", Name: "Prepare request", Component: prepareRef, Inputs: map[string]string{"request": "workflow.inputs.request"}},
			{ID: "review", Name: "Wait for review", Component: waitRef, Config: nodeConfig{WaitTimeout: timeout}},
			{ID: "finalize", Name: "Finalize request", Component: finalizeRef, Inputs: map[string]string{"request": "steps.prepare.outputs.request"}},
			{ID: "close", Name: "Close request", Component: closeRef, Inputs: map[string]string{"request": "steps.prepare.outputs.request"}},
		},
		Transitions: []linkSpec{
			{From: "prepare", To: "review"},
			{From: "review", To: "finalize", When: &conditionSpec{Output: "approved", Equals: boolPointer(true)}},
			{From: "review", To: "close", When: &conditionSpec{Output: "approved", Equals: boolPointer(false)}},
		},
	}
}

func boolPointer(value bool) *bool { return &value }
