package transaction

import (
	"testing"
)

func TestStateMachine_Complete(t *testing.T) {
	allStates := []State{StatePending, StatePendingReference, StateProcessed, StateRejected, StateFailed}

	// Pares permitidos, exatamente como a tabela `allowedTransitions`.
	allowed := map[State]map[State]bool{
		StatePending: {
			StatePendingReference: true,
			StateProcessed:        true,
			StateRejected:         true,
			StateFailed:           true,
		},
		StatePendingReference: {
			StatePendingReference: true, // rearmar a espera (§7)
			StateProcessed:        true,
			StateRejected:         true,
			StateFailed:           true,
		},
	}

	for _, from := range allStates {
		for _, to := range allStates {
			name := string(from) + "_para_" + string(to)
			t.Run(name, func(t *testing.T) {
				want := allowed[from][to]
				if got := from.CanTransitionTo(to); got != want {
					t.Errorf("CanTransitionTo = %v, want %v", got, want)
				}
			})
		}
	}
}

// TestStateTerminal prova que os três estados finais não têm saída (§6.3).
func TestStateTerminal(t *testing.T) {
	terminals := []State{StateProcessed, StateRejected, StateFailed}
	for _, state := range terminals {
		t.Run(string(state), func(t *testing.T) {
			if !state.IsTerminal() {
				t.Errorf("IsTerminal() = false, want true")
			}
		})
	}

	// Estados não terminais.
	for _, state := range []State{StatePending, StatePendingReference} {
		if state.IsTerminal() {
			t.Errorf("%s.IsTerminal() = true, want false", state)
		}
	}
}

// TestNewExternal_Valid cobre a criação de operações externas.
