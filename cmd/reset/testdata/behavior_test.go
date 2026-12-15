package sample

import (
	"testing"

	"example.com/resetfixture/foreign"
)

func TestResetBehavior(t *testing.T) {
	name := "before"
	pointerValues := []int{3, 4}
	pointerLabels := map[string]int{"before": 5}
	child := &Child{Number: 6, Label: "before"}
	state := State{
		Child:       Child{Number: 7, Label: "before"},
		Count:       8,
		Name:        "before",
		Active:      true,
		Load:        9.5,
		Samples:     [2]int{14, 15},
		Values:      make([]int, 2, 4),
		Labels:      map[string]string{"before": "value"},
		NamePtr:     &name,
		ValuesPtr:   &pointerValues,
		LabelsPtr:   &pointerLabels,
		ChildPtr:    child,
		NamedValues: IntValues{10, 11},
		NamedLabels: StringLabels{"before": "value"},
		AliasName:   "before",
		Nested:      Nested{Value: 12},
		Foreign:     foreign.CustomState{Value: 13},
		Unmanaged:   foreign.Plain{Value: 16, Label: "before"},
	}
	values, labels := state.Values, state.Labels
	namedValues, namedLabels := state.NamedValues, state.NamedLabels
	pointerBacking := &pointerValues[0]
	pointerMap := pointerLabels

	state.Reset()

	if state.Count != 0 || state.Name != "" || state.Active || state.Load != 0 || state.AliasName != "" {
		t.Fatalf("scalar fields were not reset, %+v", state)
	}
	if state.Child.Number != 0 || state.Child.Label != "" {
		t.Fatalf("embedded child was not reset, %+v", state.Child)
	}
	if state.Samples != [2]int{} || state.Unmanaged != (foreign.Plain{}) {
		t.Fatal("array or imported struct was not reset")
	}
	if len(state.Values) != 0 || cap(state.Values) != cap(values) || &state.Values[:cap(state.Values)][0] != &values[0] {
		t.Fatal("slice backing array was not preserved")
	}
	if len(state.NamedValues) != 0 || cap(state.NamedValues) != cap(namedValues) || &state.NamedValues[:cap(state.NamedValues)][0] != &namedValues[0] {
		t.Fatal("named slice backing array was not preserved")
	}
	if state.Labels == nil || state.NamedLabels == nil || len(state.Labels) != 0 || len(labels) != 0 || len(state.NamedLabels) != 0 || len(namedLabels) != 0 {
		t.Fatal("maps were not cleared")
	}
	labels["after"] = "shared"
	namedLabels["after"] = "shared"
	if state.Labels["after"] != "shared" || state.NamedLabels["after"] != "shared" {
		t.Fatal("maps were replaced")
	}
	if state.NamePtr != &name || name != "" {
		t.Fatal("string pointer was not preserved and reset")
	}
	if state.ValuesPtr != &pointerValues || len(pointerValues) != 0 || cap(pointerValues) != 2 || &pointerValues[:cap(pointerValues)][0] != pointerBacking {
		t.Fatal("slice pointer was not preserved and reset")
	}
	if state.LabelsPtr != &pointerLabels || pointerLabels == nil || len(pointerLabels) != 0 || len(pointerMap) != 0 {
		t.Fatal("map pointer was not preserved and reset")
	}
	if state.ChildPtr != child || child.Number != 0 || child.Label != "" {
		t.Fatal("child pointer was not preserved and reset")
	}
	if state.Nested.Value != 0 || state.Nested.Calls != 1 || state.Foreign.Value != 0 || state.Foreign.Calls != 1 {
		t.Fatal("custom reset methods were not called")
	}
}

func TestResetNilAndRepeatedCalls(t *testing.T) {
	var state *State
	state.Reset()
	var child *Child
	child.Reset()

	empty := State{}
	empty.Reset()
	empty.Reset()
	if empty.NamePtr != nil || empty.ValuesPtr != nil || empty.LabelsPtr != nil || empty.ChildPtr != nil {
		t.Fatal("nil pointers were allocated")
	}
	if empty.Values != nil || empty.Labels != nil || empty.NamedValues != nil || empty.NamedLabels != nil {
		t.Fatal("nil slices or maps were allocated")
	}
	if empty.Nested.Calls != 2 || empty.Foreign.Calls != 2 {
		t.Fatal("custom reset methods were not called on each reset")
	}
}
