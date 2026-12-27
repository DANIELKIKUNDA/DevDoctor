package businessaudit

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/pythonprovider"
)

var errPythonUnavailable = pythonprovider.ErrUnavailable

func trustedPythonInterpreter(ctx context.Context, project string) (string, error) {
	return pythonprovider.Resolve(ctx, project)
}
