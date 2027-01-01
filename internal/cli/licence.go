package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/updatecheck"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/version"
)

var errLicence = errors.New("the free trial is over, nothing was checked; open DevDoctor to enter your key / l’essai gratuit est terminé, rien n’a été contrôlé ; ouvrez DevDoctor pour entrer votre clé")

// Always available: reading about DevDoctor, entering a key, opening the page.
// "guard" answers for itself, because its hooks must not lock the user out.
var withoutLicence = []string{"help", "version", "licence", "update", "home", "guard"}

// licensed is the only question the commands ask. Tests without a licence
// service keep every command.
func (r *Runner) licensed() error {
	if r.deps.Licence == nil || r.deps.Licence.Status().Allowed() {
		return nil
	}
	return errLicence
}

func (r *Runner) needsLicence(command string, opts globalOptions) bool {
	return !opts.Help && !slices.Contains(withoutLicence, command)
}

func licenceText(opts globalOptions, s domain.Status) string {
	until := s.Updates.Format("2006-01-02")
	text := map[domain.State]string{
		domain.Trial:        opts.say(fmt.Sprintf("Essai gratuit : %d jour(s) restant(s).", s.Days), fmt.Sprintf("Free trial: %d day(s) left.", s.Days)),
		domain.Active:       opts.say("Clé active pour "+s.Holder+". Versions couvertes jusqu’au "+until+".", "Key active for "+s.Holder+". Versions covered until "+until+"."),
		domain.Expired:      opts.say("L’essai gratuit est terminé. Entrez votre clé.", "The free trial is over. Enter your key."),
		domain.OtherMachine: opts.say("Cette clé appartient à un autre ordinateur.", "This key belongs to another computer."),
		domain.Outdated:     opts.say("Cette clé ne couvre pas cette version.", "This key does not cover this version."),
	}[s.State]
	if s.Machine != "" {
		text += "\n" + opts.say("Code de cet ordinateur : ", "Code of this computer: ") + s.Machine
	}
	return text
}

func (r *Runner) runLicence(opts globalOptions, args []string) int {
	usage := "devdoctor licence [activate KEY]"
	if opts.Help {
		fmt.Fprintln(r.deps.Stdout, usage)
		return ExitOK
	}
	if r.deps.Licence == nil || len(args) != 0 && (len(args) != 2 || args[0] != "activate") {
		return r.guardError(opts, errors.New(usage), ExitUsage)
	}
	status := r.deps.Licence.Status()
	if len(args) == 2 {
		var err error
		if status, err = r.deps.Licence.Activate(args[1]); err != nil {
			return r.guardError(opts, err, ExitConfiguration)
		}
	}
	if opts.Format == "agent-json" {
		_ = json.NewEncoder(r.deps.Stdout).Encode(status)
	} else {
		fmt.Fprintln(r.deps.Stdout, licenceText(opts, status))
	}
	if !status.Allowed() {
		return ExitConfiguration
	}
	return ExitOK
}

func (r *Runner) runUpdateCheck(opts globalOptions) int {
	a, err := updatecheck.Ask(r.ctx(), version.Version)
	if err != nil {
		return r.guardError(opts, err, ExitExecutionError)
	}
	switch {
	case opts.Format == "agent-json":
		_ = json.NewEncoder(r.deps.Stdout).Encode(a)
	case a.Newer:
		fmt.Fprintln(r.deps.Stdout, opts.say("Nouvelle version : ", "New version: ")+a.Latest+"\n"+a.Page)
	default:
		fmt.Fprintln(r.deps.Stdout, opts.say("Aucune version plus récente que ", "No version newer than ")+a.Current+".")
	}
	return ExitOK
}
