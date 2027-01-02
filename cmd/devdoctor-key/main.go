// devdoctor-key is the publisher's own tool: it signs the keys sent to buyers.
// It is never given to them, and the private key never enters the project.
package main

import (
	"bufio"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/infrastructure"
)

const (
	privateFile = "CLE-PRIVEE-NE-PAS-PARTAGER.txt"
	publicFile  = "cle-publique.txt"
	salesFile   = "ventes.csv"
)

func main() {
	home, err := os.UserHomeDir()
	if err == nil {
		dir := filepath.Join(home, "VolcanoTech-Cles")
		if len(os.Args) == 2 && os.Args[1] == "preparer" {
			err = prepare(dir, os.Stdout)
		} else if len(os.Args) > 2 && os.Args[1] == "signer" {
			err = signFiles(dir, os.Args[2:], os.Stdout)
		} else if len(os.Args) == 1 {
			err = sell(dir, os.Stdin, os.Stdout, time.Now().UTC())
			fmt.Print("\nAppuyez sur Entrée pour fermer.")
			_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		} else {
			err = errors.New("utilisation : devdoctor-key [preparer | signer FICHIER...]")
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Erreur :", err)
		os.Exit(1)
	}
}

// prepare creates the pair once. Replacing it would cancel every sold key.
func prepare(dir string, out io.Writer) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, privateFile), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return fmt.Errorf("la clé existe déjà ou ne peut pas être écrite : %w", err)
	}
	_, err = f.WriteString(base64.StdEncoding.EncodeToString(private.Seed()) + "\n")
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	text := base64.StdEncoding.EncodeToString(public)
	if err = os.WriteFile(filepath.Join(dir, publicFile), []byte(text+"\n"), 0600); err != nil {
		return err
	}
	fmt.Fprintln(out, "Clé publique :", text)
	return nil
}

func private(dir string) (ed25519.PrivateKey, error) {
	data, err := os.ReadFile(filepath.Join(dir, privateFile))
	if err != nil {
		return nil, err
	}
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("clé privée illisible")
	}
	return ed25519.NewKeyFromSeed(seed), nil
}

// signFiles proves to GitHub, and to buyers, who published a download.
func signFiles(dir string, files []string, out io.Writer) error {
	key, err := private(dir)
	if err != nil {
		return err
	}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if err = os.WriteFile(name+".sig", ed25519.Sign(key, data), 0644); err != nil {
			return err
		}
		fmt.Fprintln(out, "Signé :", name)
	}
	return nil
}

func sell(dir string, in io.Reader, out io.Writer, now time.Time) error {
	key, err := private(dir)
	if err != nil {
		return err
	}
	lines := bufio.NewReader(in)
	ask := func(question string) string {
		fmt.Fprint(out, question+" ")
		line, _ := lines.ReadString('\n')
		return strings.TrimSpace(line)
	}
	fmt.Fprint(out, "Nouvelle clé DevDoctor\n\n  1. Pour un ordinateur (vente directe)\n  2. Pour la compétence Agensi\n\n")
	l := domain.Licence{Issued: now.Truncate(time.Second)}
	switch ask("Votre choix (1 ou 2) :") {
	case "1":
		l.Kind, l.Holder = domain.Machine, ask("Nom de l'acheteur :")
		l.Machine = ask("Code de son ordinateur :")
	case "2":
		l.Kind, l.Holder = domain.Skill, "Agensi"
	default:
		return errors.New("choix inconnu")
	}
	months := 12
	if text := ask("Mois de mises à jour (Entrée = 12) :"); text != "" {
		if months, err = strconv.Atoi(text); err != nil || months < 1 || months > 120 {
			return errors.New("nombre de mois invalide")
		}
	}
	l.Updates = l.Issued.AddDate(0, months, 0)
	var id [6]byte
	if _, err = rand.Read(id[:]); err != nil {
		return err
	}
	l.ID = hex.EncodeToString(id[:])
	text, err := infrastructure.Sign(key, l)
	if err != nil {
		return err
	}
	if err = record(dir, l); err != nil {
		return err
	}
	fmt.Fprintf(out, "\nClé à envoyer, en entier :\n\n%s\n\nMises à jour jusqu'au %s. Vente notée dans %s.\n", text, l.Updates.Format("02/01/2006"), filepath.Join(dir, salesFile))
	return nil
}

func record(dir string, l domain.Licence) error {
	f, err := os.OpenFile(filepath.Join(dir, salesFile), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	// A name that starts like a formula stays a name in a spreadsheet.
	holder := l.Holder
	if strings.ContainsAny(holder[:1], "=+-@") {
		holder = "'" + holder
	}
	_ = w.Write([]string{l.ID, l.Issued.Format("2006-01-02"), string(l.Kind), holder, domain.NormalizeMachine(l.Machine), l.Updates.Format("2006-01-02")})
	w.Flush()
	return errors.Join(w.Error(), f.Close())
}
