package equation

type Transformer struct{}

func (Transformer) Apply(equation Equation, operation Operation) (Equation, error) {
	return equation.Apply(operation)
}
