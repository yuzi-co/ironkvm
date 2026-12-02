package hid

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"NanoKVM-Server/service/agent"
	"NanoKVM-Server/service/controlmode"
	"NanoKVM-Server/service/inputcontrol"
)

// A paste waits for the agent as the keyboard does: while a chat session holds
// the input lock, its keys would land between the agent's own.
func TestAPasteIsRefusedWhileTheAgentHoldsTheInput(t *testing.T) {
	s := &Service{
		control:     controlmode.NewManager(filepath.Join(t.TempDir(), "mode"), controlmode.ModePicoclaw),
		coordinator: &inputcontrol.Coordinator{},
	}
	var keys int
	session := s.newManualSession()
	defer session.Close()
	typer := &manualTyper{session: session, write: func([]byte) error { keys++; return nil }}
	stroke := []Char{{0, 4}}

	lock := agent.GetSessionLock()
	if err := lock.Ensure("paste-test"); err != nil {
		t.Fatal(err)
	}
	defer lock.ReleaseOwned("paste-test")
	if err := typer.typeStep(context.Background(), stroke, 0); !errors.Is(err, errPasteControlBusy) || keys != 0 {
		t.Fatalf("typed %d reports, %v", keys, err)
	}

	lock.ReleaseOwned("paste-test")
	if err := typer.typeStep(context.Background(), stroke, 0); err != nil || keys == 0 {
		t.Fatalf("typed %d reports, %v", keys, err)
	}
}
