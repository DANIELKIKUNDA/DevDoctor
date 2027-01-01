package infrastructure

import (
	"encoding/base64"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
)

// publisher is the public half of the key that signs the licences.
const publisher = "nNowt3fmlICf7rwHrC2G5HdrBrHs7P+RdpnZdyHVHPs="

// Local assembles the licence service of this computer.
func Local(released time.Time) (*application.Service, error) {
	files, err := UserFiles()
	if err != nil {
		return nil, err
	}
	public, err := base64.StdEncoding.DecodeString(publisher)
	if err != nil {
		return nil, err
	}
	return &application.Service{Store: files, Keys: Signature{public}, Machine: MachineCode(), Released: released, Now: time.Now}, nil
}
