package foreign

type CustomState struct {
	Value int
	Calls int
}

// generate:reset
type Plain struct {
	Value int
	Label string
}

func (o *CustomState) Reset() {
	if o == nil {
		return
	}
	o.Value = 0
	o.Calls++
}
