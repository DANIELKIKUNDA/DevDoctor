package infrastructure

import (
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/publisher"
)

// Local assembles the licence service of this computer.
func Local(released time.Time) (*application.Service, error) {
	files, err := UserFiles()
	if err != nil {
		return nil, err
	}
	return &application.Service{Store: files, Keys: Signature{publisher.PublicKey()}, Machine: MachineCode(), Released: released, Now: time.Now}, nil
}
