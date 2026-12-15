package sample

import "example.com/resetfixture/foreign"

type IntValues []int

type StringLabels map[string]string

type TextAlias = string

// generate:reset
type State struct {
	Child
	Count       int
	Name        string
	Active      bool
	Load        float64
	Samples     [2]int
	Values      []int
	Labels      map[string]string
	NamePtr     *string
	ValuesPtr   *[]int
	LabelsPtr   *map[string]int
	ChildPtr    *Child
	NamedValues IntValues
	NamedLabels StringLabels
	AliasName   TextAlias
	Nested      Nested
	Foreign     foreign.CustomState
	Unmanaged   foreign.Plain
}

// generate:reset
type Child struct {
	Number int
	Label  string
}

type Nested struct {
	Value int
	Calls int
}

func (n *Nested) Reset() {
	if n == nil {
		return
	}
	n.Value = 0
	n.Calls++
}
